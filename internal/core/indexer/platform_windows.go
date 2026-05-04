//go:build windows

package indexer

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"AnySearch/internal/core/model"
	winplatform "AnySearch/internal/core/platform/windows"
	"AnySearch/internal/core/store"
	"AnySearch/internal/core/watcher"
)

func buildWithPlatform(ctx context.Context, roots []string, store store.Store, scanner *ScannerIndexer, progress ProgressFunc) (model.IndexStats, error) {
	if err := store.ResetIndexData(); err != nil {
		return model.IndexStats{}, err
	}
	usnIndexer := NewUSNIndexer()
	entries := make([]model.FileEntry, 0, 2048)
	rootStates := make([]model.RootState, 0, len(roots))
	nextID := uint64(1)

	for idx, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}

		mode := "scanner"
		if usnIndexer.Supports(root) {
			mode = "usn"
		}
		if progress != nil {
			progress(ProgressEvent{
				Phase:    "root:start",
				RootPath: root,
				Mode:     mode,
				Message:  fmt.Sprintf("开始索引 %s", root),
				Current:  idx + 1,
				Total:    len(roots),
			})
		}

		if usnIndexer.Supports(root) {
			rootEntries, rootState, err := usnIndexer.CollectRoot(ctx, root, scanner.excludes, progress)
			if err != nil {
				return model.IndexStats{}, err
			}
			if rootState.RootPath == "" {
				return model.IndexStats{}, errors.New("USN/MFT 索引未返回有效根路径: " + root)
			}
			if len(rootEntries) > 0 {
				if upsertErr := upsertEntriesWithProgress(store, rootEntries, root, "usn", progress); upsertErr != nil {
					return model.IndexStats{}, upsertErr
				}
			}
			entries = append(entries, rootEntries...)
			rootStates = append(rootStates, rootState)
			if state, queryErr := usnIndexer.journal.Query(root); queryErr == nil {
				_ = store.SaveJournalCursor(model.JournalCursor{
					RootPath:    root,
					JournalID:   state.JournalID,
					NextUSN:     state.NextUSN,
					LastReadUSN: state.NextUSN,
				})
			}
			if progress != nil {
				progress(ProgressEvent{
					Phase:    "root:done",
					RootPath: root,
					Mode:     "usn",
					Message:  "USN/MFT 索引完成，已可搜索当前根路径数据",
					Current:  idx + 1,
					Total:    len(roots),
				})
			}
			continue
		}

		rootEntries, rootState, err := scanner.CollectRoot(ctx, root, &nextID)
		if err != nil {
			return model.IndexStats{}, err
		}
		if rootState.RootPath != "" {
			if len(rootEntries) > 0 {
				if upsertErr := upsertEntriesWithProgress(store, rootEntries, root, "scanner", progress); upsertErr != nil {
					return model.IndexStats{}, upsertErr
				}
			}
			entries = append(entries, rootEntries...)
			rootStates = append(rootStates, rootState)
		}
		if progress != nil {
			progress(ProgressEvent{
				Phase:    "root:done",
				RootPath: root,
				Mode:     "scanner",
				Message:  "扫描索引完成，已可搜索当前根路径数据",
				Current:  idx + 1,
				Total:    len(roots),
			})
		}
	}

	if progress != nil {
		progress(ProgressEvent{
			Phase:   "persist:start",
			Message: "正在写入索引统计和搜索索引",
			Current: 1,
			Total:   1,
		})
	}
	stats := buildStats(entries, rootStates, true, "Ready", "Planned")
	if err := store.SaveIndexStats(stats); err != nil {
		return model.IndexStats{}, err
	}
	if progress != nil {
		progress(ProgressEvent{
			Phase:   "persist:done",
			Message: "索引统计和搜索索引写入完成",
			Current: 1,
			Total:   1,
		})
	}
	stats.WatcherStatus = "Planned"
	return stats, nil
}

func syncWithPlatform(ctx context.Context, roots []string, store store.Store, scanner *ScannerIndexer, progress ProgressFunc) (model.IndexStats, error) {
	usnIndexer := NewUSNIndexer()
	requiresFullBuild := false
	changed := false

	for idx, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}

		if progress != nil {
			progress(ProgressEvent{
				Phase:    "sync:start",
				RootPath: root,
				Mode:     "incremental",
				Message:  fmt.Sprintf("开始增量同步 %s", root),
				Current:  idx,
				Total:    len(roots),
			})
		}

		if !usnIndexer.Supports(root) {
			requiresFullBuild = true
			break
		}

		rootChanged, fallback, err := usnIndexer.SyncRoot(ctx, root, store, scanner.excludes)
		if err != nil {
			return model.IndexStats{}, err
		}
		if fallback {
			requiresFullBuild = true
			break
		}
		changed = changed || rootChanged

		if progress != nil {
			progress(ProgressEvent{
				Phase:    "sync:done",
				RootPath: root,
				Mode:     "incremental",
				Message:  "增量同步完成",
				Current:  idx + 1,
				Total:    len(roots),
			})
		}
	}

	if requiresFullBuild {
		return buildWithPlatform(ctx, roots, store, scanner, progress)
	}

	if !changed {
		if stats, ok, err := store.LoadIndexStats(); err == nil && ok {
			stats.WatcherStatus = "Incremental Ready"
			return stats, nil
		}
	}

	entries, err := store.ListEntries()
	if err != nil {
		return model.IndexStats{}, err
	}
	stats := statsFromEntries(entries, "Incremental Ready")
	if err := store.SaveIndexStats(stats); err != nil {
		return model.IndexStats{}, err
	}
	return stats, nil
}

func applyEventWithPlatform(ctx context.Context, event watcher.FileEvent, roots []string, store store.Store, scanner *ScannerIndexer, progress ProgressFunc) (model.IndexStats, error) {
	_ = event
	return syncWithPlatform(ctx, roots, store, scanner, progress)
}

type USNIndexer struct {
	journal winplatform.Journal
	volumes map[string]model.VolumeInfo
}

func NewUSNIndexer() *USNIndexer {
	return &USNIndexer{
		journal: winplatform.NewNativeJournal(),
		volumes: discoverVolumeMap(),
	}
}

func (i *USNIndexer) Supports(root string) bool {
	root = normalizeVolumeRoot(root)
	volume, ok := i.volumes[root]
	return ok && volume.IsNTFS
}

func (i *USNIndexer) CollectRoot(ctx context.Context, root string, excludes []string, progress ProgressFunc) ([]model.FileEntry, model.RootState, error) {
	root = normalizeVolumeRoot(root)
	startedAt := time.Now()

	records, err := i.journal.Enumerate(root, func(update winplatform.EnumerateProgress) {
		if progress == nil {
			return
		}
		progress(ProgressEvent{
			Phase:        "usn:enumerate",
			RootPath:     root,
			Mode:         "usn",
			Message:      fmt.Sprintf("正在枚举 NTFS MFT，第 %d 批，新增 %d 条，累计 %d 条记录", update.BatchIndex, update.BatchRecords, update.TotalRecords),
			CurrentPath:  root,
			ScannedCount: update.TotalRecords,
			ElapsedMs:    time.Since(startedAt).Milliseconds(),
			Current:      update.TotalRecords,
		})
	})
	if err != nil {
		return nil, model.RootState{}, err
	}

	nodes := map[uint64]usnNode{
		rootReferenceNumber: {
			Name:      root,
			ParentFRN: 0,
			Path:      root,
		},
	}

	for _, record := range records {
		select {
		case <-ctx.Done():
			return nil, model.RootState{}, ctx.Err()
		default:
		}
		if record.IsDir {
			nodes[record.FRN] = usnNode{
				Name:      record.Name,
				ParentFRN: record.ParentFRN,
			}
		}
	}

	entries := make([]model.FileEntry, 0, len(records))
	lastResolvedPath := root
	for idx, record := range records {
		select {
		case <-ctx.Done():
			return nil, model.RootState{}, ctx.Err()
		default:
		}
		parentPath, ok := resolveParentPath(record.ParentFRN, nodes)
		if !ok {
			continue
		}

		fullPath := filepath.Join(parentPath, record.Name)
		if isExcludedPath(fullPath, excludes) {
			continue
		}
		lastResolvedPath = fullPath
		entries = append(entries, model.FileEntry{
			ID:       record.FRN,
			ParentID: record.ParentFRN,
			Name:     record.Name,
			Path:     parentPath,
			FullPath: fullPath,
			Ext:      strings.TrimPrefix(strings.ToLower(filepath.Ext(record.Name)), "."),
			IsDir:    record.IsDir,
			Platform: runtime.GOOS,
			RootPath: root,
		})
		if progress != nil && (idx+1)%5000 == 0 {
			progress(ProgressEvent{
				Phase:        "usn:resolve",
				RootPath:     root,
				Mode:         "usn",
				Message:      fmt.Sprintf("正在解析 USN/MFT 路径，已处理 %d / %d 条记录", idx+1, len(records)),
				CurrentPath:  fullPath,
				ScannedCount: idx + 1,
				ElapsedMs:    time.Since(startedAt).Milliseconds(),
				Current:      idx + 1,
				Total:        len(records),
			})
		}
	}
	if progress != nil && len(records) > 0 && len(records)%5000 != 0 {
		progress(ProgressEvent{
			Phase:        "usn:resolve",
			RootPath:     root,
			Mode:         "usn",
			Message:      fmt.Sprintf("正在解析 USN/MFT 路径，已处理 %d / %d 条记录", len(records), len(records)),
			CurrentPath:  lastResolvedPath,
			ScannedCount: len(records),
			ElapsedMs:    time.Since(startedAt).Milliseconds(),
			Current:      len(records),
			Total:        len(records),
		})
	}
	fileCount, _ := entryCounts(entries)

	return entries, model.RootState{
		RootPath:     root,
		Platform:     runtime.GOOS,
		FileCount:    fileCount,
		LastUpdated:  time.Now().Format("2006-01-02 15:04:05"),
		Status:       "Ready",
		WatcherState: "USN Planned",
	}, nil
}

func (i *USNIndexer) SyncRoot(ctx context.Context, root string, dataStore store.Store, excludes []string) (bool, bool, error) {
	root = normalizeVolumeRoot(root)

	cursor, ok, err := dataStore.LoadJournalCursor(root)
	if err != nil {
		return false, false, err
	}
	if !ok {
		return false, true, nil
	}

	state, err := i.journal.Query(root)
	if err != nil {
		return false, false, err
	}
	if cursor.JournalID != 0 && cursor.JournalID != state.JournalID {
		return false, true, nil
	}

	existingEntries, err := dataStore.ListEntriesByRoot(root)
	if err != nil {
		return false, false, err
	}
	if len(existingEntries) == 0 {
		return false, true, nil
	}

	records, newState, err := i.journal.Read(root, cursor.NextUSN)
	if err != nil {
		return false, false, err
	}
	if len(records) == 0 {
		cursor.JournalID = newState.JournalID
		cursor.LastReadUSN = cursor.NextUSN
		cursor.NextUSN = newState.NextUSN
		return false, false, dataStore.SaveJournalCursor(cursor)
	}

	dirPaths := directoryPathMap(root, existingEntries)
	upserts := make([]model.FileEntry, 0, len(records))
	deletes := make([]string, 0, len(records))

	for _, record := range records {
		select {
		case <-ctx.Done():
			return false, false, ctx.Err()
		default:
		}

		parentPath, found := dirPaths[record.ParentFRN]
		if !found {
			return false, true, nil
		}

		fullPath := filepath.Join(parentPath, record.Name)
		if record.IsDir {
			if record.IsDeleteEvent() || record.HasAnyReason(0x00001000|0x00002000) {
				return false, true, nil
			}
			dirPaths[record.FRN] = fullPath
		}
		if isExcludedPath(fullPath, excludes) {
			continue
		}

		if record.IsDeleteEvent() {
			deletes = appendUniquePath(deletes, fullPath)
			continue
		}

		if record.IsCreateOrUpdateEvent() {
			upserts = append(upserts, model.FileEntry{
				ID:       record.FRN,
				ParentID: record.ParentFRN,
				Name:     record.Name,
				Path:     parentPath,
				FullPath: fullPath,
				Ext:      strings.TrimPrefix(strings.ToLower(filepath.Ext(record.Name)), "."),
				IsDir:    record.IsDir,
				Platform: runtime.GOOS,
				RootPath: root,
				ModTime:  time.Now().Unix(),
			})
		}
	}

	if len(deletes) > 0 {
		if err := dataStore.DeleteEntries(deletes); err != nil {
			return false, false, err
		}
	}
	if len(upserts) > 0 {
		if err := dataStore.UpsertEntries(upserts); err != nil {
			return false, false, err
		}
	}

	cursor.JournalID = newState.JournalID
	cursor.LastReadUSN = cursor.NextUSN
	cursor.NextUSN = newState.NextUSN
	if err := dataStore.SaveJournalCursor(cursor); err != nil {
		return false, false, err
	}

	return len(deletes) > 0 || len(upserts) > 0, false, nil
}

func entryCounts(entries []model.FileEntry) (int, int) {
	fileCount := 0
	folderCount := 0
	for _, entry := range entries {
		if entry.IsDir {
			folderCount++
			continue
		}
		fileCount++
	}
	return fileCount, folderCount
}

const rootReferenceNumber = 0x5000000000005

type usnNode struct {
	Name      string
	ParentFRN uint64
	Path      string
}

func resolveParentPath(frn uint64, nodes map[uint64]usnNode) (string, bool) {
	node, ok := nodes[frn]
	if !ok {
		return "", false
	}
	if node.Path != "" {
		return node.Path, true
	}
	if node.ParentFRN == 0 {
		return "", false
	}
	parentPath, ok := resolveParentPath(node.ParentFRN, nodes)
	if !ok {
		return "", false
	}
	node.Path = filepath.Join(parentPath, node.Name)
	nodes[frn] = node
	return node.Path, true
}

func discoverVolumeMap() map[string]model.VolumeInfo {
	result := map[string]model.VolumeInfo{}
	volumes, err := winplatform.DiscoverVolumes()
	if err != nil {
		return result
	}
	for _, volume := range volumes {
		result[normalizeVolumeRoot(volume.RootPath)] = volume
	}
	return result
}

func directoryPathMap(root string, entries []model.FileEntry) map[uint64]string {
	result := map[uint64]string{
		rootReferenceNumber: strings.TrimRight(root, `\`),
	}
	for _, entry := range entries {
		if entry.IsDir {
			result[entry.ID] = entry.FullPath
		}
	}
	return result
}

func statsFromEntries(entries []model.FileEntry, watcherStatus string) model.IndexStats {
	folderCount := 0
	roots := map[string]*model.RootState{}
	for _, entry := range entries {
		state, ok := roots[entry.RootPath]
		if !ok {
			state = &model.RootState{
				RootPath:     entry.RootPath,
				Platform:     entry.Platform,
				LastUpdated:  time.Now().Format("2006-01-02 15:04:05"),
				Status:       "Ready",
				WatcherState: watcherStatus,
			}
			roots[entry.RootPath] = state
		}
		if entry.IsDir {
			folderCount++
		} else {
			state.FileCount++
		}
	}

	rootStates := make([]model.RootState, 0, len(roots))
	for _, state := range roots {
		rootStates = append(rootStates, *state)
	}

	return model.IndexStats{
		Ready:          true,
		Status:         "Ready",
		WatcherStatus:  watcherStatus,
		IndexedFiles:   len(entries) - folderCount,
		IndexedFolders: folderCount,
		Roots:          rootStates,
	}
}

func appendUniquePath(items []string, value string) []string {
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}

func upsertEntriesWithProgress(dataStore store.Store, entries []model.FileEntry, root string, mode string, progress ProgressFunc) error {
	const batchSize = 5000
	if len(entries) == 0 {
		return nil
	}
	startedAt := time.Now()
	for start := 0; start < len(entries); start += batchSize {
		end := start + batchSize
		if end > len(entries) {
			end = len(entries)
		}
		if err := dataStore.UpsertEntries(entries[start:end]); err != nil {
			return err
		}
		if progress != nil {
			currentPath := entries[end-1].FullPath
			progress(ProgressEvent{
				Phase:        "persist:entries",
				RootPath:     root,
				Mode:         mode,
				Message:      fmt.Sprintf("正在写入索引数据，已写入 %d / %d 条记录", end, len(entries)),
				CurrentPath:  currentPath,
				ScannedCount: end,
				ElapsedMs:    time.Since(startedAt).Milliseconds(),
				Current:      end,
				Total:        len(entries),
			})
		}
	}
	return nil
}

func normalizeVolumeRoot(root string) string {
	root = strings.ReplaceAll(strings.TrimSpace(root), "/", `\`)
	if len(root) >= 2 && root[1] == ':' {
		if !strings.HasSuffix(root, `\`) {
			root += `\`
		}
	}
	return root
}

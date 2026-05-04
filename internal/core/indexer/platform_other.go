//go:build !windows

package indexer

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"AnySearch/internal/core/model"
	"AnySearch/internal/core/store"
	"AnySearch/internal/core/watcher"
)

func buildWithPlatform(ctx context.Context, roots []string, store store.Store, scanner *ScannerIndexer, progress ProgressFunc) (model.IndexStats, error) {
	return rebuildRootsIncrementally(ctx, roots, store, scanner, progress, "开始全盘扫描索引")
}

func syncWithPlatform(ctx context.Context, roots []string, store store.Store, scanner *ScannerIndexer, progress ProgressFunc) (model.IndexStats, error) {
	stats, err := rebuildRootsIncrementally(ctx, roots, store, scanner, progress, "开始增量同步索引")
	if err != nil {
		return model.IndexStats{}, err
	}
	if progress != nil {
		progress(ProgressEvent{
			Phase:   "sync:done",
			Message: "增量同步完成",
			Current: max(1, len(roots)),
			Total:   max(1, len(roots)),
		})
	}
	return stats, nil
}

func rebuildRootsIncrementally(ctx context.Context, roots []string, store store.Store, scanner *ScannerIndexer, progress ProgressFunc, startMessage string) (model.IndexStats, error) {
	if err := store.ResetIndexData(); err != nil {
		return model.IndexStats{}, err
	}
	if progress != nil {
		progress(ProgressEvent{
			Phase:   "root:start",
			Message: startMessage,
			Current: 0,
			Total:   max(1, len(roots)),
		})
	}

	entries := make([]model.FileEntry, 0, 1024)
	rootStates := make([]model.RootState, 0, len(roots))
	nextID := uint64(1)

	for idx, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		rootEntries, rootState, err := scanner.CollectRoot(ctx, root, &nextID)
		if err != nil {
			return model.IndexStats{}, err
		}
		if rootState.RootPath == "" {
			continue
		}
		if len(rootEntries) > 0 {
			if err := store.UpsertEntries(rootEntries); err != nil {
				return model.IndexStats{}, err
			}
		}
		entries = append(entries, rootEntries...)
		rootStates = append(rootStates, rootState)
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

	stats := buildStats(entries, rootStates, true, "Ready", "Planned")
	if err := store.SaveIndexStats(stats); err != nil {
		return model.IndexStats{}, err
	}
	return stats, nil
}

func applyEventWithPlatform(ctx context.Context, event watcher.FileEvent, roots []string, store store.Store, scanner *ScannerIndexer, progress ProgressFunc) (model.IndexStats, error) {
	_ = scanner
	_ = progress

	if isExcludedPath(event.Path, scanner.excludes) {
		if stats, ok, err := store.LoadIndexStats(); err == nil && ok {
			return stats, nil
		}
		return model.IndexStats{}, nil
	}

	root := matchRoot(event.Path, roots)
	if root == "" {
		if stats, ok, err := store.LoadIndexStats(); err == nil && ok {
			return stats, nil
		}
		return model.IndexStats{}, nil
	}

	info, err := os.Stat(event.Path)
	if err != nil {
		if removeErr := store.DeleteEntriesByPrefix(event.Path); removeErr != nil {
			return model.IndexStats{}, removeErr
		}
		return refreshStats(store, "Watching")
	}

	entry := model.FileEntry{
		ID:       stableID(event.Path),
		Name:     filepath.Base(event.Path),
		Path:     filepath.Dir(event.Path),
		FullPath: event.Path,
		Ext:      strings.TrimPrefix(strings.ToLower(filepath.Ext(event.Path)), "."),
		IsDir:    info.IsDir(),
		Size:     info.Size(),
		ModTime:  info.ModTime().Unix(),
		Platform: runtime.GOOS,
		RootPath: root,
	}

	if err := store.UpsertEntries([]model.FileEntry{entry}); err != nil {
		return model.IndexStats{}, err
	}
	return refreshStats(store, "Watching")
}

func refreshStats(store store.Store, watcherStatus string) (model.IndexStats, error) {
	entries, err := store.ListEntries()
	if err != nil {
		return model.IndexStats{}, err
	}
	folderCount := 0
	rootMap := map[string]*model.RootState{}
	for _, entry := range entries {
		state, ok := rootMap[entry.RootPath]
		if !ok {
			state = &model.RootState{
				RootPath:     entry.RootPath,
				Platform:     entry.Platform,
				LastUpdated:  time.Now().Format("2006-01-02 15:04:05"),
				Status:       "Ready",
				WatcherState: watcherStatus,
			}
			rootMap[entry.RootPath] = state
		}
		if entry.IsDir {
			folderCount++
		} else {
			state.FileCount++
		}
	}

	roots := make([]model.RootState, 0, len(rootMap))
	for _, state := range rootMap {
		roots = append(roots, *state)
	}

	stats := model.IndexStats{
		Ready:          true,
		Status:         "Ready",
		WatcherStatus:  watcherStatus,
		Progress:       100,
		IndexedFiles:   len(entries) - folderCount,
		IndexedFolders: folderCount,
		Roots:          roots,
	}
	if err := store.SaveIndexStats(stats); err != nil {
		return model.IndexStats{}, err
	}
	return stats, nil
}

func matchRoot(path string, roots []string) string {
	normalizedPath := filepath.Clean(path)
	best := ""
	for _, root := range roots {
		root = filepath.Clean(strings.TrimSpace(root))
		if root == "" {
			continue
		}
		if normalizedPath == root || strings.HasPrefix(normalizedPath, root+string(os.PathSeparator)) {
			if len(root) > len(best) {
				best = root
			}
		}
	}
	return best
}

func stableID(path string) uint64 {
	var result uint64 = 1469598103934665603
	for _, b := range []byte(strings.ToLower(path)) {
		result ^= uint64(b)
		result *= 1099511628211
	}
	return result
}

package indexer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"AnySearch/internal/core/model"
	"AnySearch/internal/core/store"
	"AnySearch/internal/core/watcher"
)

type Indexer interface {
	Build(ctx context.Context, roots []string) (model.IndexStats, error)
	Sync(ctx context.Context, roots []string) (model.IndexStats, error)
	ApplyEvent(ctx context.Context, event watcher.FileEvent, roots []string) (model.IndexStats, error)
}

type ProgressEvent struct {
	Phase        string `json:"phase"`
	RootPath     string `json:"rootPath"`
	Mode         string `json:"mode"`
	Message      string `json:"message"`
	CurrentPath  string `json:"currentPath"`
	ScannedCount int    `json:"scannedCount"`
	ElapsedMs    int64  `json:"elapsedMs"`
	Current      int    `json:"current"`
	Total        int    `json:"total"`
}

type ProgressFunc func(ProgressEvent)

type ScannerIndexer struct {
	store    store.Store
	excludes []string
	progress ProgressFunc
}

func NewScannerIndexer(store store.Store, excludes []string, progress ProgressFunc) *ScannerIndexer {
	return &ScannerIndexer{
		store:    store,
		excludes: normalizePaths(excludes),
		progress: progress,
	}
}

func NewDefaultIndexer(store store.Store, excludes []string, progress ProgressFunc) Indexer {
	return &defaultIndexer{
		store:    store,
		scanner:  NewScannerIndexer(store, excludes, progress),
		progress: progress,
	}
}

func (i *ScannerIndexer) CollectRoot(ctx context.Context, root string, nextID *uint64) ([]model.FileEntry, model.RootState, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, model.RootState{}, nil
	}
	if isExcludedPath(root, i.excludes) {
		return nil, model.RootState{}, nil
	}

	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, model.RootState{}, nil
	}

	entries := make([]model.FileEntry, 0, 512)
	rootFileCount := 0
	processed := 0

	walkErr := i.walkRoot(ctx, root, func(path string, d fs.DirEntry, info fs.FileInfo) error {
		entry := model.FileEntry{
			ID:       *nextID,
			Name:     d.Name(),
			Path:     filepath.Dir(path),
			FullPath: path,
			Ext:      strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
			IsDir:    d.IsDir(),
			Size:     info.Size(),
			ModTime:  info.ModTime().Unix(),
			Platform: runtime.GOOS,
			RootPath: root,
		}
		*nextID = *nextID + 1
		entries = append(entries, entry)
		processed++
		if !d.IsDir() {
			rootFileCount++
		}
		if i.progress != nil && processed%2000 == 0 {
			i.progress(ProgressEvent{
				Phase:        "scan:progress",
				RootPath:     root,
				Mode:         "scanner",
				Message:      fmt.Sprintf("正在扫描 %s，已处理 %d 个文件", root, processed),
				CurrentPath:  path,
				ScannedCount: processed,
				Current:      processed,
			})
		}
		return nil
	})
	if walkErr != nil && walkErr != context.Canceled {
		return nil, model.RootState{}, walkErr
	}

	return entries, model.RootState{
		RootPath:     root,
		Platform:     runtime.GOOS,
		FileCount:    rootFileCount,
		LastUpdated:  time.Now().Format("2006-01-02 15:04:05"),
		Status:       "Ready",
		WatcherState: "Planned",
	}, nil
}

func (i *ScannerIndexer) walkRoot(ctx context.Context, root string, visit func(path string, d fs.DirEntry, info fs.FileInfo) error) error {
	pending := []string{root}

	for len(pending) > 0 {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		dirPath := pending[len(pending)-1]
		pending = pending[:len(pending)-1]

		dir, err := os.Open(dirPath)
		if err != nil {
			continue
		}

		for {
			select {
			case <-ctx.Done():
				_ = dir.Close()
				return ctx.Err()
			default:
			}

			children, readErr := dir.ReadDir(256)
			for _, child := range children {
				childPath := filepath.Join(dirPath, child.Name())
				if isExcludedPath(childPath, i.excludes) {
					continue
				}

				info, infoErr := child.Info()
				if infoErr != nil {
					continue
				}

				if err := visit(childPath, child, info); err != nil {
					_ = dir.Close()
					return err
				}

				if child.IsDir() && !shouldSkipDirTraversal(childPath, child, info) {
					pending = append(pending, childPath)
				}
			}

			if readErr == nil {
				continue
			}
			if errors.Is(readErr, io.EOF) {
				break
			}
			break
		}

		_ = dir.Close()
	}

	return nil
}

func normalizePaths(paths []string) []string {
	normalized := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		normalizedPath := comparablePath(path)
		if normalizedPath == "" {
			continue
		}
		if _, ok := seen[normalizedPath]; ok {
			continue
		}
		seen[normalizedPath] = struct{}{}
		normalized = append(normalized, normalizedPath)
	}
	return normalized
}

func comparablePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}

func isExcludedPath(path string, excludes []string) bool {
	normalizedPath := comparablePath(path)
	if normalizedPath == "" {
		return false
	}
	for _, exclude := range excludes {
		if normalizedPath == exclude {
			return true
		}
		if strings.HasPrefix(normalizedPath, exclude+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

type defaultIndexer struct {
	store    store.Store
	scanner  *ScannerIndexer
	progress ProgressFunc
}

func (i *defaultIndexer) Build(ctx context.Context, roots []string) (model.IndexStats, error) {
	return buildWithPlatform(ctx, roots, i.store, i.scanner, i.progress)
}

func (i *defaultIndexer) Sync(ctx context.Context, roots []string) (model.IndexStats, error) {
	return syncWithPlatform(ctx, roots, i.store, i.scanner, i.progress)
}

func (i *defaultIndexer) ApplyEvent(ctx context.Context, event watcher.FileEvent, roots []string) (model.IndexStats, error) {
	return applyEventWithPlatform(ctx, event, roots, i.store, i.scanner, i.progress)
}

func persistEntries(store store.Store, entries []model.FileEntry, rootStates []model.RootState, progress ProgressFunc) (model.IndexStats, error) {
	sort.Slice(entries, func(a, b int) bool {
		return strings.ToLower(entries[a].FullPath) < strings.ToLower(entries[b].FullPath)
	})
	stats := buildStats(entries, rootStates, true, "Ready", "Planned")

	if progress != nil {
		progress(ProgressEvent{
			Phase:   "persist:start",
			Message: "正在写入索引数据",
			Current: 1,
			Total:   1,
		})
	}
	if err := store.ReplaceEntries(entries); err != nil {
		return model.IndexStats{}, err
	}
	if err := store.SaveIndexStats(stats); err != nil {
		return model.IndexStats{}, err
	}
	if progress != nil {
		progress(ProgressEvent{
			Phase:   "persist:done",
			Message: "索引数据写入完成",
			Current: 1,
			Total:   1,
		})
	}
	return stats, nil
}

func buildStats(entries []model.FileEntry, rootStates []model.RootState, ready bool, status string, watcherStatus string) model.IndexStats {
	folderCount := 0
	for _, entry := range entries {
		if entry.IsDir {
			folderCount++
		}
	}

	return model.IndexStats{
		Ready:          ready,
		Status:         status,
		WatcherStatus:  watcherStatus,
		IndexedFiles:   len(entries) - folderCount,
		IndexedFolders: folderCount,
		Roots:          rootStates,
	}
}

package watcher

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type FileEvent struct {
	Path string
	Op   string
}

type Watcher interface {
	Start(ctx context.Context) error
	Stop() error
	Events() <-chan FileEvent
}

type NoopWatcher struct {
	events chan FileEvent
}

func NewNoopWatcher() *NoopWatcher {
	return &NoopWatcher{
		events: make(chan FileEvent),
	}
}

func (w *NoopWatcher) Start(context.Context) error {
	return nil
}

func (w *NoopWatcher) Stop() error {
	close(w.events)
	return nil
}

func (w *NoopWatcher) Events() <-chan FileEvent {
	return w.events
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

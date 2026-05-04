//go:build windows

package watcher

import (
	"context"
	"os"
	"path/filepath"

	"github.com/fsnotify/fsnotify"
)

type FSNotifyWatcher struct {
	roots    []string
	excludes []string
	events   chan FileEvent
	watcher  *fsnotify.Watcher
}

func NewPlatformWatcher(roots []string, excludes []string) Watcher {
	return &FSNotifyWatcher{
		roots:    roots,
		excludes: normalizePaths(excludes),
		events:   make(chan FileEvent, 512),
	}
}

func (w *FSNotifyWatcher) Start(ctx context.Context) error {
	if w.watcher != nil {
		return nil
	}

	instance, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	w.watcher = instance

	for _, root := range w.roots {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if isExcludedPath(path, w.excludes) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				_ = w.watcher.Add(path)
			}
			return nil
		})
	}

	go func() {
		defer close(w.events)
		for {
			select {
			case <-ctx.Done():
				_ = w.Stop()
				return
			case event, ok := <-w.watcher.Events:
				if !ok {
					return
				}
				if isExcludedPath(event.Name, w.excludes) {
					continue
				}
				if event.Has(fsnotify.Create) {
					if info, err := os.Stat(event.Name); err == nil && info.IsDir() {
						_ = filepath.WalkDir(event.Name, func(path string, d os.DirEntry, err error) error {
							if err != nil {
								return nil
							}
							if isExcludedPath(path, w.excludes) {
								if d.IsDir() {
									return filepath.SkipDir
								}
								return nil
							}
							if d.IsDir() {
								_ = w.watcher.Add(path)
							}
							return nil
						})
					}
				}
				w.events <- FileEvent{
					Path: event.Name,
					Op:   event.Op.String(),
				}
			case _, ok := <-w.watcher.Errors:
				if !ok {
					return
				}
			}
		}
	}()

	return nil
}

func (w *FSNotifyWatcher) Stop() error {
	if w.watcher == nil {
		return nil
	}
	err := w.watcher.Close()
	w.watcher = nil
	return err
}

func (w *FSNotifyWatcher) Events() <-chan FileEvent {
	return w.events
}

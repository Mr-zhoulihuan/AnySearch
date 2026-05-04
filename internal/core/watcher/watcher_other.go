//go:build !linux && !windows

package watcher

func NewPlatformWatcher(roots []string, excludes []string) Watcher {
	_ = roots
	_ = excludes
	return NewNoopWatcher()
}

package application

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"AnySearch/internal/core/indexer"
	"AnySearch/internal/core/model"
	"AnySearch/internal/core/query"
	"AnySearch/internal/core/store"
	"AnySearch/internal/core/watcher"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type Service struct {
	mu             sync.RWMutex
	ctx            context.Context
	settings       model.Settings
	stats          model.IndexStats
	paused         bool
	buildStartedAt time.Time
	store          store.Store
	indexer        indexer.Indexer
	searcher       query.Searcher
	watcher        watcher.Watcher
}

func NewService() *Service {
	backendStore := store.NewBboltStore()
	service := &Service{
		settings: defaultSettings(),
		stats: model.IndexStats{
			Ready:         false,
			Status:        "Booting",
			WatcherStatus: "Planned",
			Progress:      0,
			Message:       "正在准备索引环境",
			ScannedCount:  0,
			ScanElapsedMs: 0,
			Priority:      "normal",
		},
		store: backendStore,
	}
	service.rebuildRuntimeLocked()
	return service
}

func (s *Service) rebuildRuntimeLocked() {
	if s.watcher != nil {
		_ = s.watcher.Stop()
	}
	s.indexer = indexer.NewDefaultIndexer(s.store, s.settings.ExcludePaths, func(event indexer.ProgressEvent) {
		s.mu.Lock()
		switch event.Phase {
		case "persist:start":
			s.stats.Progress = 97
		case "persist:done":
			s.stats.Progress = 99
		default:
			s.stats.Progress = estimateBuildProgress(event, s.settings.IndexRoots, s.stats.Progress)
		}
		s.stats.Status = "Building"
		if event.CurrentPath != "" {
			s.stats.LastEvent = event.CurrentPath
		} else if event.RootPath != "" {
			s.stats.LastEvent = event.RootPath
		}
		if event.Message != "" {
			s.stats.Message = event.Message
		}
		if event.ScannedCount > s.stats.ScannedCount {
			s.stats.ScannedCount = event.ScannedCount
		}
		elapsedMs := event.ElapsedMs
		if elapsedMs <= 0 && !s.buildStartedAt.IsZero() {
			elapsedMs = time.Since(s.buildStartedAt).Milliseconds()
		}
		if elapsedMs > 0 {
			s.stats.ScanElapsedMs = elapsedMs
		}
		s.stats.BackgroundMode = s.settings.IndexInBackground
		s.stats.Priority = normalizePriority(s.settings.IndexPriority)
		progressValue := s.stats.Progress
		lastEvent := s.stats.LastEvent
		scannedCount := s.stats.ScannedCount
		scanElapsedMs := s.stats.ScanElapsedMs
		s.mu.Unlock()
		s.emit("index:progress", map[string]any{
			"phase":         event.Phase,
			"rootPath":      event.RootPath,
			"mode":          event.Mode,
			"message":       event.Message,
			"currentPath":   event.CurrentPath,
			"lastEvent":     lastEvent,
			"scannedCount":  scannedCount,
			"scanElapsedMs": scanElapsedMs,
			"current":       event.Current,
			"total":         event.Total,
			"progress":      progressValue,
		})
	})
	if s.searcher == nil {
		s.searcher = query.NewService(s.store, func(event query.ProgressEvent) {
			s.mu.Lock()
			background := event.Background || s.stats.Status == "Ready"
			if !background {
				s.stats.Status = "Building"
				switch event.Phase {
				case "search:load":
					s.stats.Progress = max(s.stats.Progress, 96)
				case "search:build":
					if event.Total > 0 && event.Current > 0 {
						s.stats.Progress = max(s.stats.Progress, min(98, 96+(event.Current*2)/event.Total))
					} else {
						s.stats.Progress = max(s.stats.Progress, 97)
					}
				case "search:store":
					if event.Total > 0 && event.Current > 0 {
						s.stats.Progress = max(s.stats.Progress, min(99, 98+(event.Current*1)/event.Total))
					} else {
						s.stats.Progress = max(s.stats.Progress, 98)
					}
				case "search:done":
					s.stats.Progress = max(s.stats.Progress, 99)
				}
			} else {
				s.stats.Status = "Ready"
				s.stats.Progress = 100
			}
			if event.CurrentPath != "" {
				s.stats.LastEvent = event.CurrentPath
			}
			if event.Message != "" {
				s.stats.Message = event.Message
			}
			if event.Current > 0 {
				s.stats.ScannedCount = event.Current
			}
			elapsedMs := event.ElapsedMs
			if elapsedMs <= 0 && !s.buildStartedAt.IsZero() {
				elapsedMs = time.Since(s.buildStartedAt).Milliseconds()
			}
			if elapsedMs > 0 {
				s.stats.ScanElapsedMs = elapsedMs
			}
			progressValue := s.stats.Progress
			lastEvent := s.stats.LastEvent
			scannedCount := s.stats.ScannedCount
			scanElapsedMs := s.stats.ScanElapsedMs
			s.mu.Unlock()

			s.emit("index:progress", map[string]any{
				"phase":         event.Phase,
				"message":       event.Message,
				"background":    background,
				"currentPath":   event.CurrentPath,
				"lastEvent":     lastEvent,
				"scannedCount":  scannedCount,
				"scanElapsedMs": scanElapsedMs,
				"current":       event.Current,
				"total":         event.Total,
				"progress":      progressValue,
			})
		})
	}
	s.watcher = watcher.NewPlatformWatcher(s.settings.IndexRoots, s.settings.ExcludePaths)
}

func (s *Service) Startup(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx

	dbPath := defaultDBPath()
	if err := s.store.Open(dbPath); err != nil {
		s.stats.Status = "Store Error"
		s.mu.Unlock()
		return
	}

	if settings, ok, err := s.store.LoadSettings(); err == nil && ok {
		s.settings = settings
	}
	originalRoots := append([]string(nil), s.settings.IndexRoots...)
	s.settings = migrateIndexRootsIfNeeded(s.settings)
	s.settings.ExcludePaths = mergePathLists(s.settings.ExcludePaths, defaultExcludePaths(s.settings.IndexRoots))
	s.stats.BackgroundMode = s.settings.IndexInBackground
	s.stats.Priority = normalizePriority(s.settings.IndexPriority)
	_ = s.store.SaveSettings(s.settings)
	s.rebuildRuntimeLocked()

	if stats, ok, err := s.store.LoadIndexStats(); err == nil && ok {
		s.stats = stats
	}

	count, err := s.store.EntryCount()
	roots := append([]string(nil), s.settings.IndexRoots...)
	searcher := s.searcher
	rootsMigrated := !samePaths(originalRoots, roots)
	resumeStats := s.stats
	resumeSettings := s.settings
	s.mu.Unlock()

	needsRebuild := rootsMigrated
	if err == nil && !needsRebuild {
		switch {
		case count == 0:
			needsRebuild = true
		case statsMatchRoots(resumeStats, roots):
		case len(resumeStats.Roots) == 0:
			if entries, listErr := s.store.ListEntries(); listErr == nil && len(entries) > 0 {
				resumeStats = buildStatsFromEntries(entries, currentWatcherStatus(resumeSettings.IndexInBackground))
				needsRebuild = !statsMatchRoots(resumeStats, roots)
			} else {
				needsRebuild = true
			}
		default:
			needsRebuild = true
		}
	}

	if err == nil && needsRebuild {
		_ = s.buildLocked(roots)
	} else {
		if count > 0 && (len(resumeStats.Roots) == 0 || resumeStats.IndexedFiles+resumeStats.IndexedFolders == 0) {
			if entries, listErr := s.store.ListEntries(); listErr == nil && len(entries) > 0 {
				resumeStats = buildStatsFromEntries(entries, currentWatcherStatus(resumeSettings.IndexInBackground))
			}
		}
		resumeStats = normalizeReadyStats(resumeStats, resumeSettings)
		resumeStats.WatcherStatus = currentWatcherStatus(resumeSettings.IndexInBackground)
		if resumeStats.LastEvent == "" {
			resumeStats.LastEvent = "已加载本地索引"
		}
		resumeStats.Message = "已加载本地索引，等待增量同步"
		s.mu.Lock()
		s.stats = resumeStats
		_ = s.store.SaveIndexStats(s.stats)
		s.mu.Unlock()
		s.emit("index:ready", resumeStats)
		_ = searcher.Warmup(ctx)
	}
	s.startWatcherLoop()
}

func (s *Service) Search(request model.SearchRequest) (model.SearchResponse, error) {
	s.mu.RLock()
	ctx := s.ctx
	searcher := s.searcher
	status := s.stats.Status
	s.mu.RUnlock()

	response, err := searcher.Search(ctx, request)
	if err != nil {
		return model.SearchResponse{}, err
	}
	response.Status = status
	return response, nil
}

func (s *Service) GetIndexStats() model.IndexStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := s.stats
	if stats.Status == "Ready" && stats.Progress < 100 {
		stats = normalizeReadyStats(stats, s.settings)
		stats.Paused = s.paused
	}
	return stats
}

func (s *Service) GetSettings() model.Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Service) SaveSettings(settings model.Settings) error {
	s.mu.Lock()
	rootsChanged := !samePaths(s.settings.IndexRoots, settings.IndexRoots)
	excludesChanged := !samePaths(s.settings.ExcludePaths, settings.ExcludePaths)

	s.settings = settings
	s.settings.IndexPriority = normalizePriority(s.settings.IndexPriority)
	s.settings.ExcludePaths = mergePathLists(s.settings.ExcludePaths, defaultExcludePaths(s.settings.IndexRoots))
	s.stats.BackgroundMode = s.settings.IndexInBackground
	s.stats.Priority = s.settings.IndexPriority
	s.rebuildRuntimeLocked()
	roots := append([]string(nil), s.settings.IndexRoots...)
	ctxReady := s.ctx != nil
	if err := s.store.SaveSettings(s.settings); err != nil {
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()

	if ctxReady {
		if rootsChanged || excludesChanged {
			if err := s.buildLocked(roots); err != nil {
				return err
			}
		}
		s.startWatcherLoop()
	}
	return nil
}

func (s *Service) StartIndex(paths []string) error {
	s.mu.Lock()
	if len(paths) > 0 {
		s.settings.IndexRoots = paths
		s.settings.ExcludePaths = mergePathLists(s.settings.ExcludePaths, defaultExcludePaths(s.settings.IndexRoots))
		s.rebuildRuntimeLocked()
		if err := s.store.SaveSettings(s.settings); err != nil {
			s.mu.Unlock()
			return err
		}
	}

	s.paused = false
	s.stats.Paused = false
	roots := append([]string(nil), s.settings.IndexRoots...)
	s.mu.Unlock()

	if err := s.buildLocked(roots); err != nil {
		return err
	}
	s.startWatcherLoop()
	return nil
}

func (s *Service) RebuildIndex(path string) error {
	s.mu.Lock()
	roots := s.settings.IndexRoots
	if len(roots) == 0 {
		s.mu.Unlock()
		return errors.New("no index roots configured")
	}
	roots = append([]string(nil), roots...)
	s.mu.Unlock()
	_ = path
	return s.buildLocked(roots)
}

func (s *Service) ResetIndexState() error {
	s.mu.Lock()
	if s.watcher != nil {
		_ = s.watcher.Stop()
	}
	s.paused = false
	s.settings = defaultSettings()
	s.stats = model.IndexStats{
		Ready:          false,
		Status:         "Resetting",
		WatcherStatus:  "Planned",
		Progress:       0,
		LastEvent:      "",
		Message:        "正在重置索引配置并清理旧状态...",
		ScannedCount:   0,
		ScanElapsedMs:  0,
		InitialScan:    true,
		BackgroundMode: s.settings.IndexInBackground,
		Priority:       normalizePriority(s.settings.IndexPriority),
		IndexedFiles:   0,
		IndexedFolders: 0,
		Roots:          []model.RootState{},
	}
	ctxReady := s.ctx != nil
	roots := append([]string(nil), s.settings.IndexRoots...)
	resetStats := s.stats
	s.emit("index:ready", resetStats)
	s.emit("index:progress", resetStats)
	if err := s.store.ResetAll(); err != nil {
		s.mu.Unlock()
		return err
	}
	if err := s.store.SaveSettings(s.settings); err != nil {
		s.mu.Unlock()
		return err
	}
	s.rebuildRuntimeLocked()
	s.mu.Unlock()

	if ctxReady {
		if err := s.buildLocked(roots); err != nil {
			return err
		}
		s.startWatcherLoop()
	}
	return nil
}

func (s *Service) buildLocked(roots []string) error {
	s.mu.Lock()
	s.stats.Ready = false
	s.stats.Status = "Building"
	s.stats.Progress = 10
	s.stats.InitialScan = s.stats.IndexedFiles == 0
	s.stats.Message = initialScanMessage(roots)
	s.buildStartedAt = time.Now()
	s.stats.Roots = plannedRootStates(roots)
	s.stats.IndexedFiles = 0
	s.stats.IndexedFolders = 0
	s.stats.ScannedCount = 0
	s.stats.ScanElapsedMs = 0
	s.stats.WatcherStatus = "Planned"
	s.stats.LastEvent = ""
	ctx := s.ctx
	currentIndexer := s.indexer
	currentSearcher := s.searcher
	s.emit("index:progress", s.stats)
	s.mu.Unlock()

	stats, err := currentIndexer.Build(ctx, roots)
	if err != nil {
		s.mu.Lock()
		s.stats.Status = "Build Error"
		s.stats.Message = err.Error()
		if !s.buildStartedAt.IsZero() {
			s.stats.ScanElapsedMs = time.Since(s.buildStartedAt).Milliseconds()
		}
		s.buildStartedAt = time.Time{}
		s.mu.Unlock()
		s.emit("index:error", map[string]any{
			"message": err.Error(),
			"status":  s.stats.Status,
		})
		return err
	}

	s.mu.Lock()
	s.stats = normalizeReadyStats(stats, s.settings)
	if !s.buildStartedAt.IsZero() {
		s.stats.ScanElapsedMs = time.Since(s.buildStartedAt).Milliseconds()
	}
	if s.stats.ScannedCount == 0 {
		s.stats.ScannedCount = s.stats.IndexedFiles + s.stats.IndexedFolders
	}
	s.buildStartedAt = time.Time{}
	s.stats.Paused = s.paused
	readyStats := s.stats
	s.mu.Unlock()
	_ = s.store.SaveIndexStats(readyStats)
	s.emit("index:progress", map[string]any{
		"phase":         "build:ready",
		"message":       readyStats.Message,
		"lastEvent":     readyStats.LastEvent,
		"scannedCount":  readyStats.ScannedCount,
		"scanElapsedMs": readyStats.ScanElapsedMs,
		"current":       1,
		"total":         1,
	})
	s.emit("index:ready", readyStats)
	if err := currentSearcher.Refresh(ctx); err != nil {
		s.emit("index:progress", map[string]any{
			"phase":      "search:load:error",
			"message":    "文件索引已就绪，但加载搜索数据失�? " + err.Error(),
			"background": true,
			"progress":   100,
		})
	}
	return nil
}

func (s *Service) emit(eventName string, payload any) {
	if s.ctx == nil {
		return
	}
	wruntime.EventsEmit(s.ctx, eventName, payload)
}

func (s *Service) startWatcherLoop() {
	if s.ctx == nil || s.watcher == nil {
		return
	}

	if err := s.watcher.Start(s.ctx); err != nil {
		return
	}
	s.mu.Lock()
	if s.paused {
		s.stats.WatcherStatus = "Paused"
	} else {
		s.stats.WatcherStatus = currentWatcherStatus(s.settings.IndexInBackground)
	}
	currentStatus := s.stats.WatcherStatus
	lastEvent := s.stats.LastEvent
	s.mu.Unlock()
	s.emit("watcher:status", map[string]any{
		"status":    currentStatus,
		"lastEvent": lastEvent,
	})

	go func() {
		for event := range s.watcher.Events() {
			s.mu.RLock()
			paused := s.paused
			background := s.settings.IndexInBackground
			roots := append([]string(nil), s.settings.IndexRoots...)
			s.mu.RUnlock()

			if paused {
				continue
			}

			s.mu.Lock()
			s.stats.WatcherStatus = currentWatcherStatus(background)
			s.stats.LastEvent = event.Op + ": " + event.Path
			s.stats.Message = "正在处理文件系统变更"
			currentStatus := s.stats.WatcherStatus
			s.mu.Unlock()
			s.emit("watcher:status", map[string]any{
				"status":    currentStatus,
				"lastEvent": event.Op + ": " + event.Path,
			})

			if _, err := s.indexer.ApplyEvent(s.ctx, event, roots); err == nil {
				_ = s.searcher.Refresh(s.ctx)
				if stats, ok, loadErr := s.store.LoadIndexStats(); loadErr == nil && ok {
					s.mu.Lock()
					s.stats = stats
					s.stats.LastEvent = event.Op + ": " + event.Path
					s.stats.Message = "增量索引已更新"
					s.stats.BackgroundMode = s.settings.IndexInBackground
					s.stats.Priority = normalizePriority(s.settings.IndexPriority)
					s.stats.Paused = s.paused
					s.mu.Unlock()
					s.emit("index:ready", s.stats)
				}
			}
		}
	}()
}

func defaultSettings() model.Settings {
	roots := discoverDefaultRoots()

	return model.Settings{
		Theme:              "system",
		Language:           "zh-CN",
		RunInBackground:    true,
		LaunchAtStartup:    false,
		IndexInBackground:  true,
		EnableRealtime:     true,
		PreferUSNOnWindows: true,
		IndexPriority:      "normal",
		IndexRoots:         roots,
		ExcludePaths:       defaultExcludePaths(roots),
		ResultLimit:        200,
		DebounceMs:         160,
	}
}

func defaultDBPath() string {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(".", "data", "anysearch.db")
	}
	return filepath.Join(configDir, "AnySearch", "anysearch.db")
}

func migrateIndexRootsIfNeeded(settings model.Settings) model.Settings {
	if len(settings.IndexRoots) == 0 {
		settings.IndexRoots = discoverDefaultRoots()
		return settings
	}

	if len(settings.IndexRoots) == 1 && shouldResetToDefaultRoots(settings.IndexRoots[0]) {
		settings.IndexRoots = discoverDefaultRoots()
	}

	return settings
}

func shouldResetToDefaultRoots(root string) bool {
	if isLegacyRuntimeRoot(root) {
		return true
	}
	return !isFilesystemRoot(root)
}

func isLegacyRuntimeRoot(root string) bool {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "" {
		return false
	}

	if cwd, err := os.Getwd(); err == nil && filepath.Clean(cwd) == root {
		return true
	}

	if executable, err := os.Executable(); err == nil {
		execDir := filepath.Dir(executable)
		if filepath.Clean(execDir) == root {
			return true
		}
	}

	return false
}

func isFilesystemRoot(root string) bool {
	root = filepath.Clean(strings.TrimSpace(root))
	if root == "" {
		return false
	}
	parent := filepath.Dir(root)
	return parent == root
}

func normalizeReadyStats(stats model.IndexStats, settings model.Settings) model.IndexStats {
	stats.Progress = 100
	stats.Status = "Ready"
	stats.Message = "索引已就绪"
	if stats.ScannedCount == 0 {
		stats.ScannedCount = stats.IndexedFiles + stats.IndexedFolders
	}
	stats.InitialScan = false
	stats.BackgroundMode = settings.IndexInBackground
	stats.Priority = normalizePriority(settings.IndexPriority)
	return stats
}

func plannedRootStates(roots []string) []model.RootState {
	result := make([]model.RootState, 0, len(roots))
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		result = append(result, model.RootState{
			RootPath:     root,
			Platform:     runtime.GOOS,
			FileCount:    0,
			LastUpdated:  "",
			Status:       "Building",
			WatcherState: "Planned",
		})
	}
	return result
}

func estimateBuildProgress(event indexer.ProgressEvent, roots []string, currentProgress int) int {
	totalRoots := max(1, len(roots))
	rootIndex := rootPosition(event.RootPath, roots)
	startProgress := 10 + int((float64(rootIndex)/float64(totalRoots))*85)
	doneProgress := 10 + int((float64(rootIndex+1)/float64(totalRoots))*85)

	switch event.Phase {
	case "root:start":
		return max(currentProgress, startProgress)
	case "root:done":
		return max(currentProgress, min(95, doneProgress))
	case "usn:enumerate":
		// Keep progress on the current root start until we know the actual
		// record total; the real-time process is shown via batch counters.
		return max(currentProgress, startProgress)
	case "usn:resolve":
		if event.Total <= 0 || event.Current <= 0 {
			return max(currentProgress, startProgress)
		}
		ratio := float64(event.Current) / float64(event.Total)
		if ratio < 0 {
			ratio = 0
		}
		if ratio > 1 {
			ratio = 1
		}
		estimated := startProgress + int(float64(doneProgress-startProgress)*ratio)
		return max(currentProgress, min(95, estimated))
	case "scan:progress":
		if event.Current <= 0 {
			return max(currentProgress, startProgress)
		}
		// We do not know the final item count ahead of time, so use a capped
		// logarithmic estimate to keep progress moving within the current root.
		ratio := math.Log10(float64(event.Current)+1) / 6.0
		if ratio < 0.05 {
			ratio = 0.05
		}
		if ratio > 0.96 {
			ratio = 0.96
		}
		estimated := startProgress + int(float64(doneProgress-startProgress)*ratio)
		return max(currentProgress, min(95, estimated))
	default:
		if event.Total > 0 && event.Current > 0 {
			return min(95, max(10, (event.Current*100)/event.Total))
		}
		return currentProgress
	}
}

func rootPosition(root string, roots []string) int {
	if strings.TrimSpace(root) == "" {
		return 0
	}
	normalizedRoot := filepath.Clean(strings.TrimSpace(root))
	if runtime.GOOS == "windows" {
		normalizedRoot = strings.ToLower(normalizedRoot)
	}
	for idx, candidate := range roots {
		candidate = filepath.Clean(strings.TrimSpace(candidate))
		if runtime.GOOS == "windows" {
			candidate = strings.ToLower(candidate)
		}
		if candidate == normalizedRoot {
			return idx
		}
	}
	return 0
}

func statsMatchRoots(stats model.IndexStats, roots []string) bool {
	statsRoots := make([]string, 0, len(stats.Roots))
	for _, root := range stats.Roots {
		statsRoots = append(statsRoots, root.RootPath)
	}
	return samePaths(statsRoots, roots)
}

func currentWatcherStatus(background bool) string {
	if background {
		return "Watching (Background)"
	}
	return "Watching"
}

func buildStatsFromEntries(entries []model.FileEntry, watcherStatus string) model.IndexStats {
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

func (s *Service) PauseIndexing() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paused = true
	s.stats.Paused = true
	s.stats.WatcherStatus = "Paused"
	s.stats.Message = "索引已暂停"
	s.emit("watcher:status", map[string]any{
		"status":    s.stats.WatcherStatus,
		"lastEvent": s.stats.LastEvent,
	})
	return nil
}

func (s *Service) ResumeIndexing() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paused = false
	s.stats.Paused = false
	s.stats.WatcherStatus = currentWatcherStatus(s.settings.IndexInBackground)
	s.stats.Message = "索引已恢复"
	s.emit("watcher:status", map[string]any{
		"status":    s.stats.WatcherStatus,
		"lastEvent": s.stats.LastEvent,
	})
	return nil
}

func (s *Service) UpdateIndexingMode(background bool, priority string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings.IndexInBackground = background
	s.settings.IndexPriority = normalizePriority(priority)
	s.stats.BackgroundMode = s.settings.IndexInBackground
	s.stats.Priority = s.settings.IndexPriority
	if s.paused {
		s.stats.WatcherStatus = "Paused"
	} else {
		s.stats.WatcherStatus = currentWatcherStatus(background)
	}
	s.stats.Message = "索引模式已更新"
	if err := s.store.SaveSettings(s.settings); err != nil {
		return err
	}
	s.emit("index:ready", s.stats)
	return nil
}

func initialScanMessage(roots []string) string {
	if len(roots) > 1 {
		return "首次全盘索引中，正在扫描多个磁盘，可能需要几分钟"
	}
	if len(roots) == 1 {
		return "首次全盘索引中，正在扫描 " + roots[0]
	}
	return "首次索引中，正在准备扫描范围"
}

func normalizePriority(priority string) string {
	switch priority {
	case "low", "normal", "high":
		return priority
	default:
		return "normal"
	}
}

func defaultExcludePaths(roots []string) []string {
	paths := make([]string, 0, len(roots)*3+6)
	if runtime.GOOS == "windows" {
		for _, root := range roots {
			root = strings.TrimSpace(root)
			if root == "" {
				continue
			}
			paths = append(paths,
				filepath.Join(root, "$Recycle.Bin"),
				filepath.Join(root, "System Volume Information"),
				filepath.Join(root, "Windows", "Temp"),
			)
		}
		if tempDir := strings.TrimSpace(os.TempDir()); tempDir != "" {
			paths = append(paths, tempDir)
		}
		return uniquePaths(paths)
	}

	paths = append(paths, "/proc", "/sys", "/dev", "/run", "/tmp", "/var/tmp", "/var/cache")
	if tempDir := strings.TrimSpace(os.TempDir()); tempDir != "" {
		paths = append(paths, tempDir)
	}
	return uniquePaths(paths)
}

func mergePathLists(current []string, defaults []string) []string {
	merged := make([]string, 0, len(current)+len(defaults))
	merged = append(merged, current...)
	merged = append(merged, defaults...)
	return uniquePaths(merged)
}

func uniquePaths(paths []string) []string {
	normalized := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		key := filepath.Clean(path)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, filepath.Clean(path))
	}
	return normalized
}

func samePaths(left []string, right []string) bool {
	normalizedLeft := uniquePaths(left)
	normalizedRight := uniquePaths(right)
	if len(normalizedLeft) != len(normalizedRight) {
		return false
	}
	rightSet := make(map[string]struct{}, len(normalizedRight))
	for _, path := range normalizedRight {
		key := filepath.Clean(path)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		rightSet[key] = struct{}{}
	}
	for _, path := range normalizedLeft {
		key := filepath.Clean(path)
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if _, ok := rightSet[key]; !ok {
			return false
		}
	}
	return true
}

func max(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}

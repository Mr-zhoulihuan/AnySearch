package query

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"AnySearch/internal/core/model"
	"AnySearch/internal/core/store"
)

type Searcher interface {
	Search(ctx context.Context, request model.SearchRequest) (model.SearchResponse, error)
	Warmup(ctx context.Context) error
	Refresh(ctx context.Context) error
}

type ProgressEvent struct {
	Phase       string
	Message     string
	CurrentPath string
	Current     int
	Total       int
	ElapsedMs   int64
	Background  bool
}

type ProgressFunc func(ProgressEvent)

type Service struct {
	store                  store.Store
	mu                     sync.RWMutex
	indexed                bool
	searchIndexReady       bool
	searchIndexBuilding    bool
	searchIndexRebuildNext bool
	entryCount             int
	entries                []model.FileEntry
	pathToIndex            map[string]int
	progress               ProgressFunc
}

func NewService(store store.Store, progress ProgressFunc) *Service {
	return &Service{
		store:       store,
		pathToIndex: map[string]int{},
		progress:    progress,
	}
}

func (s *Service) Search(ctx context.Context, request model.SearchRequest) (model.SearchResponse, error) {
	startedAt := time.Now()
	if err := s.ensureIndex(ctx); err != nil {
		return model.SearchResponse{}, err
	}

	query := request.Query
	limit := request.Limit
	offset := request.Offset
	if limit <= 0 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	normalizedQuery := strings.ToLower(strings.TrimSpace(query))
	tokens := splitQuery(normalizedQuery)
	if normalizedQuery == "" {
		s.mu.RLock()
		indexedFiles := s.entryCount
		s.mu.RUnlock()
		return model.SearchResponse{
			Query:        query,
			Total:        0,
			ElapsedMs:    int(time.Since(startedAt).Milliseconds()),
			Items:        []model.FileEntry{},
			IndexedFiles: indexedFiles,
			Status:       "Idle",
		}, nil
	}

	s.mu.RLock()
	entries := append([]model.FileEntry(nil), s.entries...)
	pathToIndex := s.pathToIndex
	searchIndexReady := s.searchIndexReady
	s.mu.RUnlock()

	matchedIndexes := []int(nil)
	if searchIndexReady {
		var err error
		matchedIndexes, err = s.candidateIndexesFromStore(entries, pathToIndex, normalizedQuery, tokens)
		if err != nil {
			return model.SearchResponse{}, err
		}
	}
	if !searchIndexReady || (len(matchedIndexes) == 0 && normalizedQuery != "") {
		matchedIndexes = fallbackIndexes(entries, normalizedQuery, tokens)
	}
	matches := make([]model.FileEntry, 0, len(matchedIndexes))
	for _, index := range matchedIndexes {
		entry := entries[index]
		if !matchesFilters(entry, request) {
			continue
		}
		entry.Score = scoreEntry(entry, normalizedQuery, tokens)
		matches = append(matches, entry)
	}

	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].Score == matches[j].Score {
			return compareBySort(matches[i], matches[j], request.Sort)
		}
		switch request.Sort {
		case "name", "modTime", "size":
			return compareBySort(matches[i], matches[j], request.Sort)
		default:
			return matches[i].Score > matches[j].Score
		}
	})

	total := len(matches)
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}

	return model.SearchResponse{
		Query:        query,
		Total:        total,
		ElapsedMs:    int(time.Since(startedAt).Milliseconds()),
		Items:        matches[offset:end],
		IndexedFiles: len(entries),
		Status:       "Ready",
	}, nil
}

func (s *Service) Refresh(ctx context.Context) error {
	entries, err := s.loadEntries(ctx)
	if err != nil {
		return err
	}
	s.scheduleBackgroundRebuild(ctx, entries)
	return nil
}

func (s *Service) Warmup(ctx context.Context) error {
	_, err := s.loadEntriesWithState(ctx, false)
	return err
}

func (s *Service) ensureIndex(ctx context.Context) error {
	count, err := s.store.EntryCount()
	if err != nil {
		return err
	}

	s.mu.RLock()
	ready := s.indexed && count == s.entryCount
	s.mu.RUnlock()
	if ready {
		return nil
	}

	return s.Refresh(ctx)
}

func (s *Service) loadEntries(ctx context.Context) ([]model.FileEntry, error) {
	return s.loadEntriesWithState(ctx, true)
}

func (s *Service) loadEntriesWithState(_ context.Context, autoRebuild bool) ([]model.FileEntry, error) {
	startedAt := time.Now()
	if s.progress != nil {
		s.progress(ProgressEvent{
			Phase:     "search:load",
			Message:   "正在加载已写入索引记录",
			ElapsedMs: 0,
		})
	}
	entries, err := s.store.ListEntries()
	if err != nil {
		return nil, err
	}
	if s.progress != nil {
		s.progress(ProgressEvent{
			Phase:     "search:load",
			Message:   "已加载索引记录，准备构建搜索索引",
			Current:   len(entries),
			Total:     len(entries),
			ElapsedMs: time.Since(startedAt).Milliseconds(),
		})
	}

	pathToIndex := make(map[string]int, len(entries))
	for idx, entry := range entries {
		pathToIndex[entry.FullPath] = idx
	}

	searchIndexReady := false
	if autoRebuild {
		searchIndexReady = false
	} else {
		hasIndexes, indexErr := s.store.HasSearchIndexes()
		if indexErr != nil {
			return nil, indexErr
		}
		searchIndexReady = hasIndexes
	}

	s.mu.Lock()
	s.entries = entries
	s.pathToIndex = pathToIndex
	s.entryCount = len(entries)
	s.indexed = true
	s.searchIndexReady = searchIndexReady
	s.mu.Unlock()
	return entries, nil
}

func (s *Service) scheduleBackgroundRebuild(ctx context.Context, entries []model.FileEntry) {
	if ctx == nil {
		ctx = context.Background()
	}
	snapshot := append([]model.FileEntry(nil), entries...)

	s.mu.Lock()
	if s.searchIndexBuilding {
		s.searchIndexRebuildNext = true
		s.mu.Unlock()
		return
	}
	s.searchIndexBuilding = true
	s.searchIndexRebuildNext = false
	s.mu.Unlock()

	go s.rebuildSearchIndexes(ctx, snapshot)
}

func (s *Service) rebuildSearchIndexes(ctx context.Context, entries []model.FileEntry) {
	startedAt := time.Now()
	persistentPrefix := map[string][]string{}
	persistentToken := map[string][]string{}

	for idx, entry := range entries {
		name := normalizeText(entry.Name)
		for _, prefix := range buildPrefixes(name) {
			persistentPrefix[prefix] = appendUniqueString(persistentPrefix[prefix], entry.FullPath)
		}

		for _, token := range tokenize(entry.Name, entry.FullPath) {
			persistentToken[token] = appendUniqueString(persistentToken[token], entry.FullPath)
		}
		if s.progress != nil && ((idx+1)%2000 == 0 || idx+1 == len(entries)) {
			s.progress(ProgressEvent{
				Phase:       "search:build",
				Message:     fmt.Sprintf("正在后台构建搜索索引，已处理 %d / %d 条记录", idx+1, len(entries)),
				CurrentPath: entry.FullPath,
				Current:     idx + 1,
				Total:       len(entries),
				ElapsedMs:   time.Since(startedAt).Milliseconds(),
				Background:  true,
			})
		}
	}

	if s.progress != nil {
		s.progress(ProgressEvent{
			Phase:      "search:store",
			Message:    "正在后台写入搜索索引",
			Current:    0,
			Total:      len(persistentPrefix) + len(persistentToken),
			ElapsedMs:  time.Since(startedAt).Milliseconds(),
			Background: true,
		})
	}
	if err := s.store.ReplaceSearchIndexes(persistentPrefix, persistentToken, func(update store.SearchIndexWriteProgress) {
		if s.progress == nil {
			return
		}
		total := len(persistentPrefix) + len(persistentToken)
		current := update.Current
		message := "正在后台写入搜索索引"
		if update.Phase == "search:store:token" {
			current += len(persistentPrefix)
			message = fmt.Sprintf("正在后台写入搜索索引(Token)，已写入 %d / %d 条记录", current, total)
		} else {
			message = fmt.Sprintf("正在后台写入搜索索引(Prefix)，已写入 %d / %d 条记录", current, total)
		}
		s.progress(ProgressEvent{
			Phase:      "search:store",
			Message:    message,
			Current:    current,
			Total:      total,
			ElapsedMs:  time.Since(startedAt).Milliseconds(),
			Background: true,
		})
	}); err != nil {
		s.finishBackgroundRebuild(ctx, len(entries), false)
		return
	}

	s.mu.Lock()
	if s.entryCount == len(entries) && !s.searchIndexRebuildNext {
		s.searchIndexReady = true
	}
	s.mu.Unlock()
	if s.progress != nil {
		s.progress(ProgressEvent{
			Phase:      "search:done",
			Message:    "后台搜索索引构建完成",
			Current:    len(entries),
			Total:      len(entries),
			ElapsedMs:  time.Since(startedAt).Milliseconds(),
			Background: true,
		})
	}
	s.finishBackgroundRebuild(ctx, len(entries), true)
}

func (s *Service) finishBackgroundRebuild(ctx context.Context, entryCount int, success bool) {
	s.mu.Lock()
	needsRebuild := s.searchIndexRebuildNext || (success && s.entryCount != entryCount)
	s.searchIndexBuilding = false
	s.searchIndexRebuildNext = false
	if !success {
		s.searchIndexReady = false
	}
	s.mu.Unlock()

	if needsRebuild {
		_ = s.Refresh(ctx)
	}
}

func splitQuery(query string) []string {
	return strings.Fields(strings.TrimSpace(query))
}

func (s *Service) candidateIndexesFromStore(entries []model.FileEntry, pathToIndex map[string]int, query string, tokens []string) ([]int, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	if query == "" {
		indexes := make([]int, 0, len(entries))
		for i := range entries {
			indexes = append(indexes, i)
		}
		return indexes, nil
	}

	sets := make([]map[string]struct{}, 0, len(tokens)+1)
	if prefixPaths, err := s.store.LoadPrefixMatches(query); err == nil && len(prefixPaths) > 0 {
		sets = append(sets, sliceToPathSet(prefixPaths))
	} else if err != nil {
		return nil, err
	}

	for _, token := range tokens {
		tokenPaths, err := s.store.LoadTokenMatches(token)
		if err != nil {
			return nil, err
		}
		if len(tokenPaths) > 0 {
			sets = append(sets, sliceToPathSet(tokenPaths))
		}
	}

	if len(sets) == 0 {
		return nil, nil
	}

	result := sets[0]
	for _, set := range sets[1:] {
		result = intersectPathSets(result, set)
	}

	indexes := make([]int, 0, len(result))
	for path := range result {
		if idx, ok := pathToIndex[path]; ok && containsAll(entries[idx], tokens, query) {
			indexes = append(indexes, idx)
		}
	}
	return indexes, nil
}

func containsAll(entry model.FileEntry, tokens []string, query string) bool {
	name := normalizeText(entry.Name)
	fullPath := normalizeText(entry.FullPath)
	if query != "" && (strings.HasPrefix(name, query) || strings.Contains(name, query) || strings.Contains(fullPath, query)) {
		return true
	}
	for _, token := range tokens {
		if !strings.Contains(name, token) && !strings.Contains(fullPath, token) {
			return false
		}
	}
	return len(tokens) > 0
}

func scoreEntry(entry model.FileEntry, query string, tokens []string) int {
	name := strings.ToLower(entry.Name)
	fullPath := strings.ToLower(entry.FullPath)
	score := 0

	if query == "" {
		return 1
	}

	switch {
	case strings.HasPrefix(name, query):
		score += 180
	case strings.Contains(name, query):
		score += 100
	case strings.Contains(fullPath, query):
		score += 35
	}

	for _, token := range tokens {
		switch {
		case strings.HasPrefix(name, token):
			score += 100
		case strings.Contains(name, token):
			score += 60
		case strings.Contains(fullPath, token):
			score += 25
		}
	}
	return score
}

func normalizeText(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func buildPrefixes(name string) []string {
	name = normalizeText(name)
	if name == "" {
		return nil
	}

	limit := len([]rune(name))
	if limit > 12 {
		limit = 12
	}

	runes := []rune(name)
	result := make([]string, 0, limit)
	for i := 1; i <= limit; i++ {
		result = append(result, string(runes[:i]))
	}
	return result
}

func appendUniqueString(items []string, value string) []string {
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}

func tokenize(parts ...string) []string {
	result := make([]string, 0, 16)
	seen := map[string]struct{}{}

	for _, part := range parts {
		for _, token := range splitByDelimiters(normalizeText(part)) {
			if token == "" {
				continue
			}
			if _, ok := seen[token]; ok {
				continue
			}
			seen[token] = struct{}{}
			result = append(result, token)

			ext := strings.TrimPrefix(filepath.Ext(token), ".")
			if ext != "" && ext != token {
				if _, ok := seen[ext]; !ok {
					seen[ext] = struct{}{}
					result = append(result, ext)
				}
			}
		}
	}

	return result
}

func splitByDelimiters(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return false
		}
		return true
	})
}

func sliceToPathSet(values []string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func matchesFilters(entry model.FileEntry, request model.SearchRequest) bool {
	switch request.Type {
	case "file":
		if entry.IsDir {
			return false
		}
	case "dir":
		if !entry.IsDir {
			return false
		}
	}

	ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(request.Ext)), ".")
	if ext != "" && strings.ToLower(entry.Ext) != ext {
		return false
	}

	return true
}

func compareBySort(left, right model.FileEntry, sortKey string) bool {
	switch sortKey {
	case "name":
		return strings.ToLower(left.Name) < strings.ToLower(right.Name)
	case "modTime":
		if left.ModTime == right.ModTime {
			return strings.ToLower(left.Name) < strings.ToLower(right.Name)
		}
		return left.ModTime > right.ModTime
	case "size":
		if left.Size == right.Size {
			return strings.ToLower(left.Name) < strings.ToLower(right.Name)
		}
		return left.Size > right.Size
	default:
		return strings.ToLower(left.Name) < strings.ToLower(right.Name)
	}
}

func intersectPathSets(left, right map[string]struct{}) map[string]struct{} {
	if len(left) > len(right) {
		left, right = right, left
	}
	result := make(map[string]struct{}, len(left))
	for key := range left {
		if _, ok := right[key]; ok {
			result[key] = struct{}{}
		}
	}
	return result
}

func fallbackIndexes(entries []model.FileEntry, query string, tokens []string) []int {
	indexes := make([]int, 0, min(len(entries), 1024))
	for idx, entry := range entries {
		if containsAll(entry, tokens, query) {
			indexes = append(indexes, idx)
		}
	}
	return indexes
}

func min(left, right int) int {
	if left < right {
		return left
	}
	return right
}

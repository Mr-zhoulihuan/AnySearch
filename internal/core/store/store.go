package store

import "AnySearch/internal/core/model"

type SearchIndexWriteProgress struct {
	Phase   string
	Current int
	Total   int
}

type Store interface {
	Open(path string) error
	Close() error
	ResetAll() error
	ResetIndexData() error
	SaveSettings(settings model.Settings) error
	LoadSettings() (model.Settings, bool, error)
	SaveIndexStats(stats model.IndexStats) error
	LoadIndexStats() (model.IndexStats, bool, error)
	SaveJournalCursor(cursor model.JournalCursor) error
	LoadJournalCursor(rootPath string) (model.JournalCursor, bool, error)
	ReplaceEntries(entries []model.FileEntry) error
	UpsertEntries(entries []model.FileEntry) error
	DeleteEntries(paths []string) error
	DeleteEntriesByPrefix(prefix string) error
	ListEntries() ([]model.FileEntry, error)
	ListEntriesByRoot(rootPath string) ([]model.FileEntry, error)
	EntryCount() (int, error)
	HasSearchIndexes() (bool, error)
	ReplaceSearchIndexes(prefix map[string][]string, token map[string][]string, progress func(SearchIndexWriteProgress)) error
	LoadPrefixMatches(prefix string) ([]string, error)
	LoadTokenMatches(token string) ([]string, error)
}

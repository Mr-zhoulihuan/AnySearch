package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"AnySearch/internal/core/model"

	bolt "go.etcd.io/bbolt"
)

var (
	bucketMeta        = []byte("meta")
	bucketEntries     = []byte("entries")
	bucketJournal     = []byte("journal")
	bucketPrefixIndex = []byte("prefix_index")
	bucketTokenIndex  = []byte("token_index")
	keySettings       = []byte("settings")
	keyIndexStats     = []byte("index_stats")
	errDBNotOpened    = errors.New("bbolt store is not opened")
)

type BboltStore struct {
	db *bolt.DB
}

func NewBboltStore() *BboltStore {
	return &BboltStore{}
}

func (s *BboltStore) Open(path string) error {
	if s.db != nil {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	db, err := bolt.Open(path, 0o600, nil)
	if err != nil {
		return err
	}

	err = db.Update(func(tx *bolt.Tx) error {
		for _, bucket := range [][]byte{bucketMeta, bucketEntries, bucketJournal, bucketPrefixIndex, bucketTokenIndex} {
			if _, err := tx.CreateBucketIfNotExists(bucket); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		_ = db.Close()
		return err
	}

	s.db = db
	return nil
}

func (s *BboltStore) Close() error {
	if s.db == nil {
		return nil
	}
	err := s.db.Close()
	s.db = nil
	return err
}

func (s *BboltStore) ResetAll() error {
	if s.db == nil {
		return errDBNotOpened
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		for _, bucketName := range [][]byte{bucketMeta, bucketEntries, bucketJournal, bucketPrefixIndex, bucketTokenIndex} {
			if err := tx.DeleteBucket(bucketName); err != nil && !errors.Is(err, bolt.ErrBucketNotFound) {
				return err
			}
			if _, err := tx.CreateBucket(bucketName); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *BboltStore) ResetIndexData() error {
	if s.db == nil {
		return errDBNotOpened
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		for _, bucketName := range [][]byte{bucketEntries, bucketJournal, bucketPrefixIndex, bucketTokenIndex} {
			if err := tx.DeleteBucket(bucketName); err != nil && !errors.Is(err, bolt.ErrBucketNotFound) {
				return err
			}
			if _, err := tx.CreateBucket(bucketName); err != nil {
				return err
			}
		}

		meta := tx.Bucket(bucketMeta)
		if meta == nil {
			return errDBNotOpened
		}
		if err := meta.Delete(keyIndexStats); err != nil {
			return err
		}
		return nil
	})
}

func (s *BboltStore) SaveSettings(settings model.Settings) error {
	return s.putJSON(bucketMeta, keySettings, settings)
}

func (s *BboltStore) LoadSettings() (model.Settings, bool, error) {
	var settings model.Settings
	ok, err := s.getJSON(bucketMeta, keySettings, &settings)
	return settings, ok, err
}

func (s *BboltStore) SaveIndexStats(stats model.IndexStats) error {
	return s.putJSON(bucketMeta, keyIndexStats, stats)
}

func (s *BboltStore) LoadIndexStats() (model.IndexStats, bool, error) {
	var stats model.IndexStats
	ok, err := s.getJSON(bucketMeta, keyIndexStats, &stats)
	return stats, ok, err
}

func (s *BboltStore) SaveJournalCursor(cursor model.JournalCursor) error {
	return s.putJSON(bucketJournal, []byte(cursor.RootPath), cursor)
}

func (s *BboltStore) LoadJournalCursor(rootPath string) (model.JournalCursor, bool, error) {
	var cursor model.JournalCursor
	ok, err := s.getJSON(bucketJournal, []byte(rootPath), &cursor)
	return cursor, ok, err
}

func (s *BboltStore) ReplaceEntries(entries []model.FileEntry) error {
	if s.db == nil {
		return errDBNotOpened
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		if err := tx.DeleteBucket(bucketEntries); err != nil && !errors.Is(err, bolt.ErrBucketNotFound) {
			return err
		}

		bucket, err := tx.CreateBucket(bucketEntries)
		if err != nil {
			return err
		}

		for _, entry := range entries {
			data, err := json.Marshal(entry)
			if err != nil {
				return err
			}
			if err := bucket.Put([]byte(entry.FullPath), data); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *BboltStore) UpsertEntries(entries []model.FileEntry) error {
	if s.db == nil {
		return errDBNotOpened
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketEntries)
		if bucket == nil {
			return errDBNotOpened
		}
		for _, entry := range entries {
			data, err := json.Marshal(entry)
			if err != nil {
				return err
			}
			if err := bucket.Put([]byte(entry.FullPath), data); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *BboltStore) DeleteEntries(paths []string) error {
	if s.db == nil {
		return errDBNotOpened
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketEntries)
		if bucket == nil {
			return errDBNotOpened
		}
		for _, path := range paths {
			if err := bucket.Delete([]byte(path)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *BboltStore) DeleteEntriesByPrefix(prefix string) error {
	if s.db == nil {
		return errDBNotOpened
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketEntries)
		if bucket == nil {
			return errDBNotOpened
		}

		keys := make([][]byte, 0, 32)
		cursor := bucket.Cursor()
		for key, _ := cursor.First(); key != nil; key, _ = cursor.Next() {
			if string(key) == prefix || strings.HasPrefix(string(key), prefix+string(os.PathSeparator)) {
				keyCopy := make([]byte, len(key))
				copy(keyCopy, key)
				keys = append(keys, keyCopy)
			}
		}

		for _, key := range keys {
			if err := bucket.Delete(key); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *BboltStore) ListEntries() ([]model.FileEntry, error) {
	if s.db == nil {
		return nil, errDBNotOpened
	}

	result := make([]model.FileEntry, 0, 256)
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketEntries)
		if bucket == nil {
			return nil
		}
		return bucket.ForEach(func(_, value []byte) error {
			var entry model.FileEntry
			if err := json.Unmarshal(value, &entry); err != nil {
				return err
			}
			result = append(result, entry)
			return nil
		})
	})
	return result, err
}

func (s *BboltStore) ListEntriesByRoot(rootPath string) ([]model.FileEntry, error) {
	entries, err := s.ListEntries()
	if err != nil {
		return nil, err
	}

	result := make([]model.FileEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.RootPath == rootPath {
			result = append(result, entry)
		}
	}
	return result, nil
}

func (s *BboltStore) EntryCount() (int, error) {
	if s.db == nil {
		return 0, errDBNotOpened
	}

	count := 0
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketEntries)
		if bucket == nil {
			count = 0
			return nil
		}
		count = bucket.Stats().KeyN
		return nil
	})
	return count, err
}

func (s *BboltStore) HasSearchIndexes() (bool, error) {
	if s.db == nil {
		return false, errDBNotOpened
	}

	hasIndexes := false
	err := s.db.View(func(tx *bolt.Tx) error {
		for _, bucketName := range [][]byte{bucketPrefixIndex, bucketTokenIndex} {
			bucket := tx.Bucket(bucketName)
			if bucket == nil {
				continue
			}
			cursor := bucket.Cursor()
			key, _ := cursor.First()
			if key != nil {
				hasIndexes = true
				return nil
			}
		}
		return nil
	})
	return hasIndexes, err
}

func (s *BboltStore) ReplaceSearchIndexes(prefix map[string][]string, token map[string][]string, progress func(SearchIndexWriteProgress)) error {
	if s.db == nil {
		return errDBNotOpened
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		for _, name := range [][]byte{bucketPrefixIndex, bucketTokenIndex} {
			if err := tx.DeleteBucket(name); err != nil && !errors.Is(err, bolt.ErrBucketNotFound) {
				return err
			}
			if _, err := tx.CreateBucket(name); err != nil {
				return err
			}
		}

		if err := putStringSliceIndex(tx.Bucket(bucketPrefixIndex), prefix, "search:store:prefix", progress); err != nil {
			return err
		}
		if err := putStringSliceIndex(tx.Bucket(bucketTokenIndex), token, "search:store:token", progress); err != nil {
			return err
		}
		return nil
	})
}

func (s *BboltStore) LoadPrefixMatches(prefix string) ([]string, error) {
	return s.getStringSlice(bucketPrefixIndex, []byte(prefix))
}

func (s *BboltStore) LoadTokenMatches(token string) ([]string, error) {
	return s.getStringSlice(bucketTokenIndex, []byte(token))
}

func (s *BboltStore) putJSON(bucketName, key []byte, value any) error {
	if s.db == nil {
		return errDBNotOpened
	}

	data, err := json.Marshal(value)
	if err != nil {
		return err
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketName)
		if bucket == nil {
			return errDBNotOpened
		}
		return bucket.Put(key, data)
	})
}

func (s *BboltStore) getJSON(bucketName, key []byte, dst any) (bool, error) {
	if s.db == nil {
		return false, errDBNotOpened
	}

	found := false
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketName)
		if bucket == nil {
			return nil
		}
		value := bucket.Get(key)
		if value == nil {
			return nil
		}
		found = true
		return json.Unmarshal(value, dst)
	})
	return found, err
}

func (s *BboltStore) getStringSlice(bucketName, key []byte) ([]string, error) {
	if s.db == nil {
		return nil, errDBNotOpened
	}

	var result []string
	err := s.db.View(func(tx *bolt.Tx) error {
		bucket := tx.Bucket(bucketName)
		if bucket == nil {
			result = nil
			return nil
		}
		value := bucket.Get(key)
		if value == nil {
			result = nil
			return nil
		}
		return json.Unmarshal(value, &result)
	})
	return result, err
}

func putStringSliceIndex(bucket *bolt.Bucket, values map[string][]string, phase string, progress func(SearchIndexWriteProgress)) error {
	if bucket == nil {
		return errDBNotOpened
	}

	current := 0
	total := len(values)
	for key, items := range values {
		data, err := json.Marshal(items)
		if err != nil {
			return err
		}
		if err := bucket.Put([]byte(key), data); err != nil {
			return err
		}
		current++
		if progress != nil && (current%500 == 0 || current == total) {
			progress(SearchIndexWriteProgress{
				Phase:   phase,
				Current: current,
				Total:   total,
			})
		}
	}
	return nil
}

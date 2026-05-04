package model

type JournalCursor struct {
	RootPath    string `json:"rootPath"`
	JournalID   uint64 `json:"journalId"`
	NextUSN     int64  `json:"nextUsn"`
	LastReadUSN int64  `json:"lastReadUsn"`
}

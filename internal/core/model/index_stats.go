package model

type RootState struct {
	RootPath     string `json:"rootPath"`
	Platform     string `json:"platform"`
	FileCount    int    `json:"fileCount"`
	LastUpdated  string `json:"lastUpdated"`
	Status       string `json:"status"`
	WatcherState string `json:"watcherState"`
}

type IndexStats struct {
	Ready          bool        `json:"ready"`
	Status         string      `json:"status"`
	WatcherStatus  string      `json:"watcherStatus"`
	Progress       int         `json:"progress"`
	LastEvent      string      `json:"lastEvent"`
	Message        string      `json:"message"`
	ScannedCount   int         `json:"scannedCount"`
	ScanElapsedMs  int64       `json:"scanElapsedMs"`
	InitialScan    bool        `json:"initialScan"`
	Paused         bool        `json:"paused"`
	BackgroundMode bool        `json:"backgroundMode"`
	Priority       string      `json:"priority"`
	IndexedFiles   int         `json:"indexedFiles"`
	IndexedFolders int         `json:"indexedFolders"`
	Roots          []RootState `json:"roots"`
}

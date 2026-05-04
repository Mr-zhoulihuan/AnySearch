package model

type FileEntry struct {
	ID       uint64 `json:"id"`
	ParentID uint64 `json:"parentId"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	FullPath string `json:"fullPath"`
	Ext      string `json:"ext"`
	IsDir    bool   `json:"isDir"`
	Size     int64  `json:"size"`
	ModTime  int64  `json:"modTime"`
	Platform string `json:"platform"`
	RootPath string `json:"rootPath"`
	Score    int    `json:"score"`
}

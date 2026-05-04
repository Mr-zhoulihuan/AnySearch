package model

type SearchRequest struct {
	Query  string `json:"query"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
	Type   string `json:"type"`
	Ext    string `json:"ext"`
	Sort   string `json:"sort"`
}

type SearchResponse struct {
	Query        string      `json:"query"`
	Total        int         `json:"total"`
	ElapsedMs    int         `json:"elapsedMs"`
	Items        []FileEntry `json:"items"`
	IndexedFiles int         `json:"indexedFiles"`
	Status       string      `json:"status"`
}

package model

type Settings struct {
	Theme              string   `json:"theme"`
	Language           string   `json:"language"`
	RunInBackground    bool     `json:"runInBackground"`
	LaunchAtStartup    bool     `json:"launchAtStartup"`
	IndexInBackground  bool     `json:"indexInBackground"`
	EnableRealtime     bool     `json:"enableRealtime"`
	PreferUSNOnWindows bool     `json:"preferUSNOnWindows"`
	IndexPriority      string   `json:"indexPriority"`
	IndexRoots         []string `json:"indexRoots"`
	ExcludePaths       []string `json:"excludePaths"`
	ResultLimit        int      `json:"resultLimit"`
	DebounceMs         int      `json:"debounceMs"`
}

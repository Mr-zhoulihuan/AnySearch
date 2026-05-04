package model

type VolumeInfo struct {
	RootPath     string `json:"rootPath"`
	VolumeName   string `json:"volumeName"`
	FileSystem   string `json:"fileSystem"`
	DriveType    string `json:"driveType"`
	SerialNumber uint32 `json:"serialNumber"`
	IsNTFS       bool   `json:"isNTFS"`
}

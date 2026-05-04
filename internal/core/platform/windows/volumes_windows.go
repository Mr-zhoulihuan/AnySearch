//go:build windows

package windows

import (
	"fmt"
	"strings"

	"AnySearch/internal/core/model"

	"golang.org/x/sys/windows"
)

const (
	driveTypeUnknown   = 0
	driveTypeNoRootDir = 1
	driveTypeRemovable = 2
	driveTypeFixed     = 3
	driveTypeRemote    = 4
	driveTypeCDROM     = 5
	driveTypeRAMDisk   = 6
)

func DiscoverVolumes() ([]model.VolumeInfo, error) {
	volumes := make([]model.VolumeInfo, 0, 8)

	for letter := 'A'; letter <= 'Z'; letter++ {
		root := fmt.Sprintf("%c:\\", letter)
		ptr, err := windows.UTF16PtrFromString(root)
		if err != nil {
			continue
		}

		driveType := windows.GetDriveType(ptr)
		if driveType == driveTypeUnknown || driveType == driveTypeNoRootDir {
			continue
		}

		volumeName := make([]uint16, windows.MAX_PATH+1)
		fileSystemName := make([]uint16, windows.MAX_PATH+1)
		var serialNumber uint32
		var maxComponentLength uint32
		var fileSystemFlags uint32

		if err := windows.GetVolumeInformation(
			ptr,
			&volumeName[0], uint32(len(volumeName)),
			&serialNumber,
			&maxComponentLength,
			&fileSystemFlags,
			&fileSystemName[0], uint32(len(fileSystemName)),
		); err != nil {
			continue
		}

		fsName := windows.UTF16ToString(fileSystemName)
		volumes = append(volumes, model.VolumeInfo{
			RootPath:     root,
			VolumeName:   windows.UTF16ToString(volumeName),
			FileSystem:   fsName,
			DriveType:    driveTypeName(driveType),
			SerialNumber: serialNumber,
			IsNTFS:       strings.EqualFold(fsName, "NTFS"),
		})
	}

	return volumes, nil
}

func driveTypeName(driveType uint32) string {
	switch driveType {
	case driveTypeRemovable:
		return "removable"
	case driveTypeFixed:
		return "fixed"
	case driveTypeRemote:
		return "network"
	case driveTypeCDROM:
		return "cdrom"
	case driveTypeRAMDisk:
		return "ramdisk"
	default:
		return "unknown"
	}
}

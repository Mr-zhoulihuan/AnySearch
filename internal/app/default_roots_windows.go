//go:build windows

package application

import (
	"sort"

	winplatform "AnySearch/internal/core/platform/windows"
)

func discoverDefaultRoots() []string {
	volumes, err := winplatform.DiscoverVolumes()
	if err != nil {
		return []string{`C:\`}
	}

	roots := make([]string, 0, len(volumes))
	for _, volume := range volumes {
		if volume.DriveType != "fixed" {
			continue
		}
		roots = append(roots, volume.RootPath)
	}

	if len(roots) == 0 {
		return []string{`C:\`}
	}

	sort.Strings(roots)
	return roots
}

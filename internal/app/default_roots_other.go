//go:build !windows

package application

func discoverDefaultRoots() []string {
	return []string{"/"}
}

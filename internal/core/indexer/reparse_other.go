//go:build !windows

package indexer

import "io/fs"

func shouldSkipDirTraversal(_ string, d fs.DirEntry, info fs.FileInfo) bool {
	if !d.IsDir() {
		return false
	}
	return d.Type()&fs.ModeSymlink != 0 || info.Mode()&fs.ModeSymlink != 0
}

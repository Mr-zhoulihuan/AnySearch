//go:build windows

package indexer

import (
	"io/fs"

	"golang.org/x/sys/windows"
)

func shouldSkipDirTraversal(path string, d fs.DirEntry, info fs.FileInfo) bool {
	if !d.IsDir() {
		return false
	}
	if d.Type()&fs.ModeSymlink != 0 || info.Mode()&fs.ModeSymlink != 0 {
		return true
	}

	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attributes, err := windows.GetFileAttributes(pathPtr)
	if err != nil {
		return false
	}
	return attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

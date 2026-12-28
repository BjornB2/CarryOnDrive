//go:build darwin

package main

import (
	"path/filepath"
	"syscall"
)

// Apple's exFAT FSKit can change the stat inode after the file grows. SQLite's
// POSIX VFS then correctly refuses writes as SQLITE_READONLY_DBMOVED. The stock
// dotfile VFS uses atomic directory creation for locking instead of inode locks.
// Every connection to such a file must use this same VFS.
func filesystemVFS(path string) string {
	var st syscall.Statfs_t
	if syscall.Statfs(filepath.Dir(path), &st) != nil {
		return ""
	}
	name := []byte{}
	for _, c := range st.Fstypename {
		if c == 0 {
			break
		}
		name = append(name, byte(c))
	}
	if string(name) == "exfat" {
		return "unix-dotfile"
	}
	return ""
}

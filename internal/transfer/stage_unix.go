//go:build darwin || linux

package transfer

import (
	"os"
	"syscall"
)

func Capacity(path string) (int64, int64) {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return -1, -1
	}
	return int64(st.Blocks) * int64(st.Bsize), int64(st.Bavail) * int64(st.Bsize)
}

func identity(f *os.File) (fileID, error) {
	var s syscall.Stat_t
	if err := syscall.Fstat(int(f.Fd()), &s); err != nil {
		return fileID{}, err
	}
	return fileID{uint64(s.Dev), uint64(s.Ino), uint64(s.Nlink)}, nil
}

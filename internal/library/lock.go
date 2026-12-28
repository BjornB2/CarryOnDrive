//go:build darwin || linux

package library

import (
	"os"
	"syscall"
)

func exclusive(f *os.File) (locked, busy bool) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	return err == nil, err == syscall.EWOULDBLOCK
}
func capacity(path string) (int64, int64) {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return -1, -1
	}
	return int64(st.Blocks) * int64(st.Bsize), int64(st.Bavail) * int64(st.Bsize)
}

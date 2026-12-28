package library

import (
	"os"
	"syscall"
	"unsafe"
)

func exclusive(f *os.File) (locked, busy bool) {
	var ov syscall.Overlapped
	result, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx").Call(f.Fd(), 3, 0, 1, 0, uintptr(unsafe.Pointer(&ov)))
	return result != 0, result == 0 && err == syscall.Errno(33) // ERROR_LOCK_VIOLATION
}
func capacity(path string) (int64, int64) {
	var free, total int64
	p, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return -1, -1
	}
	result, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&total)), 0)
	if result == 0 {
		return -1, -1
	}
	return total, free
}

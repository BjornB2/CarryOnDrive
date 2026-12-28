package library

import (
	"syscall"
	"unsafe"
)

func windowsMemory() (int64, int64) {
	var m struct {
		Length, Load uint32
		Total, Free  uint64
		Rest         [5]uint64
	}
	m.Length = uint32(unsafe.Sizeof(m))
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m)))
	if ok == 0 {
		return 0, 0
	}
	return int64(m.Total), int64(m.Free)
}

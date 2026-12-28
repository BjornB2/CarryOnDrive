package transfer

import (
	"os"
	"syscall"
	"unsafe"
)

func Capacity(path string) (int64, int64) {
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

func identity(f *os.File) (fileID, error) {
	var s syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &s); err != nil {
		return fileID{}, err
	}
	return fileID{uint64(s.VolumeSerialNumber), uint64(s.FileIndexHigh)<<32 | uint64(s.FileIndexLow), uint64(s.NumberOfLinks)}, nil
}

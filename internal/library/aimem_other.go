//go:build !windows

package library

func windowsMemory() (int64, int64) { return 0, 0 }

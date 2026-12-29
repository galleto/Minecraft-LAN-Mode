package sysinfo

import (
	"syscall"
	"unsafe"
)

// memoryStatusEx es MEMORYSTATUSEX de la API de Windows.
type memoryStatusEx struct {
	length, load                                                      uint32
	totalPhys, availPhys, totalPage, availPage, totalVirt, avail, ext uint64
}

func memoryMB() int {
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")
	var m memoryStatusEx
	m.length = uint32(unsafe.Sizeof(m))
	if ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return 0
	}
	return int(m.totalPhys >> 20)
}

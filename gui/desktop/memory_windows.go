package desktop

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

var getMemory = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

func kernelMemory(pid int) (float64, float64) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return 0, 0
	}
	defer windows.CloseHandle(h)
	// PROCESS_MEMORY_COUNTERS
	var m struct {
		Size, Faults     uint32
		Peak, WorkingSet uintptr
		Other            [6]uintptr
	}
	m.Size = uint32(unsafe.Sizeof(m))
	ok, _, _ := getMemory.Call(uintptr(h), uintptr(unsafe.Pointer(&m)), uintptr(m.Size))
	if ok == 0 {
		return 0, 0
	}
	return float64(m.WorkingSet), float64(m.Peak)
}

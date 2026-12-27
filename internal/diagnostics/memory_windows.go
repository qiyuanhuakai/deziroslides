package diagnostics

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var readProcessMemory = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// PROCESS_MEMORY_COUNTERS_EX2, followed by a fallback to EX for older systems.
type processCounters struct {
	size, faults                                         uint32
	peakWS, ws, peakPaged, paged, peakNonPaged, nonPaged uintptr
	pagefile, peakPagefile, private, privateWS           uintptr
	sharedCommit                                         uint64
}

func processMemory(m *Memory) {
	var c processCounters
	if readProcessMemory.Find() != nil {
		return
	}
	for _, n := range []uintptr{unsafe.Sizeof(c), unsafe.Offsetof(c.privateWS)} {
		c = processCounters{size: uint32(n)}
		if ok, _, _ := readProcessMemory.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&c)), n); ok != 0 {
			m.Resident = uint64(c.ws)
			m.PrivateResident = uint64(c.privateWS)
			m.PrivateCommit = uint64(c.private)
			m.PeakResident = uint64(c.peakWS)
			m.PeakCommit = uint64(c.peakPagefile)
			return
		}
	}
}

var globalMemory = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

func Available() int64 {
	var status struct {
		length, load                                            uint32
		total, available, swap, free, virtual, unused, extended uint64
	}
	status.length = uint32(unsafe.Sizeof(status))
	if ok, _, _ := globalMemory.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return 0
	}
	return int64(status.available)
}

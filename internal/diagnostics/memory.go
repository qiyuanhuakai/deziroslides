// Package diagnostics samples process and application counters on request.
// Counters overlap. Never sum resident, committed, heap or cache bytes.
package diagnostics

import (
	"runtime"
	"runtime/metrics"
)

type Memory struct {
	Resident        uint64 `json:"residentBytes"`
	PeakResident    uint64 `json:"peakResidentBytes,omitempty"`
	Proportional    uint64 `json:"pssBytes,omitempty"`
	PrivateResident uint64 `json:"privateResidentBytes,omitempty"`
	PrivateCommit   uint64 `json:"privateCommitBytes,omitempty"`
	PeakCommit      uint64 `json:"peakCommitBytes,omitempty"`
	HeapLive        uint64 `json:"goLiveAfterGCBytes"`
	HeapAllocated   uint64 `json:"goAllocatedBytes"`
	HeapReserved    uint64 `json:"goHeapReservedBytes"`
	HeapReleased    uint64 `json:"goHeapReleasedBytes"`
	GoRetained      uint64 `json:"goRetainedBytes"`
	Objects         uint64 `json:"goObjects"`
	Collections     uint64 `json:"gcCycles"`
	Goroutines      int    `json:"goroutines"`
	NativeThreads   int    `json:"threads,omitempty"`
	ChildCount      int    `json:"children,omitempty"`
}

func MemoryNow() Memory {
	keys := [...]string{"/gc/heap/live:bytes", "/memory/classes/heap/objects:bytes", "/memory/classes/heap/unused:bytes", "/memory/classes/heap/free:bytes", "/memory/classes/heap/released:bytes", "/memory/classes/total:bytes", "/gc/heap/objects:objects", "/gc/cycles/total:gc-cycles"}
	samples := make([]metrics.Sample, len(keys))
	for i, k := range keys {
		samples[i].Name = k
	}
	metrics.Read(samples)
	val := func(i int) uint64 {
		if samples[i].Value.Kind() != metrics.KindUint64 {
			return 0
		}
		return samples[i].Value.Uint64()
	}
	m := Memory{HeapLive: val(0), HeapAllocated: val(1), HeapReserved: val(1) + val(2) + val(3) + val(4), HeapReleased: val(4), GoRetained: val(5) - min(val(5), val(4)), Objects: val(6), Collections: val(7), Goroutines: runtime.NumGoroutine()}
	processMemory(&m)
	return m
}

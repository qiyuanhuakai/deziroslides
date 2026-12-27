package diagnostics

import (
	"bytes"
	"os"
	"strconv"
)

func readProcFields(b []byte) map[string]uint64 {
	out := map[string]uint64{}
	for line := range bytes.Lines(b) {
		k, v, _ := bytes.Cut(line, []byte(":"))
		parts := bytes.Fields(v)
		if len(parts) == 0 {
			continue
		}
		n, err := strconv.ParseUint(string(parts[0]), 10, 64)
		if err != nil {
			continue
		}
		if len(parts) == 2 && string(parts[1]) == "kB" {
			n *= 1024
		}
		out[string(k)] = n
	}
	return out
}
func processMemory(m *Memory) {
	status, _ := os.ReadFile("/proc/self/status")
	smaps, _ := os.ReadFile("/proc/self/smaps_rollup")
	s, a := readProcFields(status), readProcFields(smaps)
	m.Resident = a["Rss"]
	if m.Resident == 0 {
		m.Resident = s["VmRSS"]
	}
	m.PeakResident = s["VmHWM"]
	m.Proportional = a["Pss"]
	m.PrivateResident = a["Private_Clean"] + a["Private_Dirty"] + a["Private_Hugetlb"]
	m.NativeThreads = int(s["Threads"])
}

func Available() int64 {
	b, _ := os.ReadFile("/proc/meminfo")
	return int64(readProcFields(b)["MemAvailable"])
}

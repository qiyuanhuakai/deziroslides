//go:build !windows && !linux

package diagnostics

func processMemory(*Memory) {}

func Available() int64 { return 0 }

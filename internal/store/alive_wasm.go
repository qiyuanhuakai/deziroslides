package store

// Browsers cannot prove another process has exited. Never reclaim its draft.
func processAlive(int) bool { return true }

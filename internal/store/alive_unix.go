//go:build !windows && !wasm

package store

import "syscall"

func processAlive(pid int) bool {
	if pid > 1<<31-1 {
		return false
	}
	return syscall.Kill(pid, 0) != syscall.ESRCH
}

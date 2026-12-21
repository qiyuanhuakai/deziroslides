//go:build !windows

package dzs

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func openSource(name string) (*os.File, error) { return os.Open(name) }

func lockExisting(f *os.File) bool { return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB) == nil }

func uniqueFile(_ *os.File, st os.FileInfo) bool {
	info, ok := st.Sys().(*syscall.Stat_t)
	return ok && info.Nlink == 1
}

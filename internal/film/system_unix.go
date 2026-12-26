//go:build !windows

package film

import (
	"os/exec"

	"golang.org/x/sys/unix"
)

func command(*exec.Cmd) {}
func Free(path string) (int64, error) {
	var s unix.Statfs_t
	if e := unix.Statfs(path, &s); e != nil {
		return 0, e
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}

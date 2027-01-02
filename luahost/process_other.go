//go:build !windows && !js && !wasip1

package luahost

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}

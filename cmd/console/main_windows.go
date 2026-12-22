// The editor is a Windows GUI executable. A console-subsystem launcher lets
// cmd.exe and PowerShell wait for it and keeps all three streams intact.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	self, err := os.Executable()
	if err == nil {
		app := filepath.Join(filepath.Dir(self), "..", "DeziroSlides.exe")
		cmd := exec.Command(app, os.Args[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		err = cmd.Run()
	}
	if err == nil {
		return
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.ExitCode())
	}
	fmt.Fprintln(os.Stderr, "DeziroSlides:", err)
	os.Exit(1)
}

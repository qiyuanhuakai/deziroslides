//go:build !dzscli

package main

import "os"

const consoleEntry = false

func main() {
	args := os.Args[1:]
	// Retain command support for existing integrations and the desktop updater.
	if len(args) > 0 && handleCommand(args) {
		return
	}
	runEditor(args)
}

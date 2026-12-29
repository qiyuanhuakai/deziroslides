//go:build !dzscli

package app

const consoleEntry = false

func run(args []string) {
	// Retain command support for existing integrations and the desktop updater.
	if len(args) > 0 && handleCommand(args) {
		return
	}
	runEditor(args)
}

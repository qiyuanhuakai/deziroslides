//go:build dzscli

package app

import (
	"fmt"
	"io"
	"log"
	"os"
	"slices"
)

const consoleEntry = true

func run(args []string) {
	if len(args) == 0 {
		fmt.Print(commandHelp())
		return
	}
	// Keep structured stdout and stderr free of platform library logs.
	if slices.Contains(args, "--json") {
		log.SetOutput(io.Discard)
	}
	if handleCommand(args) {
		return
	}
	fmt.Fprintln(os.Stderr, "Unknown command. Run dzs --help for usage.")
	os.Exit(2)
}

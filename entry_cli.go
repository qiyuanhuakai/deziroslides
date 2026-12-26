//go:build dzscli

package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"slices"
)

const consoleEntry = true

func main() {
	args := os.Args[1:]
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

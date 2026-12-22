//go:build dzscli

package main

import (
	"fmt"
	"os"
)

const consoleEntry = true

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Print(commandHelp())
		return
	}
	if handleCommand(args) {
		return
	}
	// MCP deliberately shares a visible document with the human editor.
	if args[0] == "--mcp" {
		runEditor(args)
		return
	}
	fmt.Fprintln(os.Stderr, "Unknown command. Run dzs --help for usage.")
	os.Exit(2)
}

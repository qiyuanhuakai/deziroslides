package main

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/mcp"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func describeCommands(args []string, w io.Writer) error {
	name := ""
	structured := false
	for _, arg := range args {
		switch {
		case arg == "--json" && !structured:
			structured = true
		case arg == "" || strings.HasPrefix(arg, "-") || name != "":
			return outputProblem("INVALID_ARGUMENT")
		default:
			name = arg
		}
	}
	catalog := mcp.CommandCatalog()
	names := catalog["command_names"].([]string)
	variants := store.Obj(catalog["command_schema"])["oneOf"].([]O)
	if name == "" {
		if structured {
			return json.NewEncoder(w).Encode(catalog)
		}
		names = slices.Sorted(slices.Values(names))
		_, err := fmt.Fprintln(w, strings.Join(names, "\n")+"\n\nRun dzs commands TYPE to inspect a command.")
		return err
	}
	i := slices.Index(names, name)
	if i < 0 {
		return outputProblem("INVALID_COMMAND")
	}
	schema := store.With(variants[i], O{"type": "object"})
	enc := json.NewEncoder(w)
	if !structured {
		enc.SetIndent("", "  ")
	}
	return enc.Encode(schema)
}

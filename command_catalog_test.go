package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestCommandCatalog(t *testing.T) {
	var out bytes.Buffer
	if err := describeCommands(nil, &out); err != nil {
		t.Fatal(err)
	}
	names := out.String()
	for _, name := range store.CommandNames() {
		if !strings.Contains("\n"+names, "\n"+name+"\n") {
			t.Fatal(name)
		}
		out.Reset()
		if err := describeCommands([]string{name, "--json"}, &out); err != nil {
			t.Fatal(name, err)
		}
		var schema O
		if err := json.Unmarshal(out.Bytes(), &schema); err != nil || store.Obj(store.Obj(schema["properties"])["type"])["const"] != name {
			t.Fatal(name, err, schema)
		}
	}
	for _, args := range [][]string{{"bad"}, {"--unknown"}, {"--json", "--json"}, {"edit_grid", "insert_slide"}} {
		if describeCommands(args, &out) == nil {
			t.Fatal(args)
		}
	}
}

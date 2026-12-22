package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSkillPath(t *testing.T) {
	root := t.TempDir()
	for range 2 {
		path, err := extractSkill(root)
		if err != nil || !filepath.IsAbs(path) || filepath.Base(path) != "SKILL.md" {
			t.Fatal(path, err)
		}
		for _, rel := range []string{"agents/openai.yaml", "../../docs/mcp.md", "../../docs/cli.md", "../../scripts/mcp-guide.mjs", "../../scripts/mcp-explore.mjs"} {
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), rel)); err != nil {
				t.Fatal(err)
			}
		}
	}
	help := commandHelp()
	if strings.Contains(help, "mcpServers") || strings.Contains(help, "--mcp") {
		t.Fatal("unexpected top-level MCP configuration")
	}
	for name, flags := range fileCommands {
		var info commandInfo
		for _, c := range commands {
			if c.name == name {
				info = c
				break
			}
		}
		if info.name == "" || !strings.Contains(help, name) {
			t.Fatalf("missing help for %s", name)
		}
		for _, option := range strings.Fields(flags) {
			if !strings.Contains(info.usage+" "+info.details, "--"+strings.TrimSuffix(option, "=")) {
				t.Fatalf("missing %s --%s", name, option)
			}
		}
	}
	for _, flag := range []string{"--version", "--skill-path", "mcp --help", "--check-feed"} {
		if !strings.Contains(help, flag) {
			t.Fatal(flag)
		}
	}
	help = mcpHelp()
	for _, word := range []string{"dzs mcp", "--gui", "--package", "--output-dir", "mcpServers", "[mcp_servers.deziroslides]"} {
		if !strings.Contains(help, word) {
			t.Fatal(word)
		}
	}
}

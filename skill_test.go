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
		for _, rel := range []string{"agents/openai.yaml", "../../docs/mcp.md", "../../scripts/mcp-guide.mjs", "../../scripts/mcp-explore.mjs"} {
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), rel)); err != nil {
				t.Fatal(err)
			}
		}
	}
	help := commandHelp()
	for _, word := range []string{"--version", "--skill-path", "--mcp", "--output-dir", "mcpServers", "[mcp_servers.deziroslides]"} {
		if !strings.Contains(help, word) {
			t.Fatal(word)
		}
	}
}

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestInstalledSkillMatchesEmbeddedFiles(t *testing.T) {
	list, err := os.ReadFile("packaging/skill-files.txt")
	if err != nil {
		t.Fatal(err)
	}
	var embedded []string
	err = fs.WalkDir(bundledSkill, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			embedded = append(embedded, name)
		}
		return err
	})
	if err != nil || strings.Join(embedded, "\n")+"\n" != string(list) {
		t.Fatalf("update/installer resources differ from embedded skill: %v %v", embedded, err)
	}
	root := t.TempDir()
	file, err := extractSkill(root)
	if err != nil {
		t.Fatal(err)
	}
	if stable, err := checkSkill(root, false); err != nil || file != stable {
		t.Fatal(stable, err)
	}
	if err = os.WriteFile(file, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := checkSkill(root, false); err == nil {
		t.Fatal("modified skill was silently accepted")
	}
	if b, _ := os.ReadFile(file); string(b) != "edited" {
		t.Fatal("modified skill was overwritten")
	}
}

func TestUpdateProtectsUnrelatedCLIData(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "bin")
	if err := checkUpdateBin(bin); err != nil {
		t.Fatal(err)
	}
	skill, err := extractSkill(filepath.Join(bin, "resources"))
	if err != nil {
		t.Fatal(err)
	}
	cli := "dzs"
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, cli), []byte("cli"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := checkUpdateBin(bin); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{filepath.Join(bin, "personal.txt"), skill} {
		if err := os.WriteFile(f, []byte("edited"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := checkUpdateBin(bin); err == nil || !strings.Contains(err.Error(), f) {
			t.Fatal("unprotected file", f, err)
		}
		if err := os.Remove(f); err != nil {
			t.Fatal(err)
		}
	}
}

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

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func commandHelp() string {
	command := "deziroslides"
	if runtime.GOOS == "windows" {
		if exe, err := os.Executable(); err == nil {
			command = filepath.Join(filepath.Dir(exe), "bin", "deziroslides.exe")
			if _, err := os.Stat(command); err != nil {
				command = exe
			}
		}
	}
	quoted, _ := json.Marshal(command)
	return fmt.Sprintf(`DeziroSlides v%s

Usage
  deziroslides [presentation.dzs]                   Open the editor
  deziroslides --help | --version
  deziroslides --skill-path                         Print the absolute path to SKILL.md
  deziroslides inspect FILE [--json]
  deziroslides validate FILE [--full] [--json]
  deziroslides export FILE OUTPUT [--preflight] [--overwrite]
  deziroslides convert INPUT OUTPUT [--overwrite]
  deziroslides unpack FILE DIRECTORY
  deziroslides pack DIRECTORY OUTPUT [--overwrite]

Examples
  deziroslides validate "My slides.dzs" --full --json
  deziroslides export "My slides.dzs" talk.html
  deziroslides export "My slides.dzs" talk.pdf --pages 1-3 --preflight

MCP (stdio)
  deziroslides --mcp [FILE] [--package FILE]... [--output-dir DIRECTORY]

Add this server to your MCP client's configuration and restart the client.
Use absolute paths. Add a document after --mcp to open it in the editor.
Grant an existing output directory with --output-dir to enable exports.

  {
    "mcpServers": {
      "deziroslides": {
        "command": %s,
        "args": ["--mcp"]
      }
    }
  }

Codex (config.toml)
  [mcp_servers.deziroslides]
  command = %s
  args = ["--mcp"]

Bundled agent skill
  Run deziroslides --skill-path to locate deziro-assembly-animator.
  The first call extracts its files to the user cache. No client is configured.

More commands and examples
  https://github.com/qiyuanhuakai/deziroslides/blob/main/docs/dzs.md
  https://github.com/qiyuanhuakai/deziroslides/blob/main/docs/mcp.md
`, version, quoted, quoted)
}

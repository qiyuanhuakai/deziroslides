package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

func commandHelp() string {
	command := "dzs"
	if exe, err := os.Executable(); err == nil {
		if consoleEntry {
			command = exe
		} else if runtime.GOOS == "windows" {
			command = filepath.Join(filepath.Dir(exe), "bin", "dzs.exe")
		}
	}
	quoted, _ := json.Marshal(command)
	return fmt.Sprintf(`DeziroSlides v%s

Usage
  dzs --help | --version
  dzs --skill-path                         Print the absolute path to SKILL.md
  dzs inspect FILE [--json]
  dzs validate FILE [--full] [--json]
  dzs export FILE OUTPUT [--preflight] [--overwrite]
  dzs convert INPUT OUTPUT [--overwrite]
  dzs unpack FILE DIRECTORY
  dzs pack DIRECTORY OUTPUT [--overwrite]

Examples
  dzs validate "My slides.dzs" --full --json
  dzs export "My slides.dzs" talk.html
  dzs export "My slides.dzs" talk.pptx --states final  (experimental, image slides)
  dzs export "My slides.dzs" talk.pdf --pages 1-3 --preflight

MCP (stdio)
  dzs --mcp [FILE] [--package FILE]... [--output-dir DIRECTORY]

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
  Run dzs --skill-path to locate deziro-assembly-animator.
  The first call extracts its files to the user cache. No client is configured.

More commands and examples
  https://github.com/qiyuanhuakai/deziroslides/blob/main/docs/dzs.md
  https://github.com/qiyuanhuakai/deziroslides/blob/main/docs/mcp.md
`, version, quoted, quoted)
}

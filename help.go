package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const layoutUsage = `
  --layout                Render all public presentation stops. Exit nonzero
                          for missing fonts, overflow, overlap or other issues.
  --min-font-size SIZE    Also require a minimum rendered CSS font size.
                          Accepts 18, 18px or 13.5pt. Implies --layout.
  --pages RANGE           Limit checks to pages, e.g. 1,3-6.
  --states LIST           all (default), final, base, step ID or page.step.
  --include-hidden        Include hidden pages in reading order.
  --route ID              Select a named route.
  --supplements           Include public supplementary scenes.
  Layout needs Chromium, Chrome or Edge. Set DZS_BROWSER to the executable
  path to select a browser. No desktop or running editor is needed.`

type commandInfo struct{ name, usage, summary, details string }

var commands = []commandInfo{
	{"inspect", "FILE", "Print a container index as JSON.", ""},
	{"validate", "FILE", "Verify a document and optionally enforce layout.", `  --full                  Full structural, reference and media checks (default).
  Structural checks alone do not measure layout.` + layoutUsage + `
  dzs validate talk.dzs --layout --min-font-size 18px --json`},
	{"apply", "INPUT [OUTPUT] --commands FILE|-", "Apply one atomic command batch.", `  --commands FILE|-       Read a JSON array, {"commands":[...]} or one JSON
                          command per line. Use - for stdin.
  --dry-run               Validate without writing. OUTPUT may be omitted.
  --overwrite             Replace an existing destination, never the source.
  Write a new .dzs or .deziro.json without cached previews. Layout locks
  are respected. A failed command or layout check leaves OUTPUT untouched.` + layoutUsage + `
  dzs apply talk.dzs edited.dzs --commands edits.json --layout --json`},
	{"export", "INPUT OUTPUT", "Export HTML, PDF, PNG or experimental PPTX.", `  --headless              Use a headless browser for PDF, PNG or PPTX.
                          Set DZS_BROWSER to the Chrome, Chromium or Edge path.
  --preflight             Plan output names and dimensions without rendering.
  --overwrite             Replace a single destination.
  --pages RANGE           Page selection, e.g. 1,3-6.
  --states LIST           final (default), base, all, step ID or page.step.
  --route ID              Named route.
  --scene ID              Scene selection.
  --include-hidden        Include hidden pages in reading order.
  --supplements           Append public supplementary scenes.
  --notes                 Include speaker notes in HTML.
  --language en|zh        Playback label language.
  --scale NUMBER          PNG or PPTX pixel scale.
  --width PX --height PX  Output pixel dimensions.
  --position-ms NUMBER    Time within a step.
  --camera JSON           Camera override.
  --named-view ID         Use a saved camera view.
  --stage ID              Comparison stage.
  --mode NAME             single, pair, four, focus, row, summary or overview.
  --views ID,ID           Comparison views.
  --progress NUMBER       Normalized comparison progress.
  --interactions JSON     Ordered playback actions.
  Each PPTX slide is a flattened image. Use --states all to expand steps.
  dzs export talk.dzs talk.pptx --headless --states all`},
	{"convert", "INPUT OUTPUT", "Round-trip .dzs, .dzst or .dzss and editable .deziro.json.", writeFlags + `
  Keep the x-deziro-package field to restore the original container kind,
  identity, entry point and extensions. Use --no-previews for Git to omit
  the preview cache in either direction. Plain JSON produces a .dzs.
  --git  Write a new NAME.deziro.json plus NAME.files/ with external media,
         named scenes, steps and editable rich text. Read it without flags.`},
	{"migrate", "INPUT OUTPUT.deziro.json", "Migrate old JSON to a new project copy.", ""},
	{"locate", "INPUT [--scene ID] (--element ID | --op ID | --asset ID)", "Find scene-scoped IDs and asset references.", `  Prints all matches as JSON. For Git sources, paths are relative to the
  entry file's parent directory. No scene is chosen implicitly.`},
	{"pack", "DIRECTORY OUTPUT", "Build a DZS container from a source tree.", writeFlags},
	{"unpack", "FILE DIRECTORY", "Unpack a container into an empty directory.", "  --git  Create project.deziro.json and project.files/ with ID-based paths."},
	{"new", "OUTPUT.dzs --template FILE.dzst", "Create a presentation from a template.", writeFlags},
	{"template", "INPUT [OUTPUT.dzst]", "Extract a reusable template.", `  --examples              Include example content.
  --language en|zh        Placeholder language.
  --preflight             Review without writing.
` + writeFlags},
	{"extract", "INPUT [OUTPUT.dzss]", "Extract a scene, slide or selected elements.", `  --scene ID | --slide ID Select exactly one source.
  --elements ID,ID        Element IDs.
  --step INDEX            Step for selection.
  --resolve detach|expand Resolve external dependencies.
  --rebind JSON           Map old IDs to new IDs.
  --preflight             Review without writing.
` + writeFlags},
	{"salvage", "INPUT [OUTPUT]", "Recover validated content from a damaged file.", `  --replace JSON          Map asset IDs to replacement paths.
  --preflight             Review without writing.
` + writeFlags},
	{"thumbnail", "FILE OUTPUT|-", "Read a stored thumbnail, optionally to stdout.", "  --size PX               1 to 1280, default 256."},
	{"mcp", "[FILE]", "Start a headless stdio MCP server.", ""},
}

const writeFlags = `  --overwrite             Allow replacement of the destination.
  --no-previews           Omit cover and slide thumbnails. Leave off for delivery.`

func commandHelp() string {
	var b strings.Builder
	fmt.Fprintf(&b, "DeziroSlides v%s\n\nUsage: dzs COMMAND [arguments] [options]\n\nCommands\n", version)
	for _, c := range commands {
		fmt.Fprintf(&b, "  %-12s %s\n", c.name, c.summary)
	}
	b.WriteString(`
Options
  --help, -h     Show help. Run dzs COMMAND --help for all command options.
  --version      Print the version.
  --skill-path   Print the path to the bundled SKILL.md.
  --check-feed   Fetch the update manifest for this platform.

Examples
  dzs validate talk.dzs --layout --min-font-size 18px --json
  dzs apply talk.dzs edited.dzs --commands edits.json
  dzs export talk.dzs talk.pdf --headless
  dzs mcp --help
`)
	return b.String()
}
func showHelp(args []string) bool {
	if len(args) == 0 {
		return false
	}
	isHelp := func(s string) bool { return s == "--help" || s == "-h" || s == "help" }
	if len(args) == 1 && isHelp(args[0]) {
		fmt.Print(commandHelp())
		return true
	}
	if len(args) != 2 {
		return false
	}
	name := args[0]
	if isHelp(name) {
		name = args[1]
	} else if args[1] != "--help" && args[1] != "-h" {
		return false
	}
	if name == "--mcp" {
		name = "mcp"
	}
	for _, c := range commands {
		if c.name != name {
			continue
		}
		if name == "mcp" {
			fmt.Print(mcpHelp())
			return true
		}
		fmt.Printf("Usage: dzs %s %s [options]\n%s\n", name, c.usage, c.summary)
		if c.details != "" {
			fmt.Println(c.details)
		}
		fmt.Println("  --json                  Machine-readable output and error diagnostics.")
		return true
	}
	return false
}
func mcpHelp() string {
	command := "dzs"
	if exe, err := os.Executable(); err == nil {
		if consoleEntry {
			command = exe
		} else if runtime.GOOS == "windows" {
			command = filepath.Join(filepath.Dir(exe), "bin", "dzs.exe")
		}
	}
	quoted, _ := json.Marshal(command)
	return fmt.Sprintf(`Usage: dzs mcp [FILE] [--package FILE]... [--output-dir DIRECTORY] [--gui]

  Start a private in-memory document over stdio. No editor window by default.
  --gui                   Share a visible editor with a human.
  --package FILE          Grant access to a template or scene. Repeatable.
  --output-dir DIRECTORY  Allow writing inside this existing directory.
  Save changes explicitly before disconnecting. Use stdout only for MCP.
  Visual tools need a Chromium browser (DZS_BROWSER can specify its path).

MCP client configuration
  {
    "mcpServers": {
      "deziroslides": {
        "command": %s,
        "args": ["mcp"]
      }
    }
  }

Codex (config.toml)
  [mcp_servers.deziroslides]
  command = %s
  args = ["mcp"]

Use absolute paths for FILE and DIRECTORY in client configurations.
No configuration files are changed automatically.
`, quoted, quoted)
}

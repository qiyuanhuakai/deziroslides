package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const layoutUsage = `
  --progress-json         Emit progress records to stderr. Ctrl+C cancels.
  --layout                Render all public presentation stops. Exit nonzero
                          for missing fonts, overflow, overlap or other issues.
  --visual                Also sample transitions and representative views.
                          Blocks on errors. Reports review and advice separately.
  --width PX --height PX  Actual target viewport for projected-size checks.
  --min-projected-size N  Flag small projected text (default 16px, implies --visual).
  --target NAME           auto, native or html. HTML always requires Chromium.
  --elements ID,ID        Limit findings to these objects. Use --pages to scope IDs.
  --min-font-size SIZE    Also require a minimum rendered CSS font size.
                          Accepts 18, 18px or 13.5pt. Implies --layout.
  --pages RANGE           Limit checks to pages, e.g. 1,3-6.
  --states LIST           all (default), final, base, step ID or page.step.
  --include-hidden        Include hidden pages in reading order.
  --route ID              Select a named route.
  --supplements           Include public supplementary scenes.
  Both auto and native use MyGo offscreen. Set --target html to test the
  browser player with Chromium, Chrome or Edge (path via DZS_BROWSER).
  No desktop or running editor is needed.`

type commandInfo struct{ name, usage, summary, details string }

var commands = []commandInfo{
	{"inspect", "FILE", "Print a container index as JSON.", "  --recordings            List private recording and visit IDs and durations only.\n  --parameters            Resolve component parameters, sources and instance overrides.\n  --algorithms            List stable item IDs, event facts and narrative stops.\n  --events SCENE_ID       Read recorded matrices or a legacy sort as a core event scene.\n  --generators            List rule inputs, overrides and script or package origins."},
	{"generate", "INPUT [CANDIDATE.dzs] --request FILE", "Build ordinary editable objects from a bounded generator rule.", "  --request FILE          JSON with scene_id, generator_id and rule. Set animate to false for a static result.\n                          Use freeze=true instead of rule to release the binding.\n  --dry-run               Check the whole deck and report ports and affected edits without writing.\n  Example: dzs generate original.dzs candidate.dzs --request grid.json"},
	{"algorithm", "INPUT [CANDIDATE.dzs] --request FILE", "Rebuild an algorithm lesson into a new file without modifying INPUT.", `  --request FILE          JSON with scene_id, input, route (full or brief), optional stops.
                          For kind trace supply a complete events array using stable item IDs.
  --dry-run               Report review, event and stop information without writing a file.
  Inspect requires_review before choosing a replacement. Never overwrites files.
  --allow-generator       Recompute changed input using the installed
                          org.deziro.computer-science/trace generator.
                          Changing pace alone reuses the recorded events.
  Example: dzs algorithm original.dzs candidate.dzs --request update.json --allow-generator`},
	{"validate", "FILE", "Verify a document and optionally enforce layout.", `  --full                  Full structural, reference and media checks (default).
  Structural checks alone do not measure layout.` + layoutUsage + `
  dzs validate talk.dzs --layout --min-font-size 18px --json`},
	{"commands", "[TYPE]", "List edits supported by apply and MCP, or inspect a single type.", `  Uses the bundled command schema. No document or display is required.
  dzs commands edit_text_range --json
  dzs commands edit_timeline`},
	{"run", "FILE.lua [--input FILE --scene ID] --dry-run|-o NEW.dzs", "Generate editable slides in a bounded Lua job.", `  -o, --out FILE.dzs      Write a new file only, never replace the input.
  --input FILE --scene ID Edit exactly one existing presentation scene.
  --binding-id ID         Stable source identity, default script.
  --source-digest HASH    Required with --binding-id for an existing binding.
                           Use dzs inspect FILE --generators --json first.
  --params FILE|-         JSON object of rebuild values.
  --seed N                Optional deterministic unsigned 32-bit seed.
  --datasets ID,...       Authorize named tables in the input presentation.
  --data FILE|-           One column table with id, key, types and columns.
  --allow-package REF,... Authorize exact local package/export references.
  --allow-generator       Allow generators in those packages for this job.
  --task FILE             Constrain the change using the apply task contract.
  --dry-run               Check a private candidate and report conflicts only.
  --no-previews           Skip cached preview images.
  --json                  Compact report. No source, dataset rows or path samples.
  --visual                Apply the same visual checks as dzs validate.
  DZS_DISABLE_AUTHORING=1 disables author scripts. DZS_DISABLE_LUA=1 disables all Lua.
  dzs run figure.lua -o talk.dzs
  dzs run figure.lua --input talk.dzs --scene harmonics --binding-id script
    --source-digest HASH --dry-run --json`},
	{"apply", "INPUT [OUTPUT] --commands FILE|-", "Apply one atomic command batch.", `  --commands FILE|-       Read a JSON array, {"commands":[...]} or one JSON
                          command per line. Use - for stdin.
  --mode NAME             direct (write OUTPUT), proposal (local GUI review),
                          or suggest (analysis only). Omit OUTPUT for the latter two.
  --task FILE             JSON object with optional task_id, mode, scope,
                          task_constraints and reason. Broad tasks default to
                          proposal. Without a task the default remains direct.
  --dry-run               Validate without writing. OUTPUT may be omitted.
  --overwrite             Replace an existing destination, never the source.
  Write a new .dzs or .deziro.json without cached previews. Layout locks
  are respected. A failed command or layout check leaves OUTPUT untouched.` + layoutUsage + `
  Run dzs commands for all transaction types and parameters.
  --allow-generator       Allow named insert_package_item and refresh_package_item
                           commands to run their verified generators for this job.
  --allow-playback        Include reviewed public controls with those instances.
  --remove-playback       Remove these controls during a refresh. Mutually exclusive
                           with --allow-playback. Neither flag runs a control.
  dzs apply talk.dzs edited.dzs --commands edits.json --layout --json`},
	{"export", "INPUT OUTPUT", "Export offline HTML, PDF, PNG, PPTX, MP4 or a PNG sequence.", `  --headless              Render without an editor. MyGo is the default.
  --progress-json         Emit progress records to stderr. Ctrl+C cancels.
  --preflight             Plan output, timings and warnings without writing files.
  --overwrite             Replace a single destination.
  --pages RANGE           Page selection, e.g. 1,3-6.
  --states LIST           final (default), base, all, step ID or page.step.
  --route ID              Named route.
  --scene ID              Scene selection.
  --include-hidden        Include hidden pages in reading order.
  --supplements           Append public supplementary scenes.
  --folder                OUTPUT is a new offline directory with index.html.
  --reading               Open in scrollable reading mode. Switch modes anytime.
  --verify                Require an installed browser for the HTML smoke check.
  --standard              Export HTML without live scripts or a worker.
  --notes                 Include speaker notes in HTML or PPTX. Off by default.
                           HTML with notes always uses the Standard profile.
  --language en|zh        Playback label language.
  --player-theme NAME     HTML controls. flat (default), glass, scifi, cove or folio.
  --player-dark           Use the dark variant for HTML controls.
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
  --renderer ENGINE       auto and mygo use MyGo. web uses Chromium, Chrome
                          or Edge. Set DZS_BROWSER to select its executable.
  --pptx-mode MODE        image, editable or motion. Ordinary builds stay on one
                          slide in editable and motion modes. Motion expands
                          scripted steps. The CLI picks editable for ordinary
                          builds and image otherwise. Explicit snapshots stay static.
  --pptx-text MODE        editable paragraphs (default) or layout with measured breaks.
  --pptx-native KINDS     text,shape,connector,table,path,image,group or none.
  --pptx-raster LIST      Keep appearance of scene/id objects or groups as layers.
  --pptx-views MODE       layout (default) keeps each comparison editable.
                          sequential focuses one view at a time in order,
                          including its own steps. Use editable or motion.
  --pptx-morph auto|off   Morph adjacent steps in motion or sequential exports.
  --pptx-video            Embed selected continuous clips in editable mode.
  --pptx-clips PAGE.STEP  Comma-separated selection. Uses selected states if omitted.
  --pptx-play click|auto  Embedded media playback, default click.
  --detailed              Measure editable objects during --preflight. Writes no file.
  MP4 and PNG sequences
  --sequence              Write a new directory of numbered PNGs and manifest.json.
                          Alias --png-sequence. A single .png remains a still.
  --resolution SIZE       720p, 1080p (default) or 4k. Preserve canvas proportions.
  --fps N                 30 (default) or 60.
  --quality MODE          MP4 only, standard (default) or high. Requires FFmpeg.
  --timing MODE           animation (default), fixed, rehearsal or recording.
  --hold-ms N             Hold per stop. Implies fixed timing if unspecified.
                          Rehearsal fallback and fixed default are 2000 ms.
  --from STOP --to STOP   Inclusive step range instead of --states.
  --background COLOR      source (default), #RRGGBB or transparent (PNG only).
  --transparent           PNG sequence without slide backgrounds.
  --recording ID          Replay a saved recording. See dzs inspect --recordings.
  --visits RANGE          One visit ID or a contiguous range such as 2-4.
  --narration             Include recorded voice in MP4. Off by default.
  --laser                 Include recorded laser positions. Off by default.
  --annotations           Include recorded ink. Off by default.
  dzs export talk.dzs talk.mp4 --timing fixed --hold-ms 1500
  dzs export talk.dzs frames --sequence --transparent --fps 60
  dzs export talk.dzs talk.pptx --pptx-mode editable --headless --states all`},
	{"convert", "INPUT OUTPUT", "Round-trip .dzs, .dzst or .dzss and editable .deziro.json.", writeFlags + `
  Keep the x-deziro-package field to restore the original container kind,
  identity, entry point and extensions. Use --no-previews for Git to omit
  the preview cache in either direction. Plain JSON produces a .dzs.
  --storage compact|legacy  Repack a container into another file of its kind.
         Compact stores dense motion losslessly. Legacy uses ordinary DZS
         records for pre-0.5 readers. Content feature requirements still apply.
  --git  Write a new NAME.deziro.json plus NAME.files/ with external media,
         named scenes, steps and editable rich text. Read it without flags.`},
	{"migrate", "INPUT OUTPUT.deziro.json", "Migrate old JSON to a new project copy.", ""},
	{"locate", "INPUT [--scene ID] (--element ID | --op ID | --asset ID)", "Find scene-scoped IDs and asset references.", `  Prints all matches as JSON. For Git sources, paths are relative to the
  entry file's parent directory. No scene is chosen implicitly.
  Other ID selectors (choose one)
  --entity, --component, --instance, --relation, --recording, --visit, --occurrence,
  --control, --route, --beat,
  --dataset, --variable. --asset also finds recorded narration clips.`},
	{"pack", "DIRECTORY OUTPUT", "Build a DZS container from a source tree.", writeFlags + "\n  --storage compact|legacy  Choose compact or ordinary DZS records."},
	{"unpack", "FILE DIRECTORY", "Unpack a container into an empty directory.", "  --git  Create project.deziro.json and project.files/ with ID-based paths."},
	{"new", "OUTPUT.dzs [--template FILE.dzst | --example NAME]", "Create a blank presentation or use a template or installed example.", `  --example NAME          flow, comparison, curve, matrix, camera, summary,
                          sine, waves, sort, sortCompare, linear, tangent,
                          rearrange, contours, gridRule, spring, vortex or layers.
                          Academic also provides traversal, geometry, explore, typst and route.
                          Install the corresponding local .dzsp file first.
                          Use dzs package search --kind example to list examples.
  --language zh|en        Language for example text (default zh).
` + writeFlags},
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
	{"package", "ACTION [ITEM]", "Pack, verify, install or use local component packages.", `  pack DIR --out FILE.dzsp    Build a package using manifest.json and its declared files.
  verify FILE.dzsp             Check archive, schema, declared roles and checksums.
  install FILE.dzsp            Add an exact version. Never runs code or grants access.
                               --catalog FILE requires a signed release index.
  list                         Show all installed versions and their local sources.
  search [TEXT]                Find available exports. Add --kind KIND, --input KEY,
                               --capability NAME, --versions or --limit N.
  inspect ID/EXPORT            Inspect an input schema. --guide adds untrusted text.
  build ID/EXPORT [--input PARAMETERS.json] --out scene.json
  build ID/EXPORT [--input PARAMETERS.json] --out new.dzs [--no-previews]
                               Write a portable scene or an editable presentation.
                               Record generators return data with --out events.json.
  --sample                     Use the packaged example input or schema defaults.
  --table FIELD=FILE           Add a UTF-8 CSV, TSV or JSONL table as one input.
                               Use schema keys as headers. Empty cells are missing.
  --allow-generator            Grant this job, exact source and input only.
  inspect REF --playback       Read public code, input and license for review.
  --allow-playback             Include the reviewed handler in a .dzs build.
                               Readers still opt in at presentation time.
  extract FILE.dzs --component KEY [--scene ID] [--dry-run | --out FILE.dzsp]
                               Reuse the verified export with synthetic inputs.
                               --allow-generator compares local and sample results.
                               --static writes a layout draft with placeholders.
  remove ID[@VERSION]          Remove one version unless another package needs it.
  clean                        Remove orphaned verified install payloads.
  Use ID@VERSION/EXPORT to pin a version. Output files must be new.
  DZS_PACKAGE_DIR selects a separate absolute catalogue directory.
  DZS_DISABLE_GENERATORS=1 disables package Lua. DZS_DISABLE_LUA=1 disables all Lua.
  These commands never search the network. A checksum alone does not establish trust.`},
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
  --check-feed [stable|preview]
                 Print the verified manifest for this platform. Defaults to the
                 configured update channel. An override only affects this check.

Examples
  dzs validate talk.dzs --layout --min-font-size 18px --json
  dzs commands edit_grid --json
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
  --allow-lua             Permit isolated Lua authoring previews in this document.
  --lua-source NAME=FILE  Preload a .lua file under a reference for those previews.
  --read-lua SCENE/ID     Allow reading and patching this binding's Lua source.
  --allow-package REF     Allow inserting this data-only package/export.
  --allow-generator REF   Also allow running this package/export's generator.
  Each reference is an exact grant. Repeat the flags for multiple references.
  Reading source and running generators are independent of --allow-lua.
  Save changes explicitly before disconnecting. Use stdout only for MCP.
  Visual tools use MyGo offscreen by default. Browser checks use Chromium,
  Chrome or Edge (optional path in DZS_BROWSER).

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

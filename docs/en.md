<img align="right" alt="DeziroSlides" src="icon.png" width="80" height="80">

# DeziroSlides

[![CI](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml/badge.svg)](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml) · [Download v0.5.0](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.5.0) · [Release notes](releases/v0.5.0.md) · [中文](../README.md)

**DeziroSlides is an AI-first platform for creating advanced interactive presentations. It uses web rendering technology and gives people full editorial control.**

Ask an agent to break a derivation into steps. Adjust the diagrams, labels and timing in the desktop editor. Share one HTML file that your audience can play and explore offline in a browser.

[Download a five-slide report](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-report.html) · [Download an interactive demo](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-demo.html) · [Browse editable samples](../examples/dzs)

[Download the offline player](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides.html) · [12 editable lessons](interactive.en.md) · [Download the spring demo as HTML](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-spring.html)

**New in v0.5.0** · Use [Lua, the CLI or MCP](lua.md) to build slides in batches. Reuse templates and interactive diagrams from [component packages](packages.md), then edit the results on the canvas. The desktop app and the [offline player](player.md) share a Go playback core.

**Upgrading** · Check for updates in Settings → Software updates. RC.6 and earlier cannot open documents that require compact storage. [Save a compatible copy](dzs.md#密集动画的存储与兼容) for older clients. Export existing HTML presentations again to use the new player.

**Five UI themes** · FlatWhite, Liquid Glass, Sci-Fi, Cove and Folio each offer light and dark modes. HTML exported from the desktop app uses the current palette for the player controls and preserves the original slide design.

![Stable partition in the editor. Objects lists the editable numbers and Animation shows when each move begins and how long it lasts.](authoring-en.png)

**Large presentations** · [Dense animations](memory.md) can share paths and drawing data. The standalone player starts WebAssembly when you choose a file and releases video URLs when you leave a slide.

[Try three examples](../skills/deziro-assembly-animator/references/quickstart.en.md) · [Playback and exports](delivery.md) · [Native desktop and menu checks (Chinese)](native.md)

## Install the stable release

| | x64 | ARM64 |
| --- | --- | --- |
| Windows | [Setup ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-0.5.0-windows-amd64-setup.exe) | [Setup ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-0.5.0-windows-arm64-setup.exe) |
| Ubuntu 24.04 | [.deb ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-0.5.0-linux-amd64.deb) | [.deb ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-0.5.0-linux-arm64.deb) |

On Windows, run Setup and open a new terminal to use `dzs`. On Ubuntu, run `sudo apt install ./DeziroSlides-0.5.0-linux-amd64.deb` in your downloads directory. Replace `amd64` with `arm64` on ARM64 devices.

**Users of v0.3.1 through v0.3.6 should upgrade once with an installer.** In-app updates include the desktop app, CLI, MCP server and skill resources. Restart connected MCP sessions after upgrading. If your Debian package is v0.2.5 or older, install the new package once to switch the system command to the shared launcher.

[SHA256SUMS](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/SHA256SUMS) · [Verify GitHub build provenance](releasing.md#核对构建来源) · Windows installers lack Authenticode signatures.

## Edit in place

Click once to select an object, then click a cell or a series to work inside it. Double-click text to edit it on the slide. Press **Esc** to move up one level, **F8** to restore the floating toolbar and **F1** to search shortcuts. **Ctrl+H** finds and replaces text. **Ctrl+Shift+H** replaces fonts across the deck.

- [Editing workspaces](workspaces.en.md) covers groups, images, charts, numbering and automatic dates.
- [Equations and inline math](formulas.md) covers Typst and LaTeX in the same text box, notation settings and offline playback.
- [Timing and animation](keyframes.md#english) covers paths, keyframes and playback ranges.
- [Memory diagnostics](memory.md#english) explains the measurements and test fixture.

## Create, present and share

1. **Edit.** Start a new deck or open the [sample](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/geometry.dzs). Save text, images, data, animation and speaker notes in a `.dzs` file.
2. **Animate.** Lay out a slide, then add steps to the objects you want to explain. Preview each step to check its start and end states. [Motion guide](motion.md)
3. **Present.** Press F5 to start at the beginning or Shift+F5 to start here. Use the arrow keys to step through the talk. Right-click for the overview, pen and laser pointer. Press S for the presenter window. The floating toolbar hides automatically. Move the pointer to the bottom edge or tap there to reveal it.
4. **Share.** Pick an output below. Check hidden slides, notes and original media before sharing editable files.

| Purpose | Format | What travels with the file |
| --- | --- | --- |
| Further editing | `.dzs` presentation, `.dzst` template, `.dzss` scene | Objects, relationships, animations and assets |
| Browser playback | Single HTML file or folder | Interactive playback, optional scrolling reader and F for fullscreen. Notes stay private by default |
| Handouts and illustrations | PDF, PNG | Static views of pages or steps |
| Office collaboration | Experimental PPTX | Editable objects, on-slide animations, optional speaker notes, step slides, images or embedded clips |
| Recorded presentation | MP4 or PNG sequence | Selected route or recorded timings. Narration is opt-in for MP4 |

Keep the DZS source and include the HTML when sharing a PowerPoint copy. Conversion is one-way. Test complex slides on the target machine. Video encoding requires a compatible local FFmpeg installation.

## Track a presentation in Git

```sh
dzs unpack talk.dzs src --git
dzs validate src/project.deziro.json --full
dzs pack src rebuilt.dzs
```

Open **`src/project.deziro.json`** in the desktop editor. **Ctrl+S** updates only changed files. Each scene and step has its own JSON file. Media is stored separately. Commit the entry and `src/project.files/` together.

The editor checks for external changes before saving. If another window or script edited the source, save a separate copy before reopening and merging. Use `pack` to regenerate the cover and previews.

For a self-contained JSON file, run `dzs convert talk.dzs talk.deziro.json`. Reverse the conversion with `dzs convert talk.deziro.json rebuilt.dzs`. [File formats](dzs.md) · [Migration](migration.md)

## AI and automation

```sh
dzs validate talk.dzs --visual --min-font-size 12pt --json
dzs apply talk.dzs revised.dzs --commands edits.json --layout
dzs export revised.dzs show.html --reading --verify
dzs mcp --help
dzs --skill-path
```

`--full` checks structure, references and media. `--layout` renders stops. `--visual` also samples transitions and checks projected text, connectors and controls. MyGo renders offscreen by default. A failed text drawing check returns `TEXT_RENDERER_UNAVAILABLE`. Check the system fonts and, on Linux, Pango and Cairo. Structural validation with `--full` still works. Use `--target html` to check playback in Chromium, Chrome or Edge. Review critical transitions and interactions separately.

`dzs mcp` runs over standard input and output by default. Use `dzs mcp --gui` to share the editor with a person. Run `dzs --skill-path` to locate the bundled skill.

[Batch editing and headless checks](cli.md) · [MCP setup](mcp.md) · [Authoring skill](../skills/deziro-assembly-animator/SKILL.md)

## Our vision

We want the native app to offer the best experience for creating and presenting. For sharing, a single, self-contained HTML file preserves the visuals, animations and interactions across platforms. Viewers can present and explore it offline in a browser without installing anything. We aim for best-effort compatibility with traditional document formats.

Our goal is to bring four capabilities together in a single `.dzs` presentation.

- **PowerPoint’s freedom to edit by hand.** Editing a `.dzs` file in DeziroSlides should feel as flexible as editing a `.pptx` file in PowerPoint. Even when AI creates an entire slide, you can edit each text box, graphic and animation individually.
- **HTML’s visual and interactive freedom.** A diagram can unfold as you speak, then let viewers explore details, switch perspectives and compare states.
- **Manim’s object relationships and programmatic animation.** Define M as the midpoint of segment AB. Move either endpoint and M stays halfway between them.
- **Structured authoring and refactoring by AI agents.** An agent can read how objects relate to one another and turn a derivation into a three-step animation while preserving the figures and labels you adjusted by hand.


**Our goal is to bring all four together in one document model that people can edit, AI can understand and browsers can play.**

## Development and licensing

Install the Go toolchain specified in [go.mod](../go.mod) and Node.js 22. From the repository root, run the following commands.

```sh
npm ci --prefix frontend
npm run build --prefix frontend
go run -tags mygo_nowebview,mygo_noinspector .
```

[Entry point](../main.go) · [Editor and player](../internal/app) · [UI controls](../internal/ui) · [Renderer](../internal/stage) · [Document store](../internal/store)

[Build and release](releasing.md) · [Document model](../schema/deziro-v2.schema.json) · [Third-party notices](../THIRD_PARTY_NOTICES.txt)

The app and offline player use [MITNC-1.0](../LICENSE) (MIT + NO CLAUDE). DeziroSlides uses deziro-ui under its MITNC-1.0 option. Authors manage rights to their presentations and media.

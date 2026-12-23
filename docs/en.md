# DeziroSlides

[![CI](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml/badge.svg)](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml) · [Download v0.2.8](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.2.8) · [Release notes](releases/v0.2.8.md) · [中文](../README.md)

**DeziroSlides is an AI-first platform for creating advanced interactive presentations. It uses web rendering technology and gives people full editorial control.**

Ask an agent to break a derivation into steps. Adjust the diagrams, labels and timing in the desktop editor. Share one HTML file that your audience can play and explore offline in a browser.

[Download a five-slide report](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.8/DeziroSlides-report.html) · [Download an interactive demo](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.8/DeziroSlides-demo.html) · [Browse editable samples](../examples/dzs)

![The English editor with the first animation step selected. The sample content is in Chinese.](liquid-glass.png)

## Install

| | x64 | ARM64 |
| --- | --- | --- |
| Windows | [Setup ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.8/DeziroSlides-0.2.8-windows-amd64-setup.exe) | [Setup ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.8/DeziroSlides-0.2.8-windows-arm64-setup.exe) |
| Ubuntu 24.04 | [.deb ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.8/DeziroSlides-0.2.8-linux-amd64.deb) | [.deb ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.8/DeziroSlides-0.2.8-linux-arm64.deb) |

On Windows, run Setup and open a new terminal to use `dzs`. On Ubuntu, run `sudo apt install ./DeziroSlides-0.2.8-linux-amd64.deb` in your downloads directory. Replace `amd64` with `arm64` on ARM64 devices.

In-app updates include the desktop app, CLI, MCP server and skill resources. Restart connected MCP sessions after upgrading. If your Debian package is v0.2.5 or older, install the new package once to switch the system command to the shared launcher.

[SHA256SUMS](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.8/SHA256SUMS) · [Verify GitHub build provenance](releasing.md#核对构建来源) · Windows installers lack Authenticode signatures.

## Create, present and share

1. **Edit.** Start a new deck or open the [sample](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.8/geometry.dzs). Save text, images, data, animation and speaker notes in a `.dzs` file.
2. **Animate.** Lay out a slide, then add steps to the objects you want to explain. Preview each step to check its start and end states. [Motion guide](motion.md)
3. **Present.** Press F5 to start at the beginning or Shift+F5 to start here. Use the arrow keys to step through the talk. Right-click for the overview, pen and laser pointer. Press S for the presenter window. The floating toolbar hides automatically. Move the pointer to the bottom edge or tap there to reveal it.
4. **Share.** Pick an output below. Check hidden slides, notes and original media before sharing editable files.

| Purpose | Format | What travels with the file |
| --- | --- | --- |
| Further editing | `.dzs` presentation, `.dzst` template, `.dzss` scene | Objects, relationships, animations and assets |
| Browser playback | Standalone HTML | Animation and interaction. Speaker notes are removed by default. Press F for fullscreen |
| Handouts and illustrations | PDF, PNG | Static views of pages or steps |
| PowerPoint playback | Experimental PPTX | One full-slide image per slide or step. Text and shapes are flattened. Animations, interactions and notes are omitted |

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
dzs validate talk.dzs --layout --min-font-size 12pt --json
dzs apply talk.dzs revised.dzs --commands edits.json --layout
dzs export revised.dzs show.html
dzs mcp --help
dzs --skill-path
```

Use `--full` to check structure, references and media. Use `--layout` to render with Chrome, Chromium or Edge and return a nonzero status on layout problems. Use `dzs locate` for scene-specific IDs and references.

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
go run .
```

[Build and release](releasing.md) · [Document model](../schema/deziro-v2.schema.json) · [Third-party notices](../THIRD_PARTY_NOTICES.txt)

The app and offline player use [MITNC-1.0](../LICENSE) (MIT + NO CLAUDE). DeziroSlides uses deziro-ui under its MITNC-1.0 option. Authors manage rights to their presentations and media.

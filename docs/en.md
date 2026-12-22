# DeziroSlides

[中文](../README.md) · [Download v0.2.5](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.2.5) · [MCP guide](mcp.md) · [Release notes](releases/v0.2.5.md) · [v0.2.0 test report](acceptance-v0.2.0.md) · [DZS 1.0](dzs.md)

## Our vision

**DeziroSlides is an AI-first platform for creating advanced interactive presentations. It uses web rendering technology and gives people full editorial control.**

We want the native app to offer the best experience for creating and presenting. For sharing, a single, self-contained HTML file preserves the visuals, animations and interactions across platforms. Viewers can present and explore it offline in a browser without installing anything. We aim for best-effort compatibility with traditional document formats.

Our goal is to bring four capabilities together in a single `.dzs` presentation.

- **PowerPoint’s freedom to edit by hand.** Editing a `.dzs` file in DeziroSlides should feel as flexible as editing a `.pptx` file in PowerPoint. Even when AI creates an entire slide, you can edit each text box, graphic and animation individually.
- **HTML’s visual and interactive freedom.** A diagram can unfold as you speak, then let viewers explore details, switch perspectives and compare states.
- **Manim’s object relationships and programmatic animation.** Define M as the midpoint of segment AB. Move either endpoint and M stays halfway between them.
- **Structured authoring and refactoring by AI agents.** An agent can read how objects relate to one another and turn a derivation into a three-step animation while preserving the figures and labels you adjusted by hand.

Each of these capabilities already has mature implementations. **The value of DeziroSlides lies in unifying all four in a single document model that people can edit, AI can understand and browsers can play directly.**

## Install or just watch

Start with a blank slide. Add a chart, a figure and an equation. When you need to explain a change, add a step on that slide. During a talk you can open a detail, compare views and return to the frame you left. Your audience can open the exported HTML offline.

![The English editor with the first animation step selected. The sample content is in Chinese.](liquid-glass.png)

**v0.2.5** Switch between Normal, Slide Sorter and Reading views or start a show from the bottom right. Save progress stays above the controls. The CLI adds headless layout checks, batch edits and a windowless `dzs mcp` by default. Run the installer to upgrade `dzs`. In-app updates upgrade the desktop app only.

Use DeziroSlides for the desktop editor and `dzs` for the command line. Run the Windows installer once to add the CLI to your user PATH. Open a new terminal and run `dzs mcp --help` for MCP configuration or `dzs --skill-path` to locate the bundled skill. Toggle px and pt in the editor without changing the document layout.

For [motion and spatial navigation](motion.md#english), use **Animation → Motion library** to try eight offline examples. Use a compatible editor for a project that requires new motion features. Share its offline HTML with viewers.

| Platform | Downloads | Getting started |
| --- | --- | --- |
| Windows | [x64 setup](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-0.2.5-windows-amd64-setup.exe) · [ARM64 setup](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-0.2.5-windows-arm64-setup.exe) | Run the per-user installer and launch from Start. WebView2 Runtime is required. |
| Ubuntu 24.04 | [x64 Debian package](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-0.2.5-linux-amd64.deb) · [ARM64 Debian package](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-0.2.5-linux-arm64.deb) | Open the package in the software installer or run `sudo apt install ./DeziroSlides-0.2.5-linux-amd64.deb` in your download folder. Use `arm64` in the filename for ARM devices. Launch from Applications or run `deziroslides`. |
| Browser | [Five-slide report](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-report.html) · [Interactive comparison](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-demo.html) | Download the HTML and open it in Edge, Chromium or Firefox. |

Verify all four installers using [GitHub build provenance](releasing.md#核对构建来源). The Windows installer has no Authenticode signature. [SHA256SUMS](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/SHA256SUMS) covers the release assets. Uninstall through Windows Settings or your Linux package manager. Your presentations stay in place.

## Format mixed text and save while editing

Select a text box to set its size or color throughout. Double-click and select characters to format just those characters. **Mixed** and the split swatch indicate multiple sizes and colors independently. Changing one keeps the other. Enter accepts fractional sizes.

**Ctrl+S** saves the requested state. Subsequent edits stay unsaved until you save again. The editor still checks for a changed file on disk.

## Resize text boxes and images

Drag a side handle to change one dimension or a corner to change both. Hold Shift to keep the proportions. For exact values, use **Position and size**. Text reflows in its box and keeps its font size. Choose **Edit image → Image fit** to switch from **Contain** to **Cover** or **Stretch**. Undo a whole drag with Ctrl+Z.

## Choose an editable file

| Example | Opening it | Saving it |
| --- | --- | --- |
| [Presentation .dzs](../examples/dzs/minimal.dzs) | Edit the original. | Ctrl+S updates the working file. A copy gets a new identity. |
| [Template .dzst](../examples/dzs/minimal.dzst) | Start an independent presentation. | Ctrl+S prompts for a new .dzs. Use **Edit template source** to update the template itself. |
| [Scene .dzss](../examples/dzs/minimal.dzss) | Review the animation without disturbing the current deck. | Insert an animated scene as a slide or a clickable child. A static component can go directly on the canvas. |

Choose **File → Save a copy & share** to extract a page or selection, save a design with optional public examples, or choose which opening frame to use as the cover. **Cover & previews** can disable embedded images. Save again to remove existing previews. Editable decks retain hidden slides, private content, original media and notes.

Use **File → Recent files & templates** for recently used files. On Windows, DeziroSlides registers all three file types for the current user during installation and on first launch after a binary-only upgrade from an older version. Unassigned types open in DeziroSlides. Existing choices stay in place. To change one, search for the extension under **Settings → Apps → Default apps**. If an older installation lacks the thumbnail provider, run setup to install it.

## Open an older project

Open a single-canvas v1 file or a multi-slide v2 JSON project. **Ctrl+S** suggests `talk.dzs` for `talk.deziro.json`, adding a number when necessary. The original stays intact. To share with someone using v0.1.0, choose **File → Save a copy & share → Editable JSON**. The resulting self-contained v2 presentation omits container-specific metadata and entry behavior. Keep your original template or scene. Earlier builds cannot open DZS files.

```sh
dzs convert talk.deziro.json talk.dzs
dzs inspect talk.dzs --json
dzs export talk.dzs talk.pptx --states all  # Experimental, one full-slide image per step
dzs validate talk.dzs --full
dzs convert talk.dzs collaboration.deziro.json
```

Use a new name when a save reports a conflict. Recovery opens a separate copy. For damaged content, review affected slides and locate missing media before saving the recoverable slides to a new file.

Project version [2.0.0](../schema/deziro-v2.schema.json) supports multiple pages. Each section's `slideIds` list determines reading order. Each slide points to a root scene with a base picture and zero or more steps. Reusable detail scenes have no page number. The [original schema](../schema/deziro.schema.json) remains available.

If a legacy font such as Segoe UI lacks some of the Chinese characters, preflight can report `GLYPH_MISSING` even when your system displays fallback characters. In **Design → Fonts and media**, choose the family, review affected objects and preview a replacement before applying it to the copy.

## Make a presentation

1. Pick **Cover** on the [first screen](welcome.png) and double-click a placeholder. [All layouts](layouts.png) offers 14 layouts plus a blank slide. Choose a language, light or dark mode and material under **Settings**. Flat, Liquid Glass, Mica and Acrylic affect the editor. Document themes control the slides. When transparency is unavailable the editor uses a solid background.
2. Select a thumbnail and press **Ctrl+M** for a new page or **Ctrl+D** to duplicate it. Drag to reorder pages and sections. Collapse or hide a section from its menu. Inside the canvas, copy, cut and delete operate on the selection. Text input keeps its own editing shortcuts.
3. Insert an image, paste spreadsheet cells, or link a chart to a table's dataset. Use Markdown or rich text and edit equations from source. **Ctrl+Enter** commits rich text and **Esc** cancels. Drag a corner or edge handle to resize text boxes and images. Hold Shift to keep the aspect ratio. Hold Space to pan. Scroll vertically to the bottom of a slide, then scroll again to enter the next slide at the top. Scroll up past the top to return. If the slide fits, scrolling turns the page directly. Shift+scroll pans horizontally. Ctrl+scroll zooms at the pointer. Nudge with the arrows or hold Shift for larger movements. **Ctrl+Shift+C / V** copies and applies formatting.
4. Click the background for slide properties. Review unplaced content after a layout change. Preview resizing before applying it to the deck. Type speaker notes at the bottom and save with **Ctrl+S**. If recovery drafts appear after a crash, inspect the preview, recover the draft you need and save it separately.
5. Select text or an image and open **Animate**. Use **Animations** to change timing and order, or select a slide and choose **Transitions**. To build a sequence manually, choose **Add step**. The original picture becomes step 0. **From here** persists into later steps, **This step** changes one stop and **Global** changes the object's original definition. Set the start to `0` for parallel playback, `<<` to match the previous start, `<` to follow its end, or leave it empty to append. Scrub and reverse the preview before applying.

## Try the examples in File

- **Example · Report** uses an [illustrated geometry problem](../examples/geometry.deziro.json). Slide 4 shares data between a chart and a table. The `short` route plays pages 1, 3 and 4.
- **Example · Animation** uses [five graph traversal steps](../examples/traversal.deziro.json). Select node B and inspect its motion in the timeline.
- **Example · Exploration** opens [an interactive track](../examples/explore.deziro.json). Press →, click B and open the next level of detail. Press Esc twice to return and K to resume. On slide 2 scrub the shared stage, select a column header and press Esc to restore the group.
- Open the separate [transition example](../examples/route.deziro.json) to see a shape move between slides. Enter `2.1`, press Enter and step backwards.

## Present and rehearse

| Action | Keys |
| --- | --- |
| Start at the beginning / current position | F5 / Shift+F5 |
| Offline HTML fullscreen | Click **Present fullscreen** or press F. Toggle with F or the lower-left toolbar. Leaving fullscreen preserves the current step. |
| Advance / reverse | →, Space, PageDown / ←, PageUp |
| Scroll down / up | Advance / reverse. Ctrl+scroll zooms the view under the pointer. Alt+scroll adjusts layer spacing. |
| Open the map / go / visit temporarily | M / Enter / Shift+Enter. Press Esc to return from a visit. |
| Focus or compare | Click a pane heading or press Alt+1 through 4. Shift-click two headings or numbered buttons to compare panes. Press Esc to cancel or restore the previous layout. |
| Jump | Type a page or `page.step`, then Enter. Single-slide shows use step numbers with 0 for the initial picture. G opens the overview. |
| Hold or resume / return one level / return to main sequence | K / Esc / Backspace |
| Separate or reassemble layers / orbit / reset view | X / Alt+arrows / R |
| Lock highlights / undo a live change | T / Ctrl+Z |
| Presenter window / floating notes | S / N |
| Laser, pen, highlighter, stroke eraser, clear | L or Ctrl+click, P, H, Shift+E, E |
| Black screen / white screen / exit | B / W / Esc |

The audience window uses the second display when available. The presenter sees a preview, notes and a timer. Each show uses a snapshot. Allow pop-ups for a second window in a browser. Wake lock availability depends on the browser. Run **File → Rehearse**, review timings and choose which stops to advance automatically. Press **A** to toggle timed playback.

## Export and share

Use **File → Export**. HTML keeps interactions in one offline file. Export again to include player fixes in an older HTML file. If the browser blocks fullscreen, use its fullscreen menu or choose **Present in window**. **Speaker notes are removed by default.** Anyone receiving a file exported with notes can read them. Project copies retain editable data and notes. Review fonts and missing resources before sharing and only embed assets you can redistribute.

Experimental PPTX export uses one full-slide image per page or step. Choose all steps to advance through them in PowerPoint. Text and shapes are flattened, and animations, interactions and notes are omitted. PDF defaults to each page's final picture. PNG can capture a specific stop or comparison stage. Use `--preflight` to check output names, warnings and size without writing files. Use `--headless` with Chrome, Chromium or Edge for PDF, PNG and PPTX export without a desktop. Set `DZS_BROWSER` to select an executable. Use fresh names, or explicitly pass `--overwrite` for a single output.

```sh
dzs validate geometry.dzs --full
dzs export geometry.dzs short.html --route short
dzs export geometry.dzs handout.pdf --preflight
dzs export geometry.dzs handout.pdf
dzs export explore.dzs comparison.png --pages 2 --stage motion --mode four --scale 2
```

Use `dzs --help` for the command list and `dzs COMMAND --help` for options. Run `dzs mcp` for a private stdio session or `dzs mcp --gui` to share an editor. Save changes before disconnecting. Use `dzs apply` with a file or stdin for atomic batch edits. The [batch guide](cli.md) includes a Python loop.

`dzs validate --full` checks structure, references and assets. Run `dzs validate talk.dzs --layout --min-font-size 12pt --json` to check the rendered stops. Layout failures return a nonzero exit status. Pin the browser and installed fonts for reproducible results.

On Windows and Linux use `dzs`. A trusted local [MCP client](mcp.md) can also edit, preview, undo and export projects.

## Updates and licensing

Installed builds can check for signed updates at startup. Install immediately after saving or let a background installation take effect at the next launch. The app reads signed manifests from a fixed GitHub Releases download URL, the separate `updates` branch or jsDelivr. You may set `DEZIROSLIDES_UPDATE_BASE` to a private HTTPS mirror holding the original manifest and matching `.update` file. No GitHub API token is needed. The Linux launcher maintains a per-user runtime.

The app and offline player use [MITNC-1.0](../LICENSE) (MIT + NO CLAUDE). DeziroSlides uses the MITNC-1.0 option for deziro-ui v0.8.1. [Third-party notices](../THIRD_PARTY_NOTICES.txt) ship with the application and the exported HTML player. Check redistribution rights for the content you include.

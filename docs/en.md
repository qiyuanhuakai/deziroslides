# DeziroSlides

[Download v0.0.1](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.0.1) · [Try the offline presentation](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.1/DeziroSlides-demo.html) · [简体中文](../README.md)

Build a presentation as a sequence of changes on one canvas. Windows and Linux editions share a MyGo editor, deziro-ui native controls and a web renderer. Install the ZIP on Windows or extract the Linux tarball into a writable directory. Keep the original executable name. Windows requires WebView2. Linux requires GTK 4 and WebKitGTK 6.0. The ARM64 builds have been cross-compiled but have not been tested on ARM hardware.

## First presentation

Use the settings icon at the top right, then choose **English** under **语言**. The default [FlatWhite](editor.png) and optional [Liquid Glass](liquid-glass.png) appearances use the MIT themes bundled with [deziro-ui v0.8.0](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.8.0/packages/ui-native). Mica and Acrylic use application colors with system backdrops. All four support dark mode. Window effects depend on the operating system. Changing language or appearance leaves existing slides intact.

- Open the example and select a step on the bottom strip. The right panel shows properties, effects and layers.
- Add a shape or double-click a label to edit it. Shift-click a second shape and use the edge tool to connect them. Pan by holding Space while dragging. Use the wheel to zoom.
- Add a step. Choose **From here** for persistent edits or **This step** for a temporary change. **Global** edits the object's original definition. Moving a node locks its automatic layout until you unlock it.
- Save the editable `.deziro.json` source with Ctrl+S. The HTML export includes the player and assets. It removes Markdown notes by default. A recipient can read any notes you choose to include.

## Presenting

Start with F5 or Shift+F5 for the current step. Use the right and left arrows to advance or reverse. Enter a number followed by Enter to jump, or press G for an overview. Open the speaker monitor with S. Use N for floating notes on a single screen. A local HTML file may require pop-up permission for a second window.

L activates the laser pointer, P the pen and H the highlighter. Press E to erase annotations. B and W blank the audience screen. Use R to reset the camera and Esc to leave the show. The active show uses a snapshot, so editing the project during a talk leaves that snapshot intact.

## Updates and integration

Release builds check for signed updates at launch. Background installation is opt-in and takes effect at the next start. Manifests can be served by GitHub Releases, the updates branch, jsDelivr or a custom HTTPS mirror set via `DEZIROSLIDES_UPDATE_BASE`. The client uses the embedded public key and requires no GitHub API credentials. Windows executables do not have an Authenticode signature.

Use `DeziroSlides --mcp project.deziro.json` to start the editor with a local stdio MCP server. Agent edits share the document, layout locks and undo history. The [agent guide](../skills/deziro-assembly-animator/SKILL.md) covers controlled edits and isolated captures.

## License

The application and offline player use [MITNC-1.0](../LICENSE) (MIT + NO CLAUDE). Section 2 excludes Anthropic and related parties. The deziro-ui native controls and the FlatWhite and Liquid Glass themes retain their MIT license. See [third-party notices](../THIRD_PARTY_NOTICES.txt) for dependency terms. Exported HTML contains the player license and notices in the `deziroslides-player-licenses` template, separate from the presentation content you create.

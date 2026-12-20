# DeziroSlides

[Download v0.0.2](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.0.2) · [Try the offline presentation](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-demo.html) · [简体中文](../README.md)

Build a presentation as a sequence of changes on one canvas. Windows and Linux editions share a MyGo editor, deziro-ui native controls and a web renderer.

| System | x64 | ARM64 |
| --- | --- | --- |
| Windows | [Setup](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-0.0.2-windows-amd64-setup.exe) | [Setup](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-0.0.2-windows-arm64-setup.exe) |
| Ubuntu 24.04 | [Debian package](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-0.0.2-linux-amd64.deb) | [Debian package](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-0.0.2-linux-arm64.deb) |

On Windows, run setup and open DeziroSlides from Start. WebView2 Runtime is required. Use Settings → Apps to uninstall. On Ubuntu, run `sudo apt install ./DeziroSlides-0.0.2-linux-amd64.deb` in your download folder, substituting `arm64` on ARM. Launch with `deziroslides`. Remove the package with `sudo apt remove deziroslides`.

If you have v0.0.1, save your work, close the old copy and run the installer once to register the desktop app. In-app updates to the old copy only replace files in its existing folder.

## First presentation

Use the settings icon at the top right, then choose **English** under **语言**. The default [FlatWhite](editor.png) and optional [Liquid Glass](liquid-glass.png) appearances apply the desktop controls, window tint and blur bundled with [deziro-ui v0.8.1](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.8.1/packages/ui-native). Mica and Acrylic use application colors with system backdrops. All four support dark mode. Window effects depend on the operating system. Changing language or appearance leaves existing slides intact.

- Open the example and select a step on the bottom strip. The right panel shows properties, effects and layers.
- Add a shape or double-click a label to edit it. Shift-click a second shape and use the edge tool to connect them. Pan by holding Space while dragging. Use the wheel to zoom.
- Add a step. Choose **From here** for persistent edits or **This step** for a temporary change. **Global** edits the object's original definition. Moving a node locks its automatic layout until you unlock it.
- Save the editable `.deziro.json` source with Ctrl+S. The HTML export includes the player and assets. It removes Markdown notes by default. A recipient can read any notes you choose to include.

## Presenting

Start with F5 or Shift+F5 for the current step. Use the right and left arrows to advance or reverse. Enter a number followed by Enter to jump, or press G for an overview. Open the speaker monitor with S. Use N for floating notes on a single screen. A local HTML file may require pop-up permission for a second window.

L activates the laser pointer, P the pen and H the highlighter. Press E to erase annotations. B and W blank the audience screen. Use R to reset the camera and Esc to leave the show. The active show uses a snapshot, so editing the project during a talk leaves that snapshot intact.

## Updates and integration

Release builds check for signed updates at launch. Background installation is opt-in and takes effect at the next start. Manifests can be served by GitHub Releases, the updates branch, jsDelivr or a custom HTTPS mirror set via `DEZIROSLIDES_UPDATE_BASE`. The client uses the embedded public key and requires no GitHub API credentials. Windows executables do not have an Authenticode signature. Check the files against `SHA256SUMS` on the release page. The `.update` files serve the in-app updater. On Linux the system launcher seeds a user-writable runtime in `${XDG_DATA_HOME:-$HOME/.local/share}/deziroslides/runtime`. Removing the package preserves per-user data.

Use `DeziroSlides --mcp project.deziro.json` to start the editor with a local stdio MCP server. Agent edits share the document, layout locks and undo history. The [agent guide](../skills/deziro-assembly-animator/SKILL.md) covers controlled edits and isolated captures.

## License

The application and offline player use [MITNC-1.0](../LICENSE) (MIT + NO CLAUDE). Section 2 excludes Anthropic and related parties. DeziroSlides uses the MITNC-1.0 option of the dual license (MITNC-1.0 or GPL-3.0-only) offered for the deziro-ui v0.8.1 native controls and original themes. See [third-party notices](../THIRD_PARTY_NOTICES.txt) for dependency terms. Exported HTML contains the player license and notices in the `deziroslides-player-licenses` template, separate from the presentation content you create.

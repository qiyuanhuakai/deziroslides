# Editing workspaces

[简体中文](workspaces.md) · [Back to the overview](en.md)

Click the workspace name near the right end of the second toolbar. The initial layout is **Slide editing**. In a narrow window the button reads **Workspace**.

| Workspace | What to do |
| --- | --- |
| Slide editing | Move between thumbnails, drag objects or enter dimensions in the inspector. Click the single line of notes on an ordinary slide to open it. |
| Animation editing | Find an object at the current step in Tree. Open Tracks or Keyframes and easing under Motion, then preview the result. |
| AI review | Select a pending change group in the AI tab. Compare the current and candidate versions, then accept or reject your selection. |

## Save a layout

1. Choose a workspace. Drag a divider to adjust a pane and double-click it to reset the width. A collapsed navigator still shows thumbnails.
2. In the workspace menu, choose **Dock navigator on right** to move the inspector to the left. The timeline and notes can sit together above or below the canvas.
3. Choose **Save workspace as…** and give the layout a name. The copy starts with the current tools and arrangement and tracks its own changes. Switching back restores dock positions, widths, active tabs and collapsed panes.
4. **Reset this workspace** restores the original preset for just the active workspace. You can rename or delete a custom workspace. Deleting it returns you to its source preset.

Press **F6** to temporarily hide the second toolbar, side panes and timeline. Press **F6** again or click **Exit focus** to restore them. With the canvas focused, Esc also backs out one level at a time.

## Select and inspect objects

- **Tree** shows the objects and groups at the current step. Search by name, object ID or role. Hold Shift or Ctrl to select several objects. The inspector shows shared fields and marks differing numbers as **Mixed**. Enter a value to change the selection together and undo in one step.
- **Refs** lists inputs and affected items. Select a linked object to locate its scene and step. Objects that share an ID on different slides are resolved within their own scenes.
- **AI** lists local proposals for the open document. Selecting a group previews its effects while leaving the original untouched. Check required groups before accepting. Refresh and select again if a proposal changes during review.

## Local preferences

Switch between Compact, Standard and Touch in **Settings → UI density**. Density and canvas zoom are independent. Page dimensions stay the same in exports.

Layouts are saved in `DeziroSlides/workspaces.json` under the user configuration directory, normally `%APPDATA%` on Windows and `$XDG_CONFIG_HOME` or `~/.config` on Linux. Workspace names and preferences stay on this computer and are excluded from the document, Git source tree and audience distribution. Closing the app clears focus mode and search text.

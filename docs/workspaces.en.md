# Editing workspaces

[简体中文](workspaces.md) · [Back to the overview](en.md) · [Animations and interactive lessons](interactive.en.md)

Click the workspace name near the right end of the second toolbar. The initial layout is **Slide editing**. In a narrow window the button reads **Workspace**.

| Workspace | What to do |
| --- | --- |
| Slide editing | Move between thumbnails, drag objects or enter dimensions in the inspector. Click the single line of notes on an ordinary slide to open it. |
| Animation editing | Select an object to find its tracks. Drag a bar to retime an action, or click a track and enter precise values in the inspector. |
| AI review | Select a pending change group in the AI tab. Compare the current and candidate versions, then accept or reject your selection. |

## Save a layout

1. Choose a workspace. Drag a divider to adjust a pane and double-click it to reset the width. A collapsed navigator still shows thumbnails.
2. In the workspace menu, choose **Dock navigator on right** to move the inspector to the left. The timeline and notes can sit together above or below the canvas.
3. Choose **Save workspace as…** and give the layout a name. The copy starts with the current tools and arrangement and tracks its own changes. Switching back restores dock positions, widths, active tabs and collapsed panes.
4. **Reset this workspace** restores the original preset for just the active workspace. You can rename or delete a custom workspace. Deleting it returns you to its source preset.

Press **F6** to temporarily hide the second toolbar, side panes and timeline. Press **F6** again or click **Exit focus** to restore them. With the canvas focused, Esc also backs out one level at a time.

## Select and inspect objects

- **Objects** shows objects, groups and components in stacking order. Browse this step or the entire page. Search by name, ID or role. Hold Shift or Ctrl to select several objects. For objects outside their visible interval, choose **Find visible time**. You can edit shared properties with a single undo.
- **Animation** groups actions by step. Select an object to filter the list, or choose **All on page** to follow multiple targets. Changing stacking order leaves playback order intact. Open Animation in Slide editing or use the Animation editing workspace for a full timeline.
- Right-click an object and choose **Connections** to inspect its inputs and affected objects. IDs are local to a scene. Return to your earlier step and time when done.
- Saved layouts keep widths and docking positions. **Objects** takes over from Tree and Layers. The new layout affects only your local preferences.
- **AI** lists local proposals for the open document. Selecting a group previews its effects while leaving the original untouched. Check required groups before accepting. Refresh and select again if a proposal changes during review.

## Edit on the canvas

Press **F1** to search by key or command. Pin the floating toolbar at the top of the canvas or hide it from its overflow menu. Press **F8** to bring it back. In a stepped scene check **Global**, **From here** or **This step** before you edit.

On both ordinary slides and stepped scenes, the buttons after **Shape** in the second row insert images, tables, charts and equations. In a narrow window, hover over an icon to see its name. Choose **Global** to show a new object from the initial view or **From here** to introduce it at the current step. **This step** lets you edit existing objects but disables insertion.

- **Selection and groups.** Hover to see an outline. Click to select. Each selected object has its own border. Tab and Shift+Tab cycle through objects. Use the context menu to reach an object underneath another. Ctrl+G groups objects. Press Enter or F2 to edit inside the group, Esc to leave it and Ctrl+Shift+G to ungroup.
- **Position and size.** Hold Ctrl to drag a copy, Shift to constrain movement and Alt to suspend snapping. The arrow keys move the selection by one pixel, or ten with Shift. Shift toggles the aspect constraint while resizing. Groups scale uniformly.
- **Text.** Double-click to place the caret. Select a range to change its size or color. Click the unit next to the size field to switch between px and pt. Ctrl+Enter applies the edit and Esc discards it. Ctrl+F finds text, Ctrl+H replaces it. Ctrl+Shift+H opens font replacement across the deck.
- **Page numbers and clocks.** Under **Insert → Masters and numbering**, look for an existing field such as `{page:02}` before adding a number. Insert **Date and time** for one slide. Clear **Update automatically** for a fixed value. On several slides put `{date}`, `{time}`, `{time:seconds}` or `{datetime}` in the master footer.
- **Pictures.** Double-click to crop. Ordinary cropping keeps the original image. Flipping the picture preserves the orientation of its caption. **Discard cropped pixels** makes a separate asset. Check other uses of the original before sharing the file.
- **Tables.** Select the table and drag across cells. Double-click a cell or press F2 to edit. Tab moves right and Enter moves down. Hold Shift to reverse or press Alt+Enter to start a new line. Double-click a divider to fit the contents. Review the destination before pasting a block.
- **Charts.** Click a bar to select its series and click again for one point. The inspector shows the source cell and value. Editing a display label leaves the source intact. **Use source label** clears the override. Before editing data, check whether other charts share the source.
- **Equations and code.** Edit the source beside the preview. A formula error leaves the last valid preview in place. Code supports language, theme, line numbers, highlights and wrapping. Apply with Ctrl+Enter or cancel with Esc.

[Keyframes and timing](keyframes.md#english) · [Performance](memory.md#english)

## Local preferences

Switch between Compact, Standard and Touch in **Settings → UI density**. Density and canvas zoom are independent. Page dimensions stay the same in exports.

Layouts are saved in `DeziroSlides/workspaces.json` under the user configuration directory, normally `%APPDATA%` on Windows and `$XDG_CONFIG_HOME` or `~/.config` on Linux. Workspace names and preferences stay on this computer and are excluded from the document, Git source tree and audience distribution. Closing the app clears focus mode and search text.

# From a slide to an interactive lesson

For offline examples, install the [local packages](library.md) first. Use `dzs new blank.dzs` for a fresh document without packages.

[中文](interactive.md) · [CLI](cli.md) · [MCP](mcp.md)

In **v0.5.0**, choose **Insert → Interactive lessons** to add an editable slide to your deck. To try the editor in a separate document, run this command in an empty directory and open the result.

```sh
dzs new sine.dzs --example sine --language en
```

## Rehearse the sine wave

1. Press Shift+F5 to present from this slide. Press → to move point P. Near the first peak, press K to pause.
2. Adjust **Amplitude A**. Time stays put while the peak, point and value change together. Change angular frequency ω from 1 to 2. The period drops from about 6.28 seconds to 3.14.
3. Press K to resume at that instant. Choose **Reset scene** to repeat the demonstration. Live changes last for the session. To keep a preset, exit the presentation, select the component in the editor, change its parameters under **Edit** and save.
4. Click the slide background and open **Functions and readouts**. The curve uses `amplitude * sinRad(omega * x)`. Here `x` is time in seconds. Use `sinRad` for radians and `sinDeg` for degrees.

## Animate your own objects

- **Find an object.** Search for text or a name under **Objects**. For an object that has yet to appear, choose **Find visible time**. Use the floating toolbar or context menu to open **Add animation**. Hover to preview, then move away to restore the canvas. Use the preview button with reduced motion. To replace an effect, first select the old action in **Animation**.
- **Arrange the actions.** Switch between **All on page** and **Selected only**. Expand a step, adjust the trigger, duration and easing, and use Alt+↑ or Alt+↓ to reorder actions. Play the selection, step or page. Open the timeline for precise edits.
- **Make the next step.** Choose **＋ Next step → Inherit frame and transition**. If you are partway through an action, choose **Split here** or **From step end**. Move objects, edit text, add a shape or remove one. Set entrances, exits and the instant when text changes. Preview and apply the draft, or cancel it. One undo restores the previous state.
- **Record a change within a step.** Enable **Record changes** at 0 seconds, seek to 3 seconds and drag an object. Its first movement starts when you enabled recording. For a color change between 3 and 5 seconds, first key the existing color at 3, then change it at 5. Turn off recording when done.
- **Attach a label.** Select the label, choose **Link → Follow object** and click a circle. Drag the label to adjust its offset. Drag the circle to move both objects. Right-click and choose **Connections** to inspect the source. Detaching preserves the current appearance.

## Twelve editable lessons

Replace `sine` in the command above with a name in the table. Use `--language zh` for Chinese.

| Name | Try this |
| --- | --- |
| `sine` | Pause and change A and ω. Compare the readings at the same instant. |
| `waves` | Change the particle count, local flow and trail length during motion. Local flow affects particle speed and keeps the step duration intact. |
| `sort` | Label the second 3, prepend a value and compare the detailed and brief narratives. |
| `sortCompare` | Align insertion and bubble sort by inversions removed or comparisons completed. Equal step counts can represent different progress. |
| `linear` | Edit the first column of the matrix. Watch the first basis vector, grid and determinant. |
| `tangent` | Adjust the contact point and initial gap. Compare the two slopes as the points approach. |
| `rearrange` | Use **Animate → Match equation terms** to follow each occurrence of x and see where they combine. |
| `contours` | Open **Path morph and trim** on a morph action. Adjust contours, subpath pairing and the visible length at a key. |
| `gridRule` | Follow 14 and 10 to the second row. The partition keeps 14 first. Search for “Move” in **Animation**. |
| `spring` | Pause, raise the damping ratio and continue. Seek back to the earlier peaks to compare amplitudes. |
| `vortex` | Change the spin and compare the two radii. Select individual arrows to adjust them. |
| `layers` | Select the curve and disable its mask in **Layer effects**. Compare the extent of the glow with the line itself. |

## Turn a rule into motion

1. Open **Insert → Object generator** on `gridRule`. Choose `samples` and **Inspect a member** to see its input, computed value and center. Change a value and keep the record ID. It connects a record to its color, manual offset and labels.
2. Preview the result and review any edits that cannot carry over before adopting the candidate. If the rule exceeds a count or time limit, reduce the input range. The last valid result stays in place.
3. Choose **Detach as independent shapes** to finish by hand. Review the bindings to release. The shapes and actions remain editable and future rule changes leave them alone.

## Explore a simulation and keep a trial

Use **Insert → Motion simulation** to link a spring, particle or vector field to an object. The solver steps through simulation time independently of the display refresh rate. Seeking back uses the initial state or the latest valid checkpoint and runs forward.

On `spring`, open **Interact → Try interactions**. Seek, change a parameter and scrub forward. To write that trial to the slide, choose the branch and click **Keep inputs**. Use **Reset branch** to return to the preset. Changes made during a presentation last for that session only.

## Apply effects to several objects

In **Insert → Layer effects**, choose the members. Effects run from top to bottom. Add a glow, then a mask set to **Only the preceding glow** to crop the light while keeping the original line intact. Leave labels outside the layer to keep them sharp. An intervening object splits a layer into separate runs to preserve stacking order.

Offline HTML approximates some masks and omits procedural textures and directional motion blur. Editable PPTX turns each consecutive run of filtered objects into a local picture. Use native playback or video for the full effects.

## Refine an existing lesson

**Components.** Click to select a whole instance. Double-click or press Enter to edit members. Press Esc to return. Ordinary changes affect the current instance. Review affected instances before editing a component definition. Only explicitly shared parameters appear as live controls. You can expose parameters on existing objects.

**Diagrams.** Select text or an equation, add `{{value}}` to its numeric template, then supply an expression and precision. The equation source stays editable. The expression language supports named inputs and bounded math operations. For `1 / x`, specify a break at `0`. Undefined and unresolved intervals are left blank. Mark known discontinuities explicitly. A point drag writes back only when the input can be recovered unambiguously. Otherwise edit the parameter directly.

**Sorting.** In **Sorting data and steps**, change `A=3, B=1, C=3, D=2` to `E=0, A=3, B=1, C=3, D=2`. Keep the letter when changing a record's value. Use 1 to 16 integers between −999 and 999. Refresh an imported trace when changing the input. If the editor cannot preserve a manual edit, preview the candidate. Choose **Keep original** or close the window to discard it. **Use new version** can be undone in one step.

**Equations.** Assign identities to terms and pair sources with destinations. Check copies, merges, splits and fades for repeated symbols. The author supplies and verifies the derivation.

## Share with an audience

```sh
dzs export sine.dzs sine.html --preflight --json
dzs export sine.dzs sine.html --verify --json
```

Use DZS for live teaching or share a self-contained HTML file for offline viewing. Check `scope` and `warnings` for notes, hidden slides, linked scenes, data and affected pages. PDF captures static states. Editable PPTX may separate stops onto individual slides and preserve only a static view of live controls or particles. Check fonts and slide breaks in the target application.

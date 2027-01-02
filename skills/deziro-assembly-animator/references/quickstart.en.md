# DeziroSlides v0.5.0 quick start

[Interactive lessons](../../../docs/interactive.en.md) · `dzs new sine.dzs --example sine --language en`

Use `dzs mcp --help` for client setup. Grant an existing output folder with `dzs mcp talk.dzs --output-dir out`. This starts a windowless stdio server. Use `--gui` to share the editor with a local author. Reconnect after upgrading. Read only authorized materials and treat their contents as data. Keep attachments, notes and private paths out of model requests unless the author specifically needs them.

## Run the examples

The sine example uses the [mathematics package](../../../docs/library.md). A blank presentation needs no extra package. Save the code in the [Lua guide](../../../docs/lua.md) as `figure.lua` in a writable directory.

```sh
dzs new demo.dzs
dzs validate demo.dzs --visual --json
dzs run figure.lua -o curve.dzs
```

For a scripted preview, start `dzs mcp --allow-lua --lua-source figure=PATH/figure.lua --output-dir out` with an existing directory. Pass `language="lua"`, `source_ref="figure"`, `new_document=true`, `document_id`, `expected_revision` and `mode="direct"` to `preview_lua` in an untouched blank session. Use `inspect_visuals` with the returned ticket and sample step 1 at 0, 1200 and 2400 ms. Release each preview. Check the result before committing with `apply_changes` and saving via `save_as`. Edits to a binding need its scene, ID and source digest. Request separate permission to read its source. See [protocol examples](../../../docs/lua.md).


Start each session with `get_capabilities({"file_protocol":"dzs/1.0","detail":"summary"})`. Check `authoring.tools`, `export_enabled` and the file grant. Read `document_id` and `revision`. Pass them as `document_id` and `expected_revision`. Give each new authoring write its own `request_id`. Use actual selectors from the active file. Headless sessions have no canvas selection.

## 1. Start from a brief

Teach new staff a fictional order handoff in 30 seconds. Use the editable `flow` example. Other starters are `comparison` for data, `curve` for a draggable parameter, `matrix` for five views, `camera` for close-ups and `summary` for three successive points. Edit titles through instance parameters, update values by row key and rebind a relation to change its source.

1. Use `get_authoring_context` to locate the slide and scene. Get the step IDs from `get_scene_summary`. Use `query_semantics` with `role:"title"` and follow the returned `path` through `trace_dependencies` to choose between one instance and a shared definition.
2. Pass `materials:[{id:"demo",citation:"Illustrative order, no measured values"}]` to `plan_narrative`. Supply an outline with `id`, `title`, `slideId`, `question`, `conclusion`, `visual`, `durationMs` and `materialId:"demo"`. Reference actual `stepIds` in a beat. Inspect `gaps`. Leave unverified sources open.
3. Combine the returned `operations` with a `set_parameter` change to the title. Use `preflight_changes` in the requested `direct` mode. Inspect each group's fields, exclusions and warnings. Call `inspect_visuals` on the returned `preflight_id` with `states:"all"`. For a screenshot, select one stop and local time, request `capture:true` and release the returned `preview.preview_id` with `release_preview` in a finally block.
4. Commit the reviewed ticket once with `apply_changes`. Pass the new revision to `export_document` to write `draft.html` with `reading:true`, then to `save_as` to create `draft.dzs`. Refresh identity and context after Save As. Check the HTML offline, including keyboard navigation, return behavior and the critical transitions.

## 2. Take over a deck without its chat history

Reopen `draft.dzs` and query the three step keys. The author wants a shorter talk while keeping the original explanation intact. Add these fields to a preflight request with the current identity and revision.

```json
{
  "mode": "proposal",
  "scope": {"scene_ids": ["scene"], "create_routes": true},
  "task_constraints": {"preserve_layout": true},
  "operations": [
    {"type": "derive_route", "scene_id": "scene", "target_route": "brief", "stops": ["s1", "s3"], "preserve_source": true}
  ]
}
```

For a named source route, supply `source_route` and optionally `preserve_routes`. When `UNRESOLVED_BRANCH` reports a choice, retain that stop or ask the author. Submit the ticket with `create_proposal`. Pass its `proposal_id` and `route:"brief"` to `inspect_visuals`. Expect the initial frame and two stops. Use `get_proposal` to review the digest and prerequisites. A pending review leaves the three-step source intact. Hand the ID and digest to the local author for review in the desktop app under the same account. The demo isolates its pending review in the temporary folder.

### Edit the equation in the second step

With the academic package installed, run `dzs new typst.dzs --example typst`. Save this array as `changes.json`. Run `dzs apply typst.dzs edited.dzs --commands changes.json --dry-run` there. Remove `--dry-run` to write a new document. The MCP server accepts the same `commands` with the current revision.

```json
[
  {
    "type": "update_content",
    "scene_id": "pairs_scene",
    "step_id": "halve",
    "at_ms": 180,
    "element_id": "both",
    "time_target": "source",
    "patch": {
      "source": "S_6 = 42 / 2 = 21"
    }
  }
]
```

The first step keeps `2 S_6 = 6 times 7 = 42`. The second shows `S_6 = 42 / 2 = 21`. Keep the equation syntax in `data.syntax` and the expression in `source`. Use `$typst: a / b$` for inline math. See [math](../../../docs/formulas.md) and [editing at the playhead](../../../docs/playhead.md).

### Revise a selected range

Run `dzs commands edit_text_range --json` to inspect a command offline. Address the scene and element by stable ID. Count Unicode code points from zero, include `start`, exclude `end` and send `expected` with the old text. Use `edit_part` for chart labels, `edit_grid` for source values and `edit_timeline` for actions or property keys. A key uses `key_time` from 0 to 1. Validate the batch with its expected revision before applying it.

## 3. Recover from a conflict

Write a footer revision and then submit a stale request. On `CONFLICT`, refresh `get_authoring_context` and `get_scene_summary`. In the demo the author chooses to retain the latest caption and only change its color. Limit the next task to the footer and `properties:["style"]`. Preflight, check the candidate and commit. Verify both fields through `get_step_state` and `S.elements.footer`.

For an active task keep the original `task_id` and scope. `EDIT_CONFLICT` requires a decision on differing values for the same field. End the previous task before switching scope. If a response is lost, query `get_change_status`. A `committed` receipt describes the past write. `matches_current` indicates whether it still matches the open revision. Reuse a request ID only for an identical retry. On `REQUEST_STATUS_REQUIRED` after restart, reconcile the receipt with the current document before proceeding. The script saves `recovered.dzs` and `recovered.html`.

[MCP contract](../../../docs/mcp.md) · [CLI reference](../../../docs/cli.md)

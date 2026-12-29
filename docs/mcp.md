# 用本地 MCP 编辑与预览 · MCP guide

[初稿、审阅与冲突处理 · Workflows](../scripts/mcp-workflows.mjs) · [运动编排与精确取帧 · Motion API](https://github.com/qiyuanhuakai/deziroslides/blob/main/docs/motion.md#motion-api) · [可执行示例](https://github.com/qiyuanhuakai/deziroslides/blob/main/scripts/mcp-motion.mjs)

`dzs mcp` 通过标准输入输出通信，默认使用独立的内存文稿，不打开编辑器。需要共享窗口时加 `--gui`。启动、批量修改、默认版式检查和预览均无需浏览器。MyGo 在后台绘制画面。若预览返回 `TEXT_RENDERER_UNAVAILABLE`，请检查运行服务器的系统字体和文字库，Linux 需要 Pango 和 Cairo。显式选择网页渲染或试播导出的 HTML 时，才会调用独立的 Chromium、Chrome 或 Edge，可用 `DZS_BROWSER` 指定路径。只连接可信客户端。让客户端启动独立的 `dzs` 程序。用 `dzs mcp --help` 查看包含绝对路径的配置示例。先创建空的输出目录，输入项目可省略。

```sh
mkdir output
dzs mcp geometry.deziro.json --output-dir output
```

`--output-dir` 授权当前会话在指定目录内创建文件。省略时仍可编辑和预览，导出请求会返回 `OUTPUT_NOT_GRANTED`。项目副本包含原始备注。发送给观众的页面请单独导出 HTML、PDF、PNG、PPTX 或 MP4。请先核对音轨、阅读版与可编辑内容的交付范围。

By default the server owns an in-memory document and exits on stdin EOF. Pass `--gui` to share the editor. MyGo handles layout checks and previews offscreen by default. For `TEXT_RENDERER_UNAVAILABLE`, check the host fonts and the Pango and Cairo libraries on Linux. Web rendering and exported HTML smoke tests use an external browser. Use `save_as` in an authorized output directory before disconnecting. Use a trusted client, an existing output directory and a copy of the [report example](../examples/geometry.deziro.json). Start the client with the command above. Without the output grant, the client can edit and preview but cannot export. [A runnable Node client](../scripts/mcp-guide.mjs) exercises the examples below on a temporary copy.

## 交互式讲解 · Interactive lessons

用 `get_document` 读取 `components`、`algorithms` 和 `revision`。调整参数时按 `scene_id`、`instance_id` 和 `parameter_id` 调用 `set_parameter` 命令。用 `preview_algorithm` 和参数 `{"request":{"scene_id":"scene","route":"brief"}}` 检查排序示例的候选停顿。这个工具不会改稿。检查 `candidate.requires_review`，需要作者确认时保留原稿。否则在最新修订上预检 `rebuild_algorithm` 命令后再提交。完整示例见 [CLI](cli.md) 和[交互式讲解](interactive.md)。

Read `components` and `algorithms` with `get_document`. Use `set_parameter` for scoped changes. Call `preview_algorithm` with the proposed `request` before sending a `rebuild_algorithm` command. Keep the original and ask the author to review a candidate marked `requires_review`. Recheck the revision before applying changes. See [Interactive lessons](interactive.en.md).

在 `gridRule` 示例中，读 `get_document.generators`，再用 `preview_generator` 预览 `{"request":{"generator_id":"samples","freeze":true}}`。核对 `candidate.releases`、`ports` 和 `events`。要更改规则，提供完整的 `rule` 和原标识。需要作者审阅时保留原稿。确认版本后用 `rebuild_generator` 提交已预检的修改。

On `gridRule`, read `generators` with `get_document` and call `preview_generator` with `{"request":{"generator_id":"samples","freeze":true}}`. Check the release count, ports and events in `candidate`. To change the rule, supply the full `rule` with the same ID. Leave candidates requiring review to the author. Recheck the revision and preflight `rebuild_generator` before committing.

## 1. 确认目标和版本 · Read before editing

完成 `initialize`、`notifications/initialized` 后调用 `tools/list`。通过 `tools/call` 传入工具名和 `arguments`。下面的 JSON 给出各次调用的参数。工具结果由 `content[0].text` 中的 JSON 返回。先判断 `isError`。

| 工具 | 读取内容 |
| --- | --- |
| `get_capabilities` | `revision`、命令参数 `command_schema`、两版文稿 Schema、内容类型、版式、选择器和 `export_enabled` |
| `get_authoring_context` | 读取文稿身份、修订号、当前范围、任务、保护和风格。省略备注和附件内容。 |
| `query_semantics`、`trace_dependencies` | 按场景和稳定 ID 定位呈现，检查绑定、数据来源和受影响对象。默认 50 项，用 `offset` 与 `limit` 翻页，单页最多 200 项。 |
| `get_document` | 仅在确需全稿且获得授权时使用。原始可编辑文稿含作者备注。 |
| `get_scene_summary` | 场景概览。多页请给出 `slide_id` 或 `scene_id`，比较页可指定 `view_id`。 |
| `get_step_state` | 给出 `step_index` 或 `step_id`，读取保留状态 P 与画面状态 S。第 0 步是初始画面。 |
| `get_step_definition` | 指定非零步骤，读取动作的原始定义。 |
| `auto_layout_graph` | 提供 `node_ids`、`edge_ids`、步骤和 `algo`（`dagre` 或 `force`），只生成布局建议。 |

Call `get_capabilities` and `get_authoring_context` with `{}`. Prefer scoped queries over whole-document reads. Read the current revision and use stable IDs in the returned document. Pick one of `step_index` and `step_id`. Index 0 selects the initial picture. Capture tool errors before parsing the JSON in `content[0].text`.

独立会话在标准输入关闭时退出。调用 `save_as` 保存到授权目录内的新文件。仅在本会话用 `save_as` 创建的文件可以用 `save_document` 更新。纯结构性保存可指定 `no_previews: true`。多页文稿应显式传入 `slide_id` 或 `scene_id`。

### v0.3 创作与审阅 · Authoring contract

能力与参数以本机 `get_capabilities.authoring` 和 `tools/list` 为准。确认 `version`、`modes`、`schemas`、`selection`、`layout` 与 `isolated_capture`。版本或能力对不上时先核对 `dzs --version`，升级后重连 MCP，重新读取当前修订和未决提案。

1. `plan_narrative` 接受 `outline`、`beats`、`routes` 与 `materials`。用 `materialId` 关联显式来源 `citation`，缺口留待作者补充。调用只返回候选操作。
2. 向 `preflight_changes` 传 `document_id`、`expected_revision`、`mode` 和 `operations`，或用 `groups` 代替 `operations`。每组含 `id` 和 `operations`，可用 `requires` 声明前置组，最多 512 组。`scope` 限定对象和属性，`task_constraints` 记录本次保留要求。检查跳过项、共享影响和前置条件。当前预检在 30 分钟后失效。
3. `inspect_visuals` 接受当前文稿、`preflight_id` 或 `proposal_id`。可指定 `route`、`pages`、`states`、后端和视口。复核 `layout.issues`、未覆盖范围与回退情况。`capture` 生成的预览用完调用 `release_preview`。
4. `suggest` 只建议。`direct` 用 `apply_changes` 提交预检。`proposal` 用 `create_proposal` 保存候选，`get_proposal` 查看各组及冲突。两种提交都携带 `preflight_id`、文稿身份、预期修订号和本次写入独有的 `request_id`。`pending_review` 表示正文保持原样。修订提案要带已有 `proposal_id` 与 `digest`。
5. `resolve_proposal` 的 `recheck`、`accept` 和 `reject` 都保留本地作者的决定权。`discard` 只能撤回本会话创建的提案。作者在编辑器按组接受或拒绝。`end_task` 结束临时任务，保留待审提案。
6. 写入超时先用 `get_change_status` 查询相同 `document_id` 与 `request_id`。核对当前内容和回执。遇到 `CONFLICT` 或 `EDIT_CONFLICT` 对照基线、现稿和提案，移除有争议的改动，重新预检。锁定只能由本地作者管理。

Read a bounded context first. Review the affected fields before direct writes. Suggestions stay read-only. Proposals stay pending until a local author decides. Recheck receipts before retrying a request. The [three runnable workflows](../scripts/mcp-workflows.mjs) show a first draft, a shorter route for review and a concurrent edit. Run the script with Node and pass the absolute path to `dzs`.

### 按范围修改 · Edit a specific part

在本机执行 `dzs commands --json` 或 `dzs commands edit_part --json` 读取命令定义。对照当前连接的 `get_capabilities`，以服务器实际提供的命令为准。使用 `validate_commands` 预检，保留原 `expected_revision` 提交同一份更改。发生冲突时重读对应范围。

| 命令 | 适用范围与保护 |
| --- | --- |
| `update_content` | 只传 `scene_id`、`element_id` 和 `patch` 可改对象定义。要编辑动画中的对象，另传 `step_id` 和从这一步起点算起的整数 `at_ms`。此时默认逐字段修改生效的来源。详见[定时修改](playhead.md#timed-content)。 |
| `edit_text_range` | 以 `scene_id`、`element_id`、`field` 定位。`start` 到 `end` 是可见文字的 Unicode 码点半开区间。提交 `expected` 和 `replacement` 或 `format`。保留范围以外的格式。 |
| `replace_text`、`replace_font` | 批量替换。确认是否纳入备注、页面标题和共享定义。字体替换使用 `family` 和 `replacement`。 |
| `edit_part` | 用 `part` 加稳定的 `row_id` 和 `column_id` 定位。例如 `point` 改数据点外观，`value` 改值标签。用 `patch`、`unset` 逐项改样式，`label: null` 恢复自动标签。 |
| `edit_grid` | 数据源使用 `dataset_id`，编辑项放在 `edits`。同一对象在不同时间可多次引用同一数据源。要指定某次赋值，同时传 `step_id` 和 `op_id`。有多处引用时选择 `mode: "shared"` 更新共享值，或 `mode: "local"` 仅为当前引用创建副本。 |
| `edit_timeline` | 先定位 `step_id`，再用 `action_id` 或 `op_id` 定位动作。`patch_values` 按 `op_id` 修改已有字段，例如 `{"patch":{"content":"标题","style":{"fontSize":40}}}`，保留时间、作用范围和其余字段。`insert_key`、`patch_key` 和 `remove_key` 用 `key_time` 定位。删除停顿和合并须明确确认，并处理已有引用。 |

Read `dzs commands TYPE --json` offline and check the connected server's capabilities. Address elements by scene and ID. To change the value in effect within a step, add both `step_id` and `at_ms` to `update_content`. See [timed content edits](playhead.md#timed-content). Supply the exact previous text for a Unicode code point range. Change a chart label with `edit_part` and use `edit_grid` for source values. To edit a dataset assigned by a creation or update, include both `step_id` and `op_id`. Without this pair the target is the object definition. Choose local or shared scope explicitly for reused data, including repeated assignments to one object. A local copy changes only the addressed assignment. Timeline key times are normalized from 0 to 1. Preflight the same batch and revision you intend to apply. See the [working example](../scripts/mcp-motion.mjs) for rollback and undo.

## 2. 兼容旧客户端的批量提交 · Legacy transactions

用同一份参数依次调用 `validate_commands` 和 `mutate_scene`。示例中的 0 替换为当前修订号。这次变更把第 4 页的导航标题和画布标题一起改掉。先检查预检结果中的 `affected`、`warnings` 和 `skipped`，保留作者锁定的位置。遇到 `CONFLICT` 重新读取最新文稿并核对差异。

```json
{
  "expected_revision": 0,
  "commands": [
    {"type": "update_slide", "slide_id": "threshold", "patch": {"title": "误差低于 1 px"}},
    {"type": "update_base_element", "slide_id": "threshold", "element_id": "title", "patch": {"content": "16 段开始满足精度要求"}}
  ]
}
```

Replace 0 with the revision you read. Dry-run this batch with `validate_commands`. Review skipped edits, affected IDs and warnings. Send the same arguments to `mutate_scene`. A failed batch writes nothing. If another edit intervenes, reread and reconcile the document before submitting. Keep the new revision for subsequent calls.

## 3. 独立预览 · Isolated preview

把 1 替换为上一次提交返回的 `revision`，调用 `wait_for_render_settle`。

```json
{"expected_revision": 1, "slide_id": "threshold", "step_index": 0, "timeout_ms": 20000}
```

核对 `ready`、`revision`、图元边界 `bounds`、字体与布局诊断。只读取返回的 `capture_target`，在 `finally` 中把 `preview_id` 原样传给 `release_preview`。释放后临时截图会清理。预览独立于人员正在操作的画布。

Use the revision just returned. Check the selected step and the returned PNG, then call `release_preview` with its `preview_id` in a `finally` block, even when inspection fails. Avoid reading or moving the active editor window.

批量检查可以调用 `validate_layout`，例如 `{"expected_revision":1,"pages":"1-4","states":"all","min_font_px":16}`。使用实际修订号。返回 `revision`、`ok` 和 `layout.issues`。版式告警会使 `ok` 为 false，调用者应阻止交付。该工具不产生新修订。需要在写入文件前拦截问题时可用 [dzs apply](cli.md)。

## 4. 导出与撤销 · Export and undo

`export_document` 只接收文件名。参数中的 `route` 选择三页短讲，`filename` 的扩展名选择输出类型。路径越界、重名和未授权目录会产生错误。核对返回的 `files` 和 `pages`。

```json
{"expected_revision": 1, "filename": "summary.html", "route": "short"}
```

`history` 可撤销一整批修改。已导出的独立文件不会随之删除。撤销后读取新的修订号，重做时将 `direction` 改为 `redo`。

```json
{"expected_revision": 1, "direction": "undo"}
```

Use a new basename inside the granted directory for `export_document`. The extension selects the format. `history` with `undo` or `redo` moves one transaction and returns a new revision. Exported files remain independent.

## 5. 对比与回溯 · Comparing views

另开 [互动示例](../examples/explore.deziro.json)。在 `wait_for_render_settle` 中把 `scene_id` 设为 `matrix`，`step_index` 设为 0，`stage` 设为 `motion`，`progress` 设为 0.58。`interactions` 可重放一组按顺序发生的现场动作。需要导出同一画面时把同一组选项传给 `export_document` 并提供新的 PNG 文件名。

For an executable example with nested returns, locked highlights, a missing stage and a matching PNG, see [mcp-explore.mjs](../scripts/mcp-explore.mjs). [mcp-book.mjs](https://github.com/qiyuanhuakai/deziroslides/blob/main/scripts/mcp-book.mjs) covers layout changes, data and page order. The [stdio helper](../scripts/mcp-client.mjs) copies each fixture to a fresh directory.

## 6. DZS 1.0 文件工具 · Package tools

从仓库根目录启动。使用上方已创建的 `output` 目录。`--package` 可重复指定，每个授权文件应使用不同的基本文件名。启动后以 `{"file_protocol":"dzs/1.0"}` 调用 `get_capabilities`，核对 `files.protocol`、`files.tools`、`files.write_enabled` 和 `files.package_grants`。已有 JSON 调用仍可使用。

```sh
dzs mcp examples/dzs/geometry.dzs --package examples/dzs/minimal.dzss --package examples/dzs/minimal.dzst --output-dir output
```

| 目标 | 调用方式 |
| --- | --- |
| 选择性读取 | `get_document_index` 给出修订号、类型、入口和页面顺序。用 `get_slide` 和 `get_scene` 分别传入 `slide_id` 与 `scene_id`。授权包可另传 `package_id`。 |
| 读取媒体 | `list_assets` 只含元数据。`read_asset_chunk` 接收 `expected_revision`、`asset_id`、从零开始的 `offset` 和 1 到 262144 之间的 `length`。解码 Base64 后按实际字节数移动偏移，直至 `eof`。 |
| 创建独立文件 | `create_template` 和 `extract_scene` 支持 `preflight: true`。检查 `review` 后提供 `filename` 并关闭预检。`instantiate_template` 需要模板的 `package_id` 和新的 `.dzs` 文件名。 |
| 插入场景 | 对 `preflight_insert_scene` 和 `insert_scene` 使用同一份参数。`mode` 可为 `page`、`child`，无独立时间轴的普通组件还可用 `component`。一次 `history` 即可撤销整个插入。 |
| 保存与检查 | `save_as` 在授权目录创建新文件并切换编辑路径。此后可用 `save_document` 更新该文件。`validate_package` 全量检查当前文稿或指定的授权包。 |

下例把刻度动画插为新页。将 0 替换为刚读取的修订号。如有冲突或依赖缺失，先处理提示并重新预检。插入成功后，使用返回的新修订号执行 `wait_for_render_settle`、`save_as` 及后续编辑。

```json
{"expected_revision":0,"package_id":"minimal.dzss","mode":"page"}
```

```json
{"expected_revision":1,"filename":"working.dzs"}
```

The server speaks JSON over stdio. Discover `dzs/1.0` through `get_capabilities`. Use an ID from `files.package_grants` or a newly created output. A path embedded in a slide cannot grant access. Use `save_as` first to create a working copy in the granted directory. `save_document` can only replace that session’s own active working file. A stale revision returns `CONFLICT`. The [DZS example client](https://github.com/qiyuanhuakai/deziroslides/blob/main/scripts/mcp-dzs.mjs) exercises these operations and validates the saved document after reopening it. See the [file reference](https://github.com/qiyuanhuakai/deziroslides/blob/main/docs/dzs.md) for the container and Git workflow.

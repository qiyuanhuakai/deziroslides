# 用本地 MCP 编辑与预览 · MCP guide

DeziroSlides 通过标准输入输出与本地客户端通信，打开一个与操作者共享的编辑器窗口。只连接可信客户端。让客户端启动安装目录中的程序，参数如下。Linux 使用 `deziroslides`。先创建空的输出目录，输入项目可省略。

```sh
mkdir output
DeziroSlides --mcp geometry.deziro.json --output-dir output
```

`--output-dir` 授权当前会话在指定目录内创建文件。省略时仍可编辑和预览，导出请求会返回 `OUTPUT_NOT_GRANTED`。项目副本包含原始备注。发送给观众的页面请单独导出 HTML、PDF 或 PNG。

The editor and stdio client share one document. Use a trusted client, an existing output directory and a copy of the [report example](../examples/geometry.deziro.json). Start the client with the command above. Without the output grant, the client can edit and preview but cannot export. [A runnable Node client](../scripts/mcp-guide.mjs) exercises the examples below on a temporary copy.

## 1. 确认目标和版本 · Read before editing

完成 `initialize`、`notifications/initialized` 后调用 `tools/list`。通过 `tools/call` 传入工具名和 `arguments`。下面的 JSON 给出各次调用的参数。工具结果由 `content[0].text` 中的 JSON 返回。先判断 `isError`。

| 工具 | 读取内容 |
| --- | --- |
| `get_capabilities` | `revision`、命令参数 `command_schema`、两版文稿 Schema、内容类型、版式、选择器和 `export_enabled` |
| `get_document` | 原始可编辑文稿、停驻点和告警。注意保护作者备注。 |
| `get_scene_summary` | 场景概览。多页请给出 `slide_id` 或 `scene_id`，比较页可指定 `view_id`。 |
| `get_step_state` | 给出 `step_index` 或 `step_id`，读取保留状态 P 与画面状态 S。第 0 步是初始画面。 |
| `get_step_definition` | 指定非零步骤，读取动作的原始定义。 |
| `auto_layout_graph` | 提供 `node_ids`、`edge_ids`、步骤和 `algo`（`dagre` 或 `force`），只生成布局建议。 |

Call `get_capabilities` and `get_document` with `{}`. Read the current revision and use stable IDs in the returned document. Pick one of `step_index` and `step_id`. Index 0 selects the initial picture. Capture tool errors before parsing the JSON in `content[0].text`.

## 2. 一次提交 · One transaction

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

For an executable example with nested returns, locked highlights, a missing stage and a matching PNG, see [mcp-explore.mjs](../scripts/mcp-explore.mjs). [mcp-book.mjs](../scripts/mcp-book.mjs) covers layout changes, data and page order. The [stdio helper](../scripts/mcp-client.mjs) copies each fixture to a fresh directory.

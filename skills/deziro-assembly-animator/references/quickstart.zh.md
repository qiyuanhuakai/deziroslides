# DeziroSlides v0.5.0-rc.2 快速上手

[交互式讲解](../../../docs/interactive.md) · `dzs new sine.dzs --example sine --language zh`

`dzs mcp --help` 给出客户端配置。用 `dzs mcp talk.dzs --output-dir out` 启动独立会话，`out` 需要预先存在。与作者同屏工作时加 `--gui`。在无窗口模式下，以文稿、场景和对象 ID 定位。升级后重新连接，重新查询能力。示例只在临时目录生成练习文件，不读取个人文稿。

## 直接试跑

下面的 PowerShell 命令适用于已安装的 Windows 版本。在可写目录运行。前两条使用应用本身，最后两条用 Node.js 22 或更新版本执行 [三个示例的完整请求](../../../scripts/mcp-workflows.mjs)。

```powershell
dzs new demo.dzs --example flow --language zh
dzs validate demo.dzs --visual --json
$root = Split-Path (Split-Path (Split-Path (dzs --skill-path)))
node (Join-Path $root "scripts/mcp-workflows.mjs") (Get-Command dzs -CommandType Application | Select-Object -First 1 -ExpandProperty Source)
```

每个会话先请求 `get_capabilities({"file_protocol":"dzs/1.0"})`。确认 `authoring.tools`、`export_enabled`、`files` 和输出权限。把结果中的 `document_id` 与 `revision` 分别作为 `document_id` 与 `expected_revision`。所有新增的会话写请求另带唯一的 `request_id`。下文的 ID 来自这套示例，处理其他文稿以实际查询为准。

## 1. 首次创建

材料是一份虚构的订单交接流程，听众是新员工，讲解用时 30 秒。先创建 `flow` 样例。也可选择 `comparison`、`curve`、`matrix`、`camera`、`summary`。它们分别展示数据对比、可拖动参数、五视图、镜头特写和分步摘要。可通过参数面板改标题，通过数据表换数据，通过关系面板改绑定。

1. `get_authoring_context` 给出页与场景，`get_scene_summary` 返回停驻键。`query_semantics` 按 `role:"title"` 查标题实例。跟随 `path` 调用 `trace_dependencies`，判断应修改本次呈现还是共享定义。
2. `plan_narrative` 中提供 `materials:[{id:"demo",citation:"虚构流程，无实测数据"}]`。大纲项包含 `id`、`title`、`slideId`、`question`、`conclusion`、`visual`、`durationMs` 和 `materialId:"demo"`。讲解单元的 `stepIds` 引用本场景的真实步骤。检查 `gaps`，材料标题不能补成出处。
3. 把返回的 `operations` 和标题实例的 `set_parameter` 合并为一组。这个样例明确授权 `direct`。`preflight_changes` 通过后，用 `preflight_id` 在候选稿上调用 `inspect_visuals`，检查 `states:"all"`。需要截图时一次指定一个停驻与局部毫秒，使用完释放 `preview.preview_id`。
4. 核对生效字段、跳过项和阻断项。`apply_changes` 只提交一次。用新的修订调用 `export_document` 输出 `draft.html`，`reading:true` 增加滚动阅读。再调用 `save_as` 输出 `draft.dzs`。另存文件有独立身份，此后重读上下文。

## 2. 接手旧稿，仅缩短主讲

重新打开 `draft.dzs`。用 `get_scene_summary` 取得三个步骤键。作者要求第二步不停顿，完整讲解仍可用。预检参数在文稿身份与修订之外可写为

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

有具名原路线时填 `source_route`，可用 `preserve_routes` 保护本次任务中的原路线。遇到 `UNRESOLVED_BRANCH`，检查手动选择，不能随意跳过。用票据创建提案，`inspect_visuals` 同时传 `proposal_id` 与 `route:"brief"`。预期是初始画面加两次停驻。`get_proposal` 核对摘要、冲突与关联组，正式稿仍为三步。实际使用时，作者在同一用户环境的桌面审阅并保存。示例把回执和待审稿隔离在临时目录中。

### 修改第二步正在显示的公式

把[阶梯求和](../../../examples/typst.deziro.json)复制到可写目录。将下列数组保存为 `changes.json`。在同一目录运行 `dzs apply typst.deziro.json edited.dzs --commands changes.json --dry-run` 预检，去掉 `--dry-run` 后写入新文稿。MCP 使用相同的 `commands` 数组和当前修订。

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

第一步仍显示 `2 S_6 = 6 times 7 = 42`，第二步显示 `S_6 = 42 / 2 = 21`。行内公式可以写成 `$typst: a / b$`，独立公式保留 `data.syntax` 与 `source`。参见[步内编辑](../../../docs/playhead.md)与[公式](../../../docs/formulas.md)。

### 调整选中的内容

运行 `dzs commands edit_text_range --json` 查看范围编辑定义。用 `scene_id` 和 `element_id` 定位，`start` 包含起始码点，`end` 不含结束码点。传入 `expected` 校验原文。图表显示值用 `edit_part`，共享数据用 `edit_grid`。动画用 `edit_timeline`，属性键使用 `key_time`（0 到 1）。先预检再提交，冲突后只重新读取相关对象。

## 3. 并发冲突与恢复

先写入新的页脚文字，再模拟一个仍持有旧修订的请求。后者返回 `CONFLICT`。用 `get_authoring_context` 和 `get_scene_summary` 重读页脚。示例给定的决定是保留最新文字，只改颜色。用独立任务将目标缩到这一对象、`properties:["style"]`，重新预检和检查预览，提交后确认 `get_step_state` 的 `S.elements.footer` 保留新文字。

同一任务已经开始时沿用原来的 `task_id` 和范围重新预检。如果同一字段出现不同值，`EDIT_CONFLICT` 需要作者裁决。切换任务前结束旧任务。响应丢失先用 `get_change_status` 核对回执。`committed` 表示曾完成，`matches_current` 另行表示当前稿是否仍相符。重发原请求只适用于同一内容。重启后遇到 `REQUEST_STATUS_REQUIRED`，先查状态与现稿。`recovered.dzs` 和 `recovered.html` 保存恢复结果。

[接口说明](../../../docs/mcp.md) · [批量编辑](../../../docs/cli.md)

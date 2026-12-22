---
name: deziro-assembly-animator
description: 使用本地 DeziroSlides MCP 将用户给定的教学图、标签和讲稿编排为可逆分步演示，支持多页、空间层、互动说明、并排比较与离线交付。
---

# 用 DeziroSlides 编排教学演示

`dzs mcp` 默认无窗口运行。用 `dzs mcp --help` 查看配置。多页文稿显式指定页面或场景，断开前将结果另存到授权目录。只有需要与操作者共享编辑器时才用 `--gui`。

脚本可用 `dzs apply input.dzs out.dzs --commands - --layout --json` 一次提交 JSON 数组或逐行命令。用 `dzs validate out.dzs --layout --json` 校验实际排版，有明确字号要求时加 `--min-font-size`。结构校验和缓存缩略图不能替代版式检查。

先厘清讲者要回答的问题、已有图稿、听众和交付方式。保留原件。把普通页面、需要停下讲解的变化和临时打开的说明分别组织成页面、步骤和子场景。只在需要强调变化时增加动画，让只用翻页器的讲者也能沿主线讲完整场。

## 建立编辑计划

1. 用 `get_capabilities` 读取当前命令、Schema、版式与 `export_enabled`。用 `get_document` 读取 `revision`、页序、场景、路线、资源和锁定对象。不要把个人讲稿或本地路径写入公共示例和日志。
2. 通过 `get_scene_summary` 和 `get_step_state` 核对目标。使用实际的 `slide_id` 或 `scene_id`，对比页面按需提供 `view_id`。使用 `step_index: 0` 读取初始画面，非零步骤可用 `get_step_definition` 阅读原始动作。两种步骤选择器只传一个。
3. 先确定主题与版式，再放置可编辑对象。页面使用稳定 ID。标题和图注尽量保留为文字，表格和图表共用数据。对齐与重排尊重锁定对象，换版式后处理未安置内容。仅在需要跨页连续运动的对应物上设置相同的 `continuityId`。
4. 每次提交围绕一个编辑意图。用 `validate_commands` 预检 `commands`，检查 `affected`、`warnings` 和 `skipped`，然后用相同的 `expected_revision` 调用 `mutate_scene`。遇到 `CONFLICT` 重新读取并核对差异。一次 `history` 撤销整次提交，后续使用新的修订号。

## 保持讲解可逆

- 编排示意图时先放置形状和文字，再添加连线。用 `auto_layout_graph` 取得布局建议。环绕时让标签保持可读，特写结束后回到原视角。
- 需要同时出现的动作以 `<<` 对齐起点。临时强调用「仅本步」。检查当前画面 S 与持久态 P，确认下一步能按预期恢复。
- 现场解释使用带返回点的子场景。先在正常播放时打开，再在动画中途打开，检查分层返回、暂停、继续与反向播放。识别没有对应阶段的列，避免用其他列的结果补空。
- 讲稿写在演讲备注中。默认导出移除备注。仅当用户明确需要带备注的交付物时才包含它们。项目副本仍含作者信息和可编辑数据。

## 检查和交付

1. 每个关键画面调用 `wait_for_render_settle`，显式传入最新修订号与选择器。需要中间画面时指定 `position_ms`。检查共用阶段时指定 `stage`、`progress` 和可重放的 `interactions`。
2. 核对 `ready`、`revision`、目标、`bounds`、字体及排版告警。只检查 `capture_target` 的独立预览。查看边缘裁切、箭头端点、图注、缺字和遮挡。使用共享窗口模式时，保持操作者的焦点、输入和选区。可调用 `validate_layout` 检查当前修订的全部公开步骤，检查 `ok` 和 `layout.issues`。
3. 在 `finally` 中调用 `release_preview` 并传回 `preview_id`。捕获或读取失败也要释放。无法核实时如实记录缺口。
4. 使用授权的输出目录和未占用的文件名调用 `export_document`。对照页数、顺序和尺寸，检查最终 PNG 或 PDF，断网打开 HTML 并复演关键路径。交付时说明可编辑项目、演示文件、操作方法和已知限制。

参阅 [MCP 请求示例](../../docs/mcp.md)、[普通汇报回归](../../scripts/mcp-guide.mjs)和[探索与对比回归](../../scripts/mcp-explore.mjs)。

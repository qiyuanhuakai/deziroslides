---
name: deziro-assembly-animator
description: 在 DeziroSlides 中把给定的教学图、短字符串和讲稿编排成可逆分步演示，适用于字符滑窗、De Bruijn 图示意、路径遍历和分层卡片。仅用于演示编排和视觉检查。
---

# 在单画布上讲解图与字符串

先调用 `get_document` 和 `get_scene_summary`，记下 revision、已用 ID 和锁定对象。从用户给出的图和标签出发，每次翻页只引入一个视觉变化。在演讲备注写下一句本步要讲的话，使用 Markdown，避免把讲稿放到观众画面上。

- 字符滑窗可用短示意串 `<span>AB</span><b>CAD</b>`。让一张卡片通过 `create` 与 `spawnFrom` 从 `source: {elementId: "label", range: [0,3]}` 出发。范围按净化后纯文本的 UTF-16 半开区间计算，跨标签仍应得到 ABC。
- 展示用户提供的 De Bruijn 图时，先放置普通 shape 节点，再创建 edge。先调用 `auto_layout_graph` 获取 dagre 建议，只写回未锁定的几何字段。用 draw 描边，临时高亮一条边，下一步停驻检查颜色恢复。不要让删除中的对象仍被引用。
- 需要空间层次时，用 group 聚合同一平面上的图元，再用 elevate 与 camera3d 并行动画，第二条操作的 at 设为 `<<`。展示卡片背面时为 backContent 填充简短说明，使用 step-only 的 flip3d，目标轴相对起始状态变化 180 度。空步可承担恢复。
- 对一次用户意图组织一批 commands。使用 `validate_commands` 预检，再用相同的 expected_revision 调用 `mutate_scene`。检查 skipped。遇到 CONFLICT 重新读取状态、比对改动并重新规划。保留用户已锁定的布局。

## 检查关键画面

每个关键步骤及每次修正后都要执行以下流程。

1. 用 `wait_for_render_settle` 指定 step_id 或 step_index。核对 ready、revision 和步骤。记录 preview_id。
2. 只检查返回的 capture_target。若 capture_source 是 mygo.CapturePage，直接读取这张临时 PNG。带 automation 的调试构建也可用 `mygo-automation screenshot preview.png --window <automation_window>` 获取同一独立窗口。不要使用默认窗口。检查字符裁切、箭头端点、标签重叠、翻转方向和备注是否泄漏。
3. 在 finally 中调用 `release_preview`，包括截图或读取失败的情况。超时或无法捕获时说明缺失的检查，不截取活动编辑窗口。

完成后说明提交的版本、关键步骤及未能验证的项目。

# 从普通页到分步演示

[用户指南](../README.md) · [English](#english) · [Motion API](#motion-api) · [放映和导出](delivery.md)

## 先做一页

1. 选一个正文框，打开「动画」，选「逐段出现」。点按即应用会创建动作和停驻点。保留一个文本框即可。放映时每次前进一步显示一段。
2. 再次打开「动画」。想先试速度和方向就关闭「点按即应用」。在动画列表里选择一项，点击「预览此项」，或用键盘聚焦预览按钮后按空格。系统偏好减少动态时，用显式预览查看效果。
3. 选择「添加动画」叠加效果，或用「替换所选」换掉当前效果。将同一句的强调设为与上一项同时，把第二段设为点击触发。拖动排序，或用上下按钮调整。需要整段自己播放时再选「自动错峰」。
4. 只要边框、阴影、圆角或蒙版时打开「外观」。这些设置不增加播放步骤。清除动画后，手写步骤、备注、计时和被引用的停驻点会保留。
5. 选中页面，打开「切换」。把相同标题或图形的源和目标连起来，拖动预览查看中途位置。手工配对最优先，其次为唯一连续键。相似性建议由作者确认。查看实际出发页，尤其是会跳页或反向播放的路线。

「一键编排」按阅读顺序给出方案。应用前核对将要增加的停驻点和总时长，检查与现有动作冲突的项目。撤销一次即可还原该批变更。切入「动画时间轴」可框选多条动作、对齐、独奏、静音或锁定。切回简洁模式会保留高级参数。

需要改变动作中段的速度或属性时，打开「动画时间轴」添加[属性关键帧](keyframes.md)。可先试[匀速与缓动对照](../examples/keyframes.deziro.json)。

## 直接修改动作

在「动画编排」工作区点选轨道，拖动动作条或边缘即可改起点、时长。在画布上改路径或镜头，在检查器中改属性。数据系列、行列和数据点按稳定键排序。跨页匹配可用「连线匹配」核对源对象和目标对象。具体操作见[时间轴与关键帧](keyframes.md)。

可用 `dzs commands edit_timeline --json` 查看离线命令。修改一个属性键前保留原时间与预期值。动作时间 `at`、`durationMs`、步骤停顿 `at_ms` 和播放头读数以毫秒计，属性键 `key_time` 是归一化进度。参阅[可运行的 CLI 示例](cli.md)。

## 数据、路径与镜头

在「动画 → 动画场景库」预览八个可编辑示例。选「同一组数据」试换数值列，插入后可继续调整源表。数值与标签按行键绑定。空值显示为缺失，正负值从同一个零点展开。在柱形图上比较大小，径向图适合短暂展示其他排列方式。切回表格可以查验未参加变换的列。

选择「局部特写」后在时间轴选中镜头动作，保存或重用命名视角。路径与观察目标可以分别编辑。需要等时经过指定点时设置关键帧时间，从 0 到 1 严格递增。观察路径两端和中间帧，确认引线、标签、固定标题均在画面内。预览的投影风险要用实际画面复查。图像可以改变裁切和外轮廓。描边文字表示轮廓绘制，不表示书写笔顺。

「运动风格」依次读取文稿、页、场景、对象和动作的覆盖值。批量更改前查看影响范围。单独编辑已锁定项可以解锁。对于有严格时间要求的示意图，直接设置毫秒数并锁定该动作。

| 风格 | 预设时长 | 适合的内容 |
| --- | ---: | --- |
| 学术 | 280 ms | 标题、段落与读数 |
| 优雅 | 450 ms | 图文错峰 |
| 电影 | 900 ms | 镜头和分层 |
| 技术 | 400 ms | 结构与路径 |
| 活泼 | 550 ms | 轻微弹性强调 |

## 地图与放映

- 在「空间」中拖动画框，Shift 拖空白框选，按住 Alt 暂停吸附。移动画框会保留原页序。章节可嵌套、折叠并指定全景。需要改变讲解次序时编辑路线。
- 编辑画布滚轮纵移，到页底后继续向下滚可进入下一页，到页顶后继续向上滚可回到上一页。Shift 加滚轮横移，Ctrl 加滚轮缩放。放映时向下滚动前进，向上滚动后退。Ctrl 加滚轮始终围绕指针缩放。按 R 恢复作者视角。按 X 展开后可用 Alt 加滚轮调间距。旧滚轮习惯和反转方向在「放映控制」里设置。
- 单击栏头聚焦。按住 Shift 依次点两个栏头或底部编号即可比较。在「双列比较」中，可直接打开底栏的左、右选择器更换一栏。选中对侧的栏会交换左右位置。演讲者窗口和放映右键菜单的「聚焦或比较」也有第一列和第二列的选择器。用 Shift 选中第一栏后，栏头会显示下划线。再选一次可取消，也可按 Esc。键盘用 Alt+数字键选栏，配合 Shift 选两栏。比较完成后按 Esc 恢复之前的布局。阶段、时间、视角和高亮可分别联动。
- 按 S 打开演讲者窗口，再按 M 查看私有地图。选择画框只预览。Enter 切换观众画面，Shift+Enter 临时前往，Esc 逐层返回。单屏用 M 也能导航，此时屏幕上的地图对现场观众可见。共享屏幕时只分享观众窗口。
- 在「放映控制」查看实际后端。自动、兼容和优先加速都是设备偏好。文字、连线和图表可以使用原生矢量。粒子会根据设备使用 WebGL2 或 Canvas。切换后端不改变讲解位置。

## 保存与交付

保留一份可编辑的 .dzs。要复用片段，可以将当前页另存为 .dzss，插入另一份文稿后核对外部绑定。模板 .dzst 会生成独立文稿。发送观众版本时选择离线 HTML，保持备注选项关闭。打开 HTML 后点「全屏放映」或按 F，在窗口和全屏之间切换时会保留当前步骤。PDF 可导出初态、终态和停驻点，自动进页的原始过渡帧不会单独占一张讲义。PNG 可指定步内时间、视图组合或命名视角。

```sh
dzs export talk.dzs handout.pdf --states all
dzs export talk.dzs detail.png --pages 1 --states 1.1 --position-ms 400
dzs export talk.dzs view.png --pages 1 --named-view detail
```

命令中的页码、步号和视角 ID 需要在当前文稿存在。使用 `--preflight` 检查选区和提示。输出前先选新文件名。

## English

Select a text box and open **Animate → By paragraph**. Advance once per item, or stagger the paragraphs automatically. The original text box stays editable. Turn off **Apply on click** to tune timing first. **Add effect** layers a cue, **Replace selected** edits only the chosen cue, and **Appearance** adds static styling without creating a stop. Use **Arrange effects** to review order, timing and conflicts as a batch. Select slides for transitions, verify shared objects in the midpoint preview, and lock local overrides before applying a new style.

Open **Animation → Motion library** for eight editable examples. Try **One series** with a different data column. Row IDs keep labels and values together. In **Local detail**, adjust a named camera view and its path. Use **Space** to move frames without changing playback order. Shift-drag to select multiple frames, or hold Alt to bypass snapping.

In the editor, scroll past a slide’s bottom or top edge to go to the next or previous slide. In an offline HTML show, press F to toggle fullscreen. During playback, scroll to advance or reverse, Ctrl+scroll to zoom, R to reset the view and Alt+scroll to adjust layer spacing. Shift-click two headings or two numbered buttons to compare panes. The first heading is underlined. Select it again or press Esc to cancel. After comparing, press Esc to restore the previous layout. Press M in the presenter window to preview a route privately. Enter goes to the selection. Shift+Enter visits it temporarily. Esc returns one level. A map opened on a single shared screen is visible to the audience. Save an editable .dzs and share offline HTML with notes disabled. See the [English guide](en.md) for setup and export.

For per-interval easing, property values, timeline editing and PowerPoint limitations, see [Property keyframes](keyframes.md#english).

## Motion API

1. Read `get_motion_catalog` and `get_motion_targets` with the chosen `scene_id` and `step_index`. Inspect stable keys, current motion, bindings and the revision. The [action schema](../schema/motion.schema.json) is the contract for version 1.
2. Open a copy of [the route example](../examples/route.deziro.json). Pass the [sample plan](../examples/motion-plan.json) as `plan` and the current revision as `expected_revision` to `preflight_motion`. Review channels, action order, diagnostics, stops, required features and match pairs. The sample moves the group and marks its child in parallel over 800 ms. The second stop lasts 280 ms.
3. Send the same arguments and a unique `request_id` to `apply_motion`. Retrying an identical request returns its receipt in the same session. The service retains the most recent 256 receipts. Use a fresh ID for an intentional edit. A stale revision requires reading the changed targets and preflighting again. One history undo reverses the whole batch.
4. Use `wait_for_render_settle` at `slide_id: "A"`, `step_index: 1` and `position_ms` of 0, 400 and 800. Inspect the PNG, bounds, issues, layers, match pairs and actual backend. Call `release_preview` in a finally block for each capture. The [executable test](../scripts/mcp-motion.mjs) exercises the full sequence including invalid inputs and rollback.

An action start can be a millisecond offset, `<<` for the previous start, `<` for the previous end, or a relative offset. An omitted start appends after the elapsed span unless a trigger changes that rule. For automatic entry use `enter: true` on the first step. An optional `minDurationMs` reserves time within a step. An empty replacement can clear generated effects, so preflight the entire list before using `replace: true`.

To measure synthetic load locally, run `node frontend/tests/benchmark-motion.mjs` after installing Playwright Chromium. Use `--quick --software` to test graceful fallback. Each full run measures 2,000 particles, 200 moving curves, 100 spatial frames and 20 teardown cycles. Results go under `.tmp/benchmark-motion`.

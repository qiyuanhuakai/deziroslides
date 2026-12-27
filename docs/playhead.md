# 在主画布编辑一步中的某一帧

单击步骤卡片，拖画布下方的时间尺，或在右边输入 `6.2`、`6.200s` 或 `6200ms` 后按 Enter。内容页有自动动画时可以直接操作第一段的时间尺。左侧的步骤菜单可以切换其他动画。展开「动画编排」和收起时沿用同一个播放头。

**看清当前模式。** 内容视图保持普通页的完整创作内容和场景停驻点。步内编辑使用本步的有限时间。0 ms 已执行这一刻的瞬时动作，上一停驻点可通过上一步查看。试播使用临时时钟，主动停止试播会回到原编辑位置，自然结束停在末帧。右侧的返回按钮切回内容视图。

## 定位与选取

时间尺获得焦点时，← / → 逐帧，Shift 加方向键跳到变化点，Home / End 到首尾，空格播放或暂停。在画布上点击正在播放的对象会定格最后画出的画面。拖动时按住 Alt 暂停吸附，Esc 或取消指针可回到拖动前的位置。时间尺左侧菜单也提供这些命令、按选中对象过滤和同一变化点上的动作列表。

选中的对象退场后会收起操作柄。拖回可见区间，选区会恢复。也可以点「定位到可见处」。编辑器优先检查所选动作附近的稳定帧，在全程隐藏时显示原因和可用的辅助轮廓。虚线没有命中区域，也不出现在放映、缩略图和导出里。只读文稿可以定位。

## 分别修改内容、字号和颜色

选中对象，在右侧「字段来源」查看每项属性对应的定义、创建或更新。途中改写了多次的标题可分别定位。点击动作来源可在动画编排中查看对应轨道。每项修改都会在当前时刻重新求值。

- **改来源**直接修改对应字段。它会影响该来源的整个有效区间，也可能改变其他使用相同定义的画面。
- **从此刻起**在播放头处插入一条即时操作，保留更早的内容。上方的「从本步」或「仅本步」决定后续继承。下一条显式改写仍会接管该字段。编译器禁止在同一步给同一属性混用两种继承范围。会改变原有恢复或相对时序的插入会被拒绝。
- **调整起点 / 调整终点**在连续更新途中显式选择一端。开始修改前先确认影响区间。路径、关键帧等独立动画控制的属性应定位到相应动作编辑。

输入法尚在组字、时间输入无效或来源已被其他编辑者替换时，先保留草稿再提示。切换步骤、时间和选区不会修改文稿。撤销和重做会恢复关联的编辑位置。编辑位置只在当前会话中保留。

## 预览的范围

时间尺不触发页面导航、外部动作或音频。视频按片段裁切范围和步内时间静音估算，交互触发时刻可能与现场不同。最多同时使用两个 1080p 预览解码器，超过容量或无法解码的片段显示封面。诊断报告包含定位次数、跳过的中间请求、上次取样和绘制延迟、缓存项数，不收集正文。

# Editing at a point in a step

Click or drag the ruler below the main canvas, or enter `6.2` or `6200ms`. Opening the motion workspace keeps the same playhead. With ruler focus, press the arrow keys for frames, Shift plus arrows for changes, Home or End for the limits and Space for playback. Hold Alt to ignore snapping. Click a moving object to freeze the last drawn pose. Use Find visible frame to locate a transient selection.

Content view retains the normal slide or scene stop. At 0 ms instantaneous changes may already have run. Stopping a trial restores the editing position. Letting it finish selects the final frame. Navigation is session-only.

Use **Field sources** to inspect the controller for each property. **Edit source** changes the existing definition or operation for its effective interval. **From this time** adds an immediate override and respects later writes. Choose **From here** or **This step** independently for inheritance. An incompatible scope or a change to prior timing is rejected. Pick an endpoint for interpolated updates. Follow a motion source to its track for driven properties.

Scrubbing does not run actions or play sound. Clip previews are approximate and muted, with up to two 1080p decoders. Additional or unreadable clips retain their posters. Selection guides and the playhead remain outside presentation and export.

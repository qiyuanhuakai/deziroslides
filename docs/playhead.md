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

## 在此插键与区间中点

拖到希望固定的时刻，在属性区的「在此插键」菜单选择通道，或用动画编排的菱形按钮。同一毫秒已存在键时直接选中。关键帧编辑器的「在区间中点插键」仍使用相邻键之间的中点。两者都保留相邻区间之外的键。

插键从目标自己的起点、错峰延迟和外层缓动计算通道进度。倒放到同一帧时，仍使用这个位置。多对象共享同一轨道要选择时间参照对象，预览会提示对其他目标的影响。新增键取通道的插值，在相机投影前计算。

直线、保持、常用三次缓动、可表示的贝塞尔和惯性区间按两侧分别拆分。有些弹簧或高次曲线无法用原格式精确拆分，色值也有舍入。此时先对照曲线和实际画面，确认后才修改。曲线折返时，同一通道时刻可能对应多个播放时间。

在单一可写轨道上可直接修改当前键，或在两键之间指定「调整起点」「调整终点」。数值通道还可选择「整体偏移」，修改量会作用到全部键。共享、叠加和锁定轨道需要先在动画编排中指定来源。普通修改不会自动打键。

## 预览的范围

时间尺不触发页面导航、外部动作或音频。视频按片段裁切范围和步内时间静音估算，交互触发时刻可能与现场不同。最多同时使用两个 1080p 预览解码器，超过容量或无法解码的片段显示封面。诊断报告包含定位次数、跳过的中间请求、上次取样和绘制延迟、缓存项数，不收集正文。

# Editing at a point in a step

Click or drag the ruler below the main canvas, or enter `6.2` or `6200ms`. Opening the motion workspace keeps the same playhead. With ruler focus, press the arrow keys for frames, Shift plus arrows for changes, Home or End for the limits and Space for playback. Hold Alt to ignore snapping. Click a moving object to freeze the last drawn pose. Use Find visible frame to locate a transient selection.

Content view retains the normal slide or scene stop. At 0 ms instantaneous changes may already have run. Stopping a trial restores the editing position. Letting it finish selects the final frame. Navigation is session-only.

Use **Field sources** to inspect the controller for each property. **Edit source** changes the existing definition or operation for its effective interval. **From this time** adds an immediate override and respects later writes. Choose **From here** or **This step** independently for inheritance. An incompatible scope or a change to prior timing is rejected. Pick an endpoint for interpolated updates. Follow a motion source to its track for driven properties.

Scrubbing does not run actions or play sound. Clip previews are approximate and muted, with up to two 1080p decoders. Additional or unreadable clips retain their posters. Selection guides and the playhead remain outside presentation and export.

## Insert a key here

Choose the channel in **Insert key here**, or use the diamond in the motion workspace. An occupied time selects the existing key. **Insert at midpoint** remains a separate operation in the key editor. Insertion accounts for each target’s start, stagger and easing, using the sampled channel value before projection. Shared tracks ask which target sets the time. A review dialog shows the affected interval and curves for approximate splits, color rounding or a clock with multiple crossings.

Edit one key directly, pick an adjacent endpoint or offset an entire numeric channel. For shared, layered or locked tracks, inspect the source in the motion workspace first.

## 从放映记录返回源文稿

1. 在「演讲录制」中回放整次录制，或试听一次访问。底栏同时显示视频时间和源步骤内的时间。倒放时视频时间继续前进，步内时间倒退。原演示暂停时，多个视频时刻可以指向同一幅画面。
2. 在底栏或右键菜单选「编辑源步骤」。编辑器会打开刚显示的源步骤，标出访问序号、方向和两个时间。进页转场定位到页面入口，单列独立播放定位到对应子场景。编辑器按毫秒定位。
3. 编辑文字、样式或动画后选「返回回放」。播放器从当前文稿重新求值并暂停在原访问的位置。调整前一段的时长后，仍按该次访问内的事件和偏移量返回。访问、步骤或方向已失效时会提示检查记录。

回放定位只在当前编辑窗口保留。关闭定位条不改录制。修改源内容会影响引用同一源状态的每一次访问。临时画笔、现场参数及黑屏等仅属于回放，没有写入源页面。替换片段的补录草稿需要先确认替换或放弃，以免在修改源步骤后覆盖旧记录。

## Editing a recorded frame

In **Record presentation**, replay a take or preview a visit. The video and step clocks can move in opposite directions. Use **Edit source step** in the playback bar or context menu, then **Return to replay** after making edits. Playback resolves the current deck and pauses at the original visit and event offset. A missing bookmark produces a warning. Repeated visits to the same source share edits. Temporary ink and live controls stay in the recording. Finish or discard a pending retake before editing its source.

## 只改一次停留

打开「演讲录制」，在访问片段旁选择「停留时间」。按视频起止时间和步骤选择区间，输入秒数或带 `ms` 的毫秒数。确认增减量，再点「应用到本次」。例如把第三次访问时的 1.300 秒改为 `625ms`，从这里起的后续视频内容会提前 675 毫秒。其他访问的时长、源动画和现场放映不变，可撤销和重做。

停留从暂停或动作结束后算起。若有批注，保留到最后一条批注的时间。播放中的媒体和中途打断的动作不列为停留。有旁白的访问只允许改末尾停留，且不能裁掉已录制的声音。

## Change a single hold

In **Record presentation**, choose **Hold time** for a visit. Select the interval by its video time and step, enter seconds or milliseconds (e.g. `625ms`), review the difference and choose **Apply to visit**. Undo and redo work on the selected change. Later video timestamps move by the difference. Source animations, live pacing and other visit durations stay intact.

A hold begins after a pause or a completed action and any subsequent annotation. Interrupted motion and playing clips are excluded. On narrated visits only the final hold can change, keeping the audio intact.

## 检查录制与源步骤

进入「演讲录制」时按当前文稿核对各次访问。步骤重排后仍按原 ID 查找。步骤移除、合并、拆分、改变动画目标或改变进行中的动作时长，都可能使一段访问失效。先在「受影响的视频区间」查看访问序号、原步骤、方向、视频起止时间和原步内位置。

1. 选择当前文稿中的目标步骤。只有原步骤 ID 与访问位置仍然匹配时才会预选。删除原步骤不会自动跳到相邻步骤。
2. 核对「改绑后」。例如原先在 5.300 秒的动作中暂停于 3.100 秒，动作延长到 10.600 秒后，对应位置为 6.200 秒。选择「定位到步骤」可关闭对话框，在主画布检查该位置，不修改录制。
3. 点「重新绑定」只更新所选区间。也可以明确选择本次访问里同一个源步骤的全部受影响区间。正放和倒放按原进度映射，停留、批注、语音和后续访问保留原视频时间。没有对应的页面或视图时，先恢复来源或补录。

新录制用步骤 ID、源时长和动画目标摘要核对引用。改文字、样式或曲线数值不影响目标摘要。旧录制可以核对已有的步骤和时间，缺少原始目标摘要时无法反推目标变化。改绑后的变速片段请用 v0.4.16 或更新版本回放。

## Repair a recorded interval

Open **Record presentation** to check the recording against the current deck. Each affected interval shows the original visit, step, direction and both time ranges. Reordered steps keep their stable IDs. A missing step never picks its neighbor.

Choose a destination and check the projected position. **Go to step** opens the source without changing the recording. **Rebind** applies to the selected interval. You can explicitly include all affected intervals of that source in this visit. Recorded forward and reverse progress scales to the new duration while pauses, annotation times, audio and visit boundaries stay fixed. Restore the original source or retake when a page or view is no longer available.

New captures store source duration and a digest of animated target identities. Older recordings cannot reveal past target changes without this digest. Use v0.4.16 or later to replay retimed intervals.

## 检查普通页的第一幅画面

「内容」显示普通页上的可编辑对象。放映切入页面时，等待入场的对象可能还看不见。在图层面板或时间尺菜单中选择「查看进页画面」，查看自动入场开始前的状态。点图层旁的动画图标可直接找到该对象。选择「查看步内画面」检查该对象入场过程中的画面，也可以从左侧下拉框选其他步骤并试播。

- 打开「从进页起显示此对象」让选定对象提前出现。同组的其他对象保留原来的错峰时间，后续退场和强调继续执行。关闭开关可恢复原效果。适用于普通页的淡入、浮入、擦除、揭示、书写及部分图表、段落和表格入场。
- 左侧预览会随设置更新。可在一次操作中改多个对象，点「应用」后统一撤销。取消会丢弃尚未应用的选择。仅定位、预览和放映不会写入此设置。
- 「定位到入场动作」转到主画布和对应的动画轨道。有未应用的选择时，按钮显示「应用并定位」。关键帧控制的可见性和对象变换请在动画编排中调整。

选择会保存在对应动作的 `x-entryVisible` 目标列表中。原动作的目标顺序、时长和触发方式不变。旧版应用可能忽略此扩展。导出独立 HTML 时请用新版本重新导出。

## Review an ordinary slide on entry

Content view keeps authored objects available for editing. Choose **View slide entry** in Layers or the ruler menu to see the slide after the transition, before the first step. The animation icon beside a layer selects its entrance. Use **View step frame** for the middle of that entrance or choose a later step in the preview.

**Show this object on arrival** makes one target visible immediately. Other targets keep their staggered timing. Later exits and emphasis remain active. Switch it off to restore the effect. Review multiple changes and apply them together, or cancel without changing the deck. **Locate entrance** opens the corresponding timeline lane. Keyframe visibility and object transformations stay under timeline control.

The optional `x-entryVisible` target list is stored on the original action. Older players may ignore it. Re-export existing HTML to use the updated player.

## 保留交互分支来编辑

在「模拟交互」中点击控件、按键或进入子场景，再选「在此分支编辑」。动画工作区中暂停的交互试播也有同一入口。画布下方会显示当前场景、阶段和变量。进入子场景后，编辑的是该场景的源对象。

拖动时间尺会在当前分支里重新计算画面，保留变量、图层和视角。它不会重放输入、导航或声音。对象修改正常写入原稿，模拟结果只保存在窗口中。预览、缩略图、放映和导出仍从文稿自己的初始状态开始。

切换步骤后再返回仍可继续编辑。选「重置分支」会清除当前步骤的模拟状态，保留文稿修改和当前时刻。返回内容视图或更改相关交互定义也会清除分支。文稿撤销不会恢复已清除的模拟。

## Edit a simulated branch

Use **Edit this branch** from the interaction simulator or a paused interactive preview in the animation workspace. The bar under the canvas identifies the scene, stage and variable values. Following a link to a subscene opens that scene for editing.

Scrubbing evaluates the same simulated variables, layers and view without replaying input, navigation or sound. Object edits change the source. The simulation stays in the editor window and never changes the starting state for previews, thumbnails, playback or export.

Return to the same step to resume. **Reset branch** clears the simulation for that step while keeping document edits and the current time. Returning to the content view or changing the relevant interaction definitions also clears it. Undo cannot restore a discarded simulation.

## 同一毫秒有多条变化

将时间尺停在标记上，从步骤菜单打开「此刻的动作」。列表先显示刚结束的普通动作，再按执行顺序列出该时刻的变化。选择一次即时变化，或在动画轨道菜单选择「编辑动作值」。对照动作 ID、目标和作用范围，单独修改这条动作已有的文本、数值、显隐或样式。这里显示原始值，左侧预览展示整帧。

如果同一毫秒后执行的动作又修改了这个字段，面板会指出覆盖它的动作 ID。修改前一条动作不会改动后一条。点击「预览更改」后再应用。锁定片段需先解锁。原来的相对时序、后续覆盖和其他通道保持不变。

## Multiple changes at the same instant

Stop on a marker and open **Actions here** from the step menu. Finishing operations come first. Select an instantaneous change or choose **Edit action values** in the timeline. Check the target, ID and scope. The fields show that operation's own values while the preview shows the complete frame.

When another operation takes over the same field at the same instant, the form identifies it. Edit only the intended text, number, visibility or style. Preview before applying. Relative timing, other fields and later actions remain intact. Unlock locked clips before editing.

# 属性关键帧

[动画指南](motion.md) · [示例文稿](../examples/keyframes.deziro.json) · [English](#english)

## 让两个标记同时到达终点

打开示例，前进一步。两个标记用 2.4 秒走完 840 px。上方标记匀速，600 ms 时走了 210 px。下方标记先加速再减速，此时只走了约 131 px。到 1200 ms 时，两者都走了一半。

1. 选中下方标记，打开「动画时间轴」。选水平位置轨道和第一个关键帧。曲线描述从这一帧到下一帧的进度。
2. 拖动两个贝塞尔控制点，或输入四个坐标。把曲线换成直线再预览，两个标记会并行移动。
3. 点「插入关键帧」。编辑器取相邻两帧之间的时间中点，并从原曲线采样属性值。拖动中间帧可修改时间，也可直接输入百分比。首尾固定在 0% 和 100%。
4. 预览后点选时间轴上的点核对位置。「对齐到整步」让整条轨道占满当前步骤，清除延迟和错峰。确认后可一次撤销本次编辑。

## 新建与调整

- 选中对象后点「＋ 属性轨道」。留空选择可添加镜头轨道。属性列表只显示当前目标可用的选项。多个目标共用一组值，错峰时定位首个目标。
- 位置、尺寸、缩放、角度和不透明度可连续变化。填充和文字颜色按预乘透明度插值。可见性在下一个采样点切换。想让某段时间静止，选择「保持到下一关键帧」。
- 同一时段内，位置与水平位置都写入 x。默认提示冲突。选择「覆盖」可让后执行的轨道写入绝对值。选择「相加」时填偏移量。遇到其他预设也控制该属性时，把两段错开。
- 平面移动路径可显式「拆解为位置关键帧」。有时间标记时保留原时间，否则按播放器使用的路径长度分配。恢复原路径会放弃对这些点的编辑。含深度或尺寸变化的路径保持原样。打开旧稿不会自动拆解预设。

## 文稿与交付

以下动作位于示例的 `pace` 场景。`at` 与 `durationMs` 以毫秒计。`t` 为动作内的相对进度。每条轨道有 2 至 512 个严格递增的采样点。

```json
{
  "id": "smoothMotion",
  "version": 1,
  "kind": "keyframes",
  "targets": ["smooth"],
  "property": "x",
  "at": 0,
  "durationMs": 2400,
  "keys": [
    { "t": 0, "value": 306, "ease": "bezier", "bezier": [0.3333333333333333, 0, 0.6666666666666666, 1] },
    { "t": 1, "value": 1146 }
  ]
}
```

属性及单位见 [动作规范](../schema/motion.schema.json) 的 `x-properties`。用 MCP 的 `get_motion_catalog` 查看能力，先 `preflight_motion`，再 `apply_motion`。镜头用空目标数组。`blend` 可省略或写 `replace`，支持偏移的属性还可写 `add`。

```sh
dzs validate examples/keyframes.deziro.json --layout
dzs convert examples/keyframes.deziro.json pace.dzs
dzs export pace.dzs pace.html
dzs export pace.dzs pace.pptx --headless --pptx-mode motion
```

原生放映和离线 HTML 使用同一采样器。普通页导出 PPTX 时，在可映射的独立对象上用 [PowerPoint 的时间值列表](https://learn.microsoft.com/en-us/dotnet/api/documentformat.openxml.presentation.timeanimatevalue?view=openxml-3.0.1) 近似水平和垂直位移。也可映射部分两帧的颜色变化和完整淡入淡出。请核对导出报告中的 `approximate` 和 `skipped`。镜头、相加轨道、复杂父级变换等无法保真时，建议分发 HTML。

## English

Open the [pace example](../examples/keyframes.deziro.json) and advance once. Both markers travel 840 px in 2.4 seconds. At 600 ms the upper marker has covered 210 px and the lower one about 131 px. They meet halfway at 1200 ms.

Select the lower marker and open **Motion timeline**. Select the first key on its X position track and drag the Bézier handles. Choose linear easing to make both markers move together. Insert a sampled midpoint and drag it to retime the interval. **Fit to step** spans the step and clears delay and stagger. Apply the edit, then undo it in one operation.

**＋ Property track** targets the selected objects or the camera when the selection is empty. Each track has 2–512 ordered keys with `t` running from 0 to 1. The easing on each key controls the following interval. Visibility is discrete. Use **Hold** to keep a value until the next key. Overlapping writes to a property require explicit replacement or a supported additive offset. Expand a planar motion path only when needed. Restoring its source path discards subsequent edits to those keys.

The commands above validate layout and export the example. The native player and standalone HTML share a sampler. PowerPoint supports an approximation of independent X/Y tracks, simple two-key color changes and complete fades on ordinary slides. Check the export report for approximations and omissions, including camera tracks and complex transforms.

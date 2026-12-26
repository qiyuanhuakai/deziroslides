# 放映与导出 · 当前源码

[主页](../README.md) · [CLI](cli.md) · [MCP](mcp.md) · [English](#english)

把 `.dzs` 留作可继续编辑的原稿。分享时按听众需要选择交互式 HTML、静态文件或视频。把对象交给 PowerPoint 用户修改时，另导出可编辑 PPTX。

## 同一份讲解在不同环境中的表现

| 能力 | 桌面应用 | 离线 HTML |
| --- | --- | --- |
| 放映 | 从头或当前位置开始，前进、倒放、跳转、临时访问与返回 | 双击打开，可在窗口和全屏间切换。全屏请求被拒时继续在窗口播放 |
| 图解 | 数据绑定、相机、变换、多视图比较、控件、关联高亮 | 使用随文件附带的 Web 播放器。保留公开路线的步骤、视角、操作与返回 |
| 效果与媒体 | MyGo 原生舞台。视频播放依赖系统解码器 | 使用浏览器的绘制与解码能力。检查字体替代、视频编码和减少动态设置 |
| 演讲者 | 可管理窗口、备注、地图、排练与录制 | 需要允许弹出窗口才能分屏。禁止弹窗时可用单屏。默认不含私有备注 |
| 阅读 | 编写公开讲解，选择导出范围 | 用目录、滚动和拖动查看图解。切回放映时保留位置 |
| 创作 | 编辑、审阅、录制管理、CLI、MCP | 观众包不提供编辑和提案功能 |

编辑器、观众窗口和演讲者窗口均使用 MyGo。离屏导出和版式检查默认也使用 MyGo，可在没有桌面或浏览器的环境中运行。PDF 用页面位图保留外观，叠加可搜索的文字层，放大时会受位图分辨率限制。

用 `dzs validate talk.dzs --visual --target html` 检查网页呈现，或用 `dzs export talk.dzs talk.pdf --renderer web` 选择浏览器输出。两者均需安装 Chromium、Chrome 或 Edge。字体、媒体解码与特效可能因平台而异，交付时请复核目标环境。

## 生成观众版

```sh
dzs new talk.dzs --example flow
dzs validate talk.dzs --visual --min-font-size 12pt --json
dzs export talk.dzs show.html --verify --json
dzs export talk.dzs reader --folder --reading --verify --json
```

- 单文件内嵌播放器和所需资源。文件夹版请整体复制，打开 `index.html`。相对路径资源可离线访问。播放器随文件固定，升级后重新导出才能使用新播放器。
- 通过 `--route` 指定路线。用公开讲解补充说明和来源。核对要公开的图文、数据、可访问分支与媒体本身。`--notes` 会让收件人读取讲者备注，默认关闭。创作源树、音频和备份应分开保存。
- 用 `--preflight --json` 检查体积构成、字体、资源与隐私提示。导出默认尝试在浏览器打开成品，无浏览器时报告未检查。`--verify` 要求完成该检查。发布前再断网复演实际分支、全屏和返回。冒烟检查不能覆盖每种现场操作。

## PowerPoint 协作

| 模式 | 页面和对象 | 适用情况 |
| --- | --- | --- |
| `image` | 默认每页终态一张整页图片 | 只需展示，尽量固定版式 |
| `editable` | 标题、段落、常见图形、连接线、图片和表格尽量转换为原生对象 | 继续改字、替换图片或调整对象位置 |
| `motion` | 默认把初始画面和各步拆成独立页。可靠匹配时尝试 Morph 平滑切换 | 需要逐步讲解，接收方可继续编辑步骤页 |

```sh
dzs export talk.dzs editable.pptx --pptx-mode editable --preflight --detailed --json
dzs export talk.dzs editable.pptx --pptx-mode editable --pptx-text layout --json
dzs export talk.dzs steps.pptx --pptx-mode motion --pptx-morph off --json
```

指定 `--states` 可覆盖默认状态。`--pptx-text editable` 保留段落并允许重新排版，`layout` 用实测断行尽量固定文字位置。`--pptx-native` 选择要转换的类型，`--pptx-raster` 可按场景和对象指定保留外观。快速预检是估算，详细预检测量实际对象。逐页查看转换报告，核对局部图片、失去吸附的线条、字体替代和整页回退。

可编辑版可加 `--pptx-video`，用 `--pptx-clips 1.1,1.2` 选择已导出状态中的动画，用 `--pptx-play click` 或 `auto` 选择播放方式。程序会尝试嵌入带封面的 H.264 片段。无法安全分离或编码时保留静态结果并列明原因。嵌入视频与 `motion` 分开使用。

PPTX 导出仍属实验功能。图表、公式、投影、遮罩或特效可能成为组合图形或图片。形状组合无法直接编辑原始数据。PowerPoint 的字体、断行、Morph 和视频播放受目标版本与设备影响。发送前请在实际播放环境检查。导出的文件不保留 DZS 创作关系、交互逻辑和审阅记录，也不支持导回 DZS 往返。

## 记录讲解与生成视频

1. 在放映中选择录制起点。需要旁白时先选麦克风、检查电平。拒绝权限或设备掉线时可继续无声录制。录制的是演示中的操作和可选旁白，桌面其他窗口不参与。
2. 暂停**录制**会一起暂停放映和采音。只暂停**动画**时，可以继续讲解。结束后在观众画面回放，核对临时跳转与重复访问。重录一页时确认所替换的访问片段。
3. 生成 MP4 需要系统路径上的 `ffmpeg` 和 `libx264` 编码器，带旁白时还需要 AAC。可用的 `ffprobe` 会参与检查。没有编码器时可导出 PNG 序列。安装包不附带 FFmpeg。

```sh
dzs export talk.dzs talk.mp4 --resolution 1080p --fps 30 --hold-ms 1500
dzs export talk.dzs frames --sequence --transparent --fps 60
dzs inspect talk.dzs --recordings --json
```

`--timing` 可选动画时长、固定停留、排练或录制。单独指定 `--hold-ms` 会使用固定停留。已有录制时使用 `--timing recording --recording ID`，用 `--visits 2-4` 选择连续访问。`--narration`、`--laser` 和 `--annotations` 分别加入旁白、激光笔和批注，默认都关闭。PNG 序列不含音轨。用 `--progress-json` 查看进度，按 Ctrl+C 取消。文件夹输出使用新目录。

## English

Keep the editable DZS original. For an audience, export a single offline HTML file or copy the whole folder and open `index.html`. Public reading passages come from the author’s public explanations. Notes are private unless exported explicitly. Test the selected route offline, including branches, return points and fullscreen. `--verify` requires a browser to open the exported file. The player stays at the exported version until you export again.

The editor and both presentation windows use MyGo. Offscreen checks and exports use MyGo by default. A native PDF contains page images and a searchable text layer. Use `--target html` for browser checks or `--renderer web` for browser rendering. Web playback preserves the public show, comparison views, controls and navigation. Font availability, media decoding, effects and window permissions can vary. A blocked popup or fullscreen request leaves the show usable in a window.

PowerPoint export is experimental. The default is a full-slide image. Choose `editable` for native Office objects with image fallbacks or `motion` for step slides with optional Morph. The editable mode can embed selected animations as MP4 clips. Review per-page conversion results and check the actual presentation in the target Office version. Editable shapes do not provide an underlying data workbook. DZS editing relationships and interactive controls cannot round-trip through PowerPoint.

Record slideshow events and optional narration in the desktop app. Voice, ink and laser overlays require separate export choices. Install FFmpeg with libx264 for MP4 and AAC for voice, or export a silent PNG sequence without an encoder. See [the CLI guide](cli.md) and `dzs export --help` for options.

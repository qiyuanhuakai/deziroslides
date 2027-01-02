<img align="right" alt="DeziroSlides" src="docs/icon.png" width="80" height="80">

# DeziroSlides

[![CI](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml/badge.svg)](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml) · [下载 v0.5.0](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.5.0) · [发行说明](docs/releases/v0.5.0.md) · [English](docs/en.md)

**DeziroSlides 是一个 AI 优先、人类拥有完整编辑权、基于 Web 渲染技术的高级交互式演示创作平台。**

你可以让 AI 把一段推导拆成几步，在桌面编辑器里亲手调整每个图形、标注和动画，再把整场演示导出为一个 HTML 文件。听众用浏览器就能离线播放、切换视角、比较不同状态。

[下载五页汇报示例](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-report.html) · [下载交互演示](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-demo.html) · [打开示例源文件目录](examples/dzs)

[下载通用离线播放器](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides.html) · [12 个可编辑示例的操作指南](docs/interactive.md) · [下载阻尼弹簧演示 HTML](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-spring.html)

**v0.5.0 正式版**　用 [Lua、CLI 或 MCP](docs/lua.md) 批量编排页面，用[组件包](docs/packages.md)复用模板和交互图形。保存后可在编辑器里继续修改。桌面端和[离线播放器](docs/player.md)共用 Go 播放核心。

**升级与兼容**　在「设置 → 软件更新」检查更新。RC.6 及更早版本无法读取使用紧凑存储的文稿。与旧版用户协作时，可[另存兼容副本](docs/dzs.md#密集动画的存储与兼容)。已有 HTML 需要重新导出才能使用新版播放器。

**五套界面主题**　平白、液态玻璃、科幻、澄湾和折页均支持明暗模式。桌面导出的 HTML 沿用当前主题的控件配色，文稿内容保留原样。

![稳定分组示例。左侧「对象」列出可编辑的数字，右侧「动画」显示每次移动的起点和时长。](docs/authoring-zh.png)

**大型文稿**　[密集动画](docs/memory.md#密集动画)可共享轨迹和绘制数据。独立网页播放器等到选中文稿后再启动 WebAssembly，翻页后释放视频链接。

[试用三个示例](skills/deziro-assembly-animator/references/quickstart.zh.md) · [放映和导出能力](docs/delivery.md) · [原生桌面与菜单验证](docs/native.md)

## 安装稳定版

| | x64 | ARM64 |
| --- | --- | --- |
| Windows | [Setup ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-0.5.0-windows-amd64-setup.exe) | [Setup ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-0.5.0-windows-arm64-setup.exe) |
| Ubuntu 24.04 | [.deb ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-0.5.0-linux-amd64.deb) | [.deb ↗](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides-0.5.0-linux-arm64.deb) |

Windows 运行安装程序，安装后重新打开终端即可使用 `dzs`。Ubuntu 在下载目录执行 `sudo apt install ./DeziroSlides-0.5.0-linux-amd64.deb`，ARM64 设备将文件名中的 `amd64` 换成 `arm64`。

**v0.3.1 至 v0.3.6 用户请使用安装包升级一次。** 应用内更新同步升级桌面应用、`dzs`、MCP 服务和配套技能。升级后请重启已连接的 MCP 服务。仍在使用 v0.2.5 或更早版本 Debian 包的用户需安装一次新版 Debian 包，才能让系统命令跟随应用更新。

[校验文件摘要](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/SHA256SUMS) · [验证 GitHub 构建来源](docs/releasing.md#核对构建来源) · Windows 安装程序未签署 Authenticode。

## 直接修改文稿

单击对象选择整体，再点一次选中单元格或数据系列。双击文字即可在原处修改。**Esc** 逐层返回，**F8** 召回浮动快捷栏，**F1** 搜索快捷键。**Ctrl+H** 查找和替换文字，**Ctrl+Shift+H** 全局替换字体。

- [从选中到修改](docs/workspaces.md)涵盖组合、裁切、图表数据、页码和自动时间。
- [公式与行内公式](docs/formulas.md)介绍 Typst 与 LaTeX 混排、语法切换和离线显示。
- [编辑动画](docs/keyframes.md)介绍如何拖动动作、改路径和关键帧、拆分停顿，以及试播一段讲解。
- [性能诊断](docs/memory.md)介绍如何区分私有工作集、Go 堆、图片缓存和任务峰值。

## 从编辑到放映

1. **编辑**　在桌面应用中新建文稿，或打开[示例](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/geometry.dzs)。用 `.dzs` 保存文字、图片、数据、动画和演讲备注。
2. **编排**　先排好页面，再为需要讲解的对象添加步骤。试播时检查每一步的起点和终点。[动画指南](docs/motion.md)
3. **放映**　按 F5 从头开始，Shift+F5 从当前页开始。左右方向键切换步骤。右键菜单可打开总览、切换画笔或使用激光笔。按 S 打开演讲者窗口。放映底栏会自动隐藏，将鼠标移到屏幕底边或轻点触屏底边即可唤出。
4. **分享**　按用途选择交付格式。分发源文件前检查隐藏页、备注和原始媒体。

| 用途 | 格式 | 保留的内容 |
| --- | --- | --- |
| 继续创作 | `.dzs` 文稿、`.dzst` 模板、`.dzss` 场景 | 可编辑对象、关系、动画和资源 |
| 浏览器放映 | 单文件 HTML 或文件夹 | 动画、交互、可选滚动阅读。默认移除备注，按 F 切换全屏 |
| 讲义与插图 | PDF、PNG | 指定页面或步骤的静态画面 |
| 与 PowerPoint 用户协作 | PPTX（实验性） | 普通页可保留页内动画，分步演示可按步拆页。可选可编辑对象、整页图片、嵌入视频和演讲备注 |
| 录制与回放 | MP4、PNG 序列 | 按路线或演讲记录输出连续画面。MP4 可选旁白 |

PPTX 仅支持单向导出。请保留 DZS 源稿并附上 HTML，复杂稿需在目标设备上试放。视频编码需要本机可用的 FFmpeg。

## 用 Git 管理文稿

```sh
dzs unpack talk.dzs src --git
dzs validate src/project.deziro.json --full
dzs pack src rebuilt.dzs
```

打开 **`src/project.deziro.json`**，在编辑器里按 **Ctrl+S** 直接保存到源树。每个场景和步骤有独立文件，图片单独存放。只改一步的备注，就只写这一步的 JSON。将入口文件与 `src/project.files/` 一起提交。

保存前会检查磁盘上的改动。若编辑期间有脚本或其他窗口改写源树，请先另存副本，再重新打开入口合并。交付时用 `pack` 生成带封面和缩略图的文稿。

需要单个自包含 JSON 时，使用 `dzs convert talk.dzs talk.deziro.json`，反向转换时交换输入和输出并选择新文件名。[格式与往返规则](docs/dzs.md) · [旧稿迁移](docs/migration.md)

## AI 与自动化

```sh
dzs validate talk.dzs --visual --min-font-size 12pt --json
dzs apply talk.dzs revised.dzs --commands edits.json --layout
dzs export revised.dzs show.html --reading --verify
dzs mcp --help
dzs --skill-path
```

`--full` 检查结构、引用和媒体。`--layout` 实测停驻画面，`--visual` 还检查过渡采样、投影字号、标注与交互热点。默认由 MyGo 离屏渲染。要检查浏览器中的呈现，可加 `--target html`，需安装 Chromium、Chrome 或 Edge。通过采样后，仍需复核关键过渡和交互路径。

`dzs mcp` 默认通过标准输入输出运行。需要与人共享编辑器时使用 `dzs mcp --gui`。技能位置由 `dzs --skill-path` 返回。

[Lua 创作](docs/lua.md) · [本地组件包](docs/packages.md) · [放映控件与离线交付](docs/playback-controls.md) · [批量编辑与无头校验](docs/cli.md) · [MCP 配置](docs/mcp.md) · [创作技能](skills/deziro-assembly-animator/SKILL.md)

## 我们的愿景

原生应用承担创作与现场放映，独立 HTML 承担高保真、跨平台、零安装分发。对于传统文档格式，我们尽力兼容。

我们希望同一份 `.dzs` 文稿拥有四种能力。

- **PowerPoint 的人工编辑自由度。** 在 DeziroSlides 里编辑 `.dzs`，应当像在 PowerPoint 里编辑 `.pptx` 一样自由。
- **HTML 的视觉与交互自由度。** 一张图可以随讲解展开，也可以让听众自己探索。
- **Manim 的对象关系与程序化动画能力。** 定义 M 为线段 AB 的中点，移动端点时，M 始终跟随。
- **面向 AI Agent 的结构化创作与重构能力。** AI 能理解对象之间的关系，重新编排讲解步骤，保留你手工调整过的细节。

**将这四种能力统一在一个人类可以直接编辑、AI 可以直接理解、浏览器可以直接播放的文稿模型中，是 DeziroSlides 的核心价值。**

## 开发和许可

按 [go.mod](go.mod) 安装 Go，准备 Node.js 22，在仓库根目录运行以下命令。

```sh
npm ci --prefix frontend
npm run build --prefix frontend
go run -tags mygo_nowebview,mygo_noinspector .
```

从源码构建还会生成一个[独立浏览器播放器](docs/player.md) `build/player/DeziroSlides.html`。直接打开它，选择或拖入本地文稿即可离线放映。桌面、浏览器与可嵌入的 [Go 播放接口](player) 使用同一套动画核心。

[应用入口](main.go) · [编辑器与放映](internal/app) · [界面控件](internal/ui) · [绘制引擎](internal/stage) · [文稿存储](internal/store)

[构建与发布](docs/releasing.md) · [文稿模型](schema/deziro-v2.schema.json) · [第三方许可声明](THIRD_PARTY_NOTICES.txt)

应用和离线播放器采用 [MITNC-1.0](LICENSE)（MIT + NO CLAUDE）。deziro-ui 使用其双许可中的 MITNC-1.0。文稿与媒体的授权由创作者管理。

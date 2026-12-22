# DeziroSlides

[![CI](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml/badge.svg)](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml) · [下载 v0.2.5](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.2.5) · [发行说明](docs/releases/v0.2.5.md) · [旧稿迁移](docs/migration.md) · [English](docs/en.md)

## 我们的愿景

**DeziroSlides 是一个 AI 优先、人类拥有完整编辑权、基于 Web 渲染技术的高级交互式演示创作平台。**

我们的目标是让原生应用提供最佳的创作与放映体验，让独立 HTML 实现高保真、跨平台、零安装分发。观众只需用浏览器打开一个文件，就能离线放映并参与互动。对于传统文档格式，我们会尽力兼容。

我们希望把四种能力带到同一份 `.dzs` 文稿中。

- **PowerPoint 的人工编辑自由度。** 在 DeziroSlides 中编辑 `.dzs`，应当像在 PowerPoint 中编辑 `.pptx` 一样自由。即使整页由 AI 生成，你也能逐项修改文字、图形和动画。
- **HTML 的视觉与交互自由度。** 一张图既能随讲解逐步展开，也能让观众点击查看细节、切换视角、比较不同状态。
- **Manim 的对象关系与程序化动画能力。** 把 M 定义为线段 AB 的中点后，只需为两个端点编排动画，M 就会随之运动，始终位于两者正中。
- **面向 AI Agent 的结构化创作与重构能力。** AI 能读懂对象之间的关系，把一段推导拆成三步动画，同时保留你手工调整过的图形和标注。

这四种能力各自都有成熟的实现。**DeziroSlides 的核心价值，在于将它们统一到同一个文稿模型中，让人类可以直接编辑，AI 可以直接理解，浏览器可以直接播放。**

## 安装与试用

用 DeziroSlides 制作一场汇报。普通页放标题、配图、表格和公式，讲到重点时在同一页逐步展开。听众提问时，打开细节或并排比较几种情况，返回后从刚才的画面继续。收件人用浏览器就能断网放映。

![普通汇报示例第 4 页。表格与柱状图读取同一份数据，显示从 15 段到 16 段时误差降到 1 像素以内。](docs/report.png)

**v0.2.5** 右下角可切换普通视图、幻灯片浏览和窗口阅读，也可以直接放映。保存进度和取消按钮始终位于快捷栏上方。新增无头版式检查、批量编辑和默认不打开窗口的 `dzs mcp`。请运行新版安装包升级 `dzs`，应用内更新只升级桌面程序。

制作动画可以先看[从普通页到分步演示](docs/motion.md)，再试「动画 → 动画场景库」。使用新动作的工作稿请留在支持对应能力的版本里编辑，给观众发送离线 HTML。

| 平台 | 下载 | 打开方式 |
| --- | --- | --- |
| Windows | [x64 安装程序](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-0.2.5-windows-amd64-setup.exe) · [ARM64 安装程序](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-0.2.5-windows-arm64-setup.exe) | 运行向导，随后从开始菜单启动。需要 WebView2 Runtime。 |
| Ubuntu 24.04 | [x64 Debian 包](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-0.2.5-linux-amd64.deb) · [ARM64 Debian 包](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-0.2.5-linux-arm64.deb) | 在下载目录执行 `sudo apt install ./DeziroSlides-0.2.5-linux-amd64.deb`。ARM64 设备把文件名中的 `amd64` 改成 `arm64`。 |
| 只看演示 | [五页普通汇报](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-report.html) · [互动与四栏对比](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/DeziroSlides-demo.html) | 下载 HTML，用 Edge、Chromium 或 Firefox 打开。 |

Windows 安装到当前用户目录 `%LOCALAPPDATA%\Programs\DeziroSlides`，可在系统「设置 → 应用」卸载。Windows 安装程序没有 Authenticode 签名。发布页提供 [SHA256SUMS](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.2.5/SHA256SUMS)。Ubuntu 可在应用菜单启动，或运行 `deziroslides`，卸载用 `sudo apt remove deziroslides`。卸载保留用户文稿。

四个安装包均可用 [GitHub 构建来源证明](docs/releasing.md#核对构建来源)核对源码提交和文件摘要。

**混排文字**选中整个文本框时，属性栏显示全框的字号和颜色。双击后选中部分文字，可只改选区。字号不同会显示“多种值”，颜色不同会显示混合标记。改字号保留各段颜色，改颜色保留各段字号。支持小数字号。

**保存时可以继续编辑**。Ctrl+S 保存按下时的内容。随后输入的文字保留为未保存状态，再按 Ctrl+S 即可保存。若磁盘文件被其他程序改写，仍会提示冲突。

**已有旧稿**可以直接打开。按 **Ctrl+S** 时，`报告.deziro.json` 会建议另存为 `报告.dzs`，原稿保留。给 v0.1.0 用户发可编辑副本时，选「文件 → 另存与分享 → 可编辑 JSON」。[旧稿迁移与恢复](docs/migration.md)介绍了同名文件、恢复副本和版本兼容性。

## 选择文件类型

| 文件 | 打开时 | 如何复用 |
| --- | --- | --- |
| [文稿 .dzs](examples/dzs/minimal.dzs) | 编辑原文件。 | 发送给协作者，保留动画、备注、隐藏页、私有内容及原始媒体。 |
| [模板 .dzst](examples/dzs/minimal.dzst) | 新建一份独立文稿。 | 在「另存与分享」中选择「模板」，核对文字、字体和资源，按需加入公开示例。 |
| [场景 .dzss](examples/dzs/minimal.dzss) | 预览步骤，当前文稿保持不变。 | 将静态组件放入画布，或将独立的动画插为新页或可点击的子场景。 |

想试一遍完整流程，可先打开模板，再选「插入 → 插入场景」，选上表里的场景并插为新页。按 F5 放映，翻到新页后再前进一步，红点会移到线段中点。返回编辑器后，拖动对象四角或边上的手柄改变大小。按住 Shift 等比缩放，用 Ctrl+Z 撤销整次拖动。

Windows 安装程序会为当前用户登记三种文件类型。旧版通过应用内更新升级后，首次启动也会补齐登记。没有默认关联时，双击会交给 DeziroSlides。已有选择会保留，可在「设置 → 应用 → 默认应用」中搜索扩展名进行更改。旧版未安装缩略图组件时，需运行安装程序才能显示封面。「文件 → 最近文件与模板」可直接查看已打开的模板和场景。

**精确调整尺寸**时，在右侧「位置与大小」输入宽和高。文本框的宽高控制换行与可用空间，文字大小由「字号」控制。图片默认「完整显示」，只加宽外框时可能出现留白。选择「编辑图片 → 图片适配」，用「填充裁剪」铺满外框，或用「拉伸」让图片跟随宽高变化。

## 从一张空白页开始

1. 启动后选「封面」，双击占位符输入题目。[全部版式](docs/layouts.png)包含目录、左右对比、方法流程、图表结论等 14 种版式和空白页。
2. 选中左侧页面，按 **Ctrl+M** 新建页，**Ctrl+D** 复制页。拖动缩略图排序，章节菜单能折叠或隐藏整章。在画布中，复制和删除作用于所选对象。编辑文字时保留文本快捷键。
3. 直接插入文字、图片、表格、图表和公式。可粘贴电子表格中的单元格，或让表格与图表共用数据。双击文字编辑，**Ctrl+Enter** 提交富文本，**Esc** 取消。空格拖动画布，滚轮纵移。滚到底部再向下滚进入下一页，滚到顶部再向上滚返回上一页。整页已显示时直接翻页。Shift 加滚轮横移，Ctrl 加滚轮围绕指针缩放。选中对象后用方向键微调，按住 **Shift** 加大步长。用 **Ctrl+Shift+C / V** 复制和应用格式。
4. 在右侧调整页面、母版和文稿主题。换版式后检查「待安置」内容。调整画布尺寸前先预览，批量变更可一次撤销。底部输入 Markdown 演讲备注，按 **Ctrl+S** 保存项目。
5. 选中文字或图片，打开「动画」选择预设。用「动画列表」修改顺序和触发方式。选择页面后打开「切换」。需要手工定义一组操作时，仍可用「添加步骤」保留原画面并展开时间轴。

[新建界面](docs/welcome.png) · [分步编辑](docs/editor.png) · [English / 液态玻璃](docs/liquid-glass.png)

在设置中切换简体中文、English、明暗模式及平白、液态玻璃、云母、亚克力外观。编辑器使用 MyGo 和 [deziro-ui v0.8.1](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.8.1/packages/ui-native)。平白与液态玻璃使用原生桌面配方，云母和亚克力使用应用配色与系统材质。透明效果不可用时保留实色背景。应用外观独立于文稿的主题与导出配色。

## 用内置示例练习

从「文件」选示例，可直接编辑并另存。下表链接指向原有 JSON 项目。[二进制样稿与原稿对照](docs/dzs.md#样稿对照)包含 DZS 版。

| 示例 | 可尝试的操作 |
| --- | --- |
| [普通汇报](examples/geometry.deziro.json) | 打开第 4 页，在图表与三线表之间核对数值。选择「三页短讲」路线，只放映第 1、3、4 页。 |
| [分步动画](examples/traversal.deziro.json) | 看节点 B 在第 1 步的变化。打开[编排时间轴](docs/timeline.png)，拖动播放头，再倒放。这个示例仍保留旧格式，可用来练习迁移。 |
| [互动对比](examples/explore.deziro.json) | 在第 1 页按 → 播放，点 B 打开来源，再打开中点说明。按两次 Esc 分层返回，按 K 继续。在第 2 页拖动阶段轴，点栏头单独查看一栏，再按 Esc 回到比较。 |
| [跨页转场](examples/route.deziro.json) | 单独打开项目，观察圆点跨页移动，输入 `2.1` 再按 Enter，随后倒放。 |

![四条轨道各自保留不同数量的步骤，共用起点、移动和终点三个阶段。](docs/explore.png)

**编辑范围**决定一次改动保持多久。「从本步」向后延续，「仅本步」在下一步恢复，「全局」修改对象首次出现时的定义。起点留空让动作接在已有动作之后。填 `0` 从本步开始，`<<` 与上个动作同时开始，`<` 从上个动作结束时开始。

## 放映与排练

| 操作 | 快捷键 |
| --- | --- |
| 从头放映 / 从当前位置放映 | F5 / Shift+F5 |
| 离线 HTML 全屏 | 点「全屏放映」或按 F。放映中按 F 或用左下角的全屏按钮切换，退出全屏时保留当前步骤。 |
| 前进 / 倒放 | →、Space、PageDown / ←、PageUp |
| 滚轮下 / 上 | 前进 / 后退。Ctrl 加滚轮缩放指针下的画面，Alt 加滚轮调展开间距。 |
| 地图预览 / 前往 / 临时前往 | M / Enter / Shift+Enter。临时访问后按 Esc 返回。 |
| 聚焦或比较 | 单击栏头或按 Alt+1 至 4。按住 Shift 依次点两个栏头或底部编号进行比较。按 Esc 取消选择或恢复布局。 |
| 定位 | 多页输入页码或 `页.步` 再按 Enter。单页输入步号，0 是初始画面。G 打开总览。 |
| 暂停或继续 / 逐层返回 / 回主线 | K / Esc / Backspace |
| 分离或合拢空间层 / 环绕 / 视角复位 | X / Alt+方向键 / R |
| 锁定或释放关联高亮 / 撤回现场操作 | T / Ctrl+Z |
| 演讲者窗口 / 浮动备注 | S / N |
| 激光笔、画笔、荧光笔、橡皮擦、清屏 | L 或 Ctrl+左键、P、H、Shift+E、E |
| 黑屏 / 白屏 / 退出 | B / W / Esc |

桌面版有两块屏幕时会尝试把观众窗口送到第二块屏幕。演讲者窗口有下一步预览、备注和计时器。本次放映使用启动时的快照。已导出的 HTML 自带播放器。需要新控件时，请用 v0.2.1 或更新版本重新导出。打开方式受限时可用浏览器菜单进入全屏。打开演讲者窗口需要允许弹窗，防休眠能力取决于浏览器。用「文件 → 排练计时」记录停留时长，复查并应用后，放映时按 **A** 切换自动推进。需要由讲者决定的停驻点可以保持手动。

## 导出与分享

- 分享互动演示，选择单文件 HTML。**默认移除演讲备注。** 选择保留备注后，拿到文件的人都能读到它们。分发前检查文稿中的资源、标签和文字。
- 分享讲义，选择 PDF。可输出每页初态、终态或全部步骤。PNG 适合指定页、步骤、比较阶段或放大后的局部。批量 PNG 使用不同文件名，先预检页数、尺寸及告警。
- 分享可编辑源文件前，检查私有页、备注和媒体。字体可用性会影响排版，先检查缺字和替换预览，确认有权随稿分发后再嵌入字体。

桌面应用名为 DeziroSlides，命令行程序名为 `dzs`。双击文稿打开编辑器，终端直接运行 `dzs` 查看帮助。Windows 用户需运行一次新版安装程序，再打开新终端。安装程序将 `bin` 目录加入用户 PATH，升级时移除旧的命令行启动器。Linux 软件包将命令行安装到 `/usr/bin/dzs`。请使用安装包升级命令行程序。

`dzs --help` 列出全部命令，`dzs <命令> --help` 显示详细参数。运行 `dzs mcp --help` 查看 MCP 和 Codex 配置。运行 `dzs --skill-path` 可获取随程序分发的 `SKILL.md` 绝对路径，首次调用时会将技能与示例解压到当前用户的缓存目录。程序不会自动更改 MCP 客户端配置。

`dzs mcp` 默认通过标准输入输出独立工作。需要与人共享编辑器时使用 `dzs mcp --gui`。会话结束前用 `save_as` 将修改保存到授权目录。用 `dzs apply` 可从 Python 或 Node 生成一批命令，直接写入新文稿。

`dzs validate --full` 校验结构、引用和资源。要在构建时检查真实排版，运行 `dzs validate talk.dzs --layout --min-font-size 12pt --json`。检查失败会返回非零退出码。版式检查和 `export --headless` 需要 Chromium、Chrome 或 Edge，支持通过 `DZS_BROWSER` 指定可执行文件。[批处理与无头校验示例](docs/cli.md)

字号旁的单位按钮和设置中的「字号单位」可在 px 与 pt 之间切换，12 pt 对应 16 px。切换单位只改变编辑器显示与输入，不改变文稿排版。

放映时右键打开操作菜单，可以定位步骤、比较视图、调整空间层、使用批注或结束放映。地图中右键可选择「前往」或「临时前往」。已导出的离线 HTML 需重新导出才能使用新版菜单。

实验性 PPTX 导出会将每页最终画面保存为一张整页图片。选择「全部步骤」或传入 `--states all` 可按顺序展开步骤。PowerPoint 中无法单独编辑图片里的文字和图形，文件不含原生动画、交互或备注。

默认保护已有目标文件，显式覆盖单个导出文件可用 `--overwrite`。

```sh
dzs inspect geometry.dzs --json
dzs validate geometry.dzs --full
dzs export geometry.dzs short.html --route short
dzs export geometry.dzs handout.pdf --preflight
dzs export geometry.dzs handout.pdf
dzs export geometry.dzs talk.pptx --states all
dzs export explore.dzs comparison.png --pages 2 --stage motion --mode four --scale 2
mkdir output
dzs mcp geometry.dzs --output-dir output
```

[命令行、MCP 与独立预览](docs/mcp.md) · [演示编排指南](skills/deziro-assembly-animator/SKILL.md)

## 更新与开发

正式版可在启动时检查更新，支持手动安装与后台安装。后台安装可等到下次启动生效。更新器校验平台、版本、清单及更新包签名。内置来源包括 GitHub Releases 固定地址、独立 `updates` 分支和 jsDelivr。`DEZIROSLIDES_UPDATE_BASE` 可指定自有 HTTPS 镜像，检查更新无需 GitHub API 令牌。Linux 首次启动会尝试建立用户可写的运行副本。详见[构建、镜像与发布](docs/releasing.md)。

安装 Go 和 Node.js 22 后，在仓库根目录运行以下命令。

```sh
npm ci --prefix frontend
npm run build --prefix frontend
go run .
```

[DZS 1.0 文件格式与 Git 工作流](docs/dzs.md) · [v0.2.0 验收](docs/acceptance-v0.2.0.md) · [v0.1.1 验收](docs/acceptance-v0.1.1.md) · [项目格式 v2](schema/deziro-v2.schema.json) · [旧格式](schema/deziro.schema.json) · [v0.1.0 验收与性能记录](docs/verification.md) · [原始规格](spec.md)

## 许可

应用和离线播放器采用 [MITNC-1.0](LICENSE)（MIT + NO CLAUDE）。deziro-ui v0.8.1 使用其双许可中的 MITNC-1.0。发布包附有 [第三方许可声明](THIRD_PARTY_NOTICES.txt)，导出的 HTML 在 `deziroslides-player-licenses` 模板中保留相关声明。请自行管理文稿内容和所用素材的许可。

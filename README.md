# DeziroSlides

[![CI](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml/badge.svg)](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml) · [下载 v0.1.0](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.1.0) · [发行说明](docs/releases/v0.1.0.md) · [旧稿迁移](docs/migration.md) · [English](docs/en.md)

用 DeziroSlides 制作一场汇报。普通页放标题、配图、表格和公式，讲到重点时在同一页逐步展开。听众提问时，打开细节或并排比较几种情况，返回后从刚才的画面继续。收件人用浏览器就能断网放映。

![普通汇报示例第 4 页。表格与柱状图读取同一份数据，显示从 15 段到 16 段时误差降到 1 像素以内。](docs/report.png)

## 安装与试用

| 平台 | 下载 | 打开方式 |
| --- | --- | --- |
| Windows | [x64 安装程序](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.1.0/DeziroSlides-0.1.0-windows-amd64-setup.exe) · [ARM64 安装程序](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.1.0/DeziroSlides-0.1.0-windows-arm64-setup.exe) | 运行向导，随后从开始菜单启动。需要 WebView2 Runtime。 |
| Ubuntu 24.04 | [x64 Debian 包](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.1.0/DeziroSlides-0.1.0-linux-amd64.deb) · [ARM64 Debian 包](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.1.0/DeziroSlides-0.1.0-linux-arm64.deb) | 在下载目录执行 `sudo apt install ./DeziroSlides-0.1.0-linux-amd64.deb`。ARM64 设备把文件名中的 `amd64` 改成 `arm64`。 |
| 只看演示 | [五页普通汇报](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.1.0/DeziroSlides-report.html) · [互动与四栏对比](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.1.0/DeziroSlides-demo.html) | 下载 HTML，用 Edge、Chromium 或 Firefox 打开。 |

Windows 安装到当前用户目录 `%LOCALAPPDATA%\Programs\DeziroSlides`，可在系统「设置 → 应用」卸载。安装程序未加 Authenticode 签名，发布页提供 [SHA256SUMS](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.1.0/SHA256SUMS)。Ubuntu 可在应用菜单启动，或运行 `deziroslides`，卸载用 `sudo apt remove deziroslides`。卸载保留用户文稿。

**从 v0.0.2 升级**时先保存文稿。打开旧稿会在内存中升级，第一次保存会建议另存为 `原文件名-v2.deziro.json`。保留原件供旧版继续使用。[迁移说明](docs/migration.md)包含命令行示例和恢复方法。

## 从一张空白页开始

1. 启动后选「封面」，双击占位符输入题目。[全部版式](docs/layouts.png)包含目录、左右对比、方法流程、图表结论等 14 种版式和空白页。
2. 选中左侧页面，按 **Ctrl+M** 新建页，**Ctrl+D** 复制页。拖动缩略图排序，章节菜单能折叠或隐藏整章。在画布中，复制和删除作用于所选对象。编辑文字时保留文本快捷键。
3. 直接插入文字、图片、表格、图表和公式。可粘贴电子表格中的单元格，或让表格与图表共用数据。双击文字编辑，**Ctrl+Enter** 提交富文本，**Esc** 取消。空格拖动画布，滚轮缩放。选中对象后用方向键微调，按住 **Shift** 加大步长。用 **Ctrl+Shift+C / V** 复制和应用格式。
4. 在右侧调整页面、母版和文稿主题。换版式后检查「待安置」内容。调整画布尺寸前先预览，批量变更可一次撤销。底部输入 Markdown 演讲备注，按 **Ctrl+S** 保存项目。
5. 普通页可直接放映。需要演示变化时点「添加步骤」。当前页面保留为初始画面，时间轴和动画编辑范围随之展开。

[新建界面](docs/welcome.png) · [分步编辑](docs/editor.png) · [English / 液态玻璃](docs/liquid-glass.png)

在设置中切换简体中文、English、明暗模式及平白、液态玻璃、云母、亚克力外观。编辑器使用 MyGo 和 [deziro-ui v0.8.1](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.8.1/packages/ui-native)。平白与液态玻璃使用原生桌面配方，云母和亚克力使用应用配色与系统材质。透明效果不可用时保留实色背景。应用外观独立于文稿的主题与导出配色。

## 用内置示例练习

从「文件」选示例，可直接编辑并另存。下面的公开项目也可以独立下载。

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
| 前进 / 倒放 | →、Space、PageDown / ←、PageUp |
| 定位 | 多页输入页码或 `页.步` 再按 Enter。单页输入步号，0 是初始画面。G 打开总览。 |
| 暂停或继续 / 逐层返回 / 回主线 | K / Esc / Backspace |
| 分离或合拢空间层 / 环绕 / 视角复位 | X / Alt+方向键 / R |
| 锁定或释放关联高亮 / 撤回现场操作 | T / Ctrl+Z |
| 演讲者窗口 / 浮动备注 | S / N |
| 激光笔、画笔、荧光笔、清除 | L 或 Ctrl+左键、P、H、E |
| 黑屏 / 白屏 / 退出 | B / W / Esc |

桌面版有两块屏幕时会尝试把观众窗口送到第二块屏幕。演讲者窗口有下一步预览、备注和计时器。本次放映使用启动时的快照。离线网页需要允许弹窗才能打开演讲者窗口，防休眠能力取决于浏览器。用「文件 → 排练计时」记录停留时长，复查并应用后，放映时按 **A** 切换自动推进。需要由讲者决定的停驻点可以保持手动。

## 导出与分享

- 分享互动演示，选择单文件 HTML。**默认移除演讲备注。** 选择保留备注后，拿到文件的人都能读到它们。分发前检查文稿中的资源、标签和文字。
- 分享讲义，选择 PDF。可输出每页初态、终态或全部步骤。PNG 适合指定页、步骤、比较阶段或放大后的局部。批量 PNG 使用不同文件名，先预检页数、尺寸及告警。
- 分享给协作者，发送 `.deziro.json` 项目。项目包含可编辑内容和备注。字体可用性会影响排版，先检查缺字和替换预览，确认有权随稿分发后再嵌入字体。

在安装目录运行以下示例，Linux 使用 `deziroslides`。默认保护已有目标文件，显式覆盖单个导出文件可用 `--overwrite`。

```sh
DeziroSlides validate geometry.deziro.json
DeziroSlides export geometry.deziro.json short.html --route short
DeziroSlides export geometry.deziro.json handout.pdf --preflight
DeziroSlides export geometry.deziro.json handout.pdf
DeziroSlides export explore.deziro.json comparison.png --pages 2 --stage motion --mode four --scale 2
mkdir output
DeziroSlides --mcp geometry.deziro.json --output-dir output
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

[项目格式 v2](schema/deziro-v2.schema.json) · [旧格式](schema/deziro.schema.json) · [验收与性能记录](docs/verification.md) · [原始规格](spec.md)

## 许可

应用和离线播放器采用 [MITNC-1.0](LICENSE)（MIT + NO CLAUDE）。deziro-ui v0.8.1 使用其双许可中的 MITNC-1.0。发布包附有 [第三方许可声明](THIRD_PARTY_NOTICES.txt)，导出的 HTML 在 `deziroslides-player-licenses` 模板中保留相关声明。请自行管理文稿内容和所用素材的许可。

# DeziroSlides

[![CI](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml/badge.svg)](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml) · [下载 v0.0.2](https://github.com/qiyuanhuakai/deziroslides/releases/tag/v0.0.2) · [演示项目](examples/traversal.deziro.json) · [English](docs/en.md)

在同一张画布上分步讲解算法。拖动节点、连线、设置当前步骤的变化，放映时可随时倒退和跳转。编辑器使用 MyGo 原生窗口和 [deziro-ui v0.8.1](https://github.com/qiyuanhuakai/deziro-ui/tree/v0.8.1/packages/ui-native) 原生配方控件，画布、独立预览和单文件 HTML 复用同一个渲染器。

![编辑器显示广度优先遍历的第 1 步，选中节点 B，右侧可修改位置和样式](docs/editor.png)

## 开始使用

| 平台 | 安装包 | 安装方法 |
| --- | --- | --- |
| Windows | [x64](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-0.0.2-windows-amd64-setup.exe) · [ARM64](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-0.0.2-windows-arm64-setup.exe) | 运行安装向导，在开始菜单打开 DeziroSlides。需要 WebView2 Runtime。 |
| Ubuntu 24.04 | [x64](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-0.0.2-linux-amd64.deb) · [ARM64](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-0.0.2-linux-arm64.deb) | 在下载目录运行 `sudo apt install ./DeziroSlides-0.0.2-linux-amd64.deb`，ARM64 设备将文件名中的 `amd64` 换成 `arm64`。 |
| 仅放映 | [离线 HTML 示例](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/DeziroSlides-demo.html) | 下载后在 Edge、Chrome 或 Firefox 打开。无需安装编辑器。 |

Windows 默认安装在当前用户的 `%LOCALAPPDATA%\Programs\DeziroSlides`，在「设置 → 应用」中卸载。Linux 可在应用菜单启动，或运行 `deziroslides`，用 `sudo apt remove deziroslides` 卸载。Windows 安装包没有 Authenticode 签名，发布页提供 `SHA256SUMS` 供校验。

从 v0.0.1 迁移时，请先保存并退出旧版，再运行安装包。旧副本的应用内更新只替换原目录的程序文件，系统快捷方式和卸载入口由安装包创建。

1. 启动后打开内置的广度优先遍历示例。点时间轴卡片查看各步，或从「文件」新建空白演示。
2. 用「文本」「形状」插入图元。按住 Shift 多选两个图元，再点「连线」。空格拖动画布，滚轮缩放，双击图元编辑文字。富文本用 Ctrl+Enter 提交，Esc 取消。支持 `$...$` 和 `$$...$$` 公式。
3. 点「添加步骤」，选择「从本步」让修改延续到后续步骤，或选「仅本步」让修改在下一步恢复。「全局」修改图元首次出现时的定义。拖动、缩放会锁定自动布局，可在「属性」中解锁。
4. 在「动画」中调整动效、持续时间和缓动。起点留空表示接在当前时间轴末尾，填 `0` 从本步开头并行播放，`<<` 跟随上个操作的起点，`<` 跟随上个操作的终点。试播后可以随时撤销。
5. 在下方输入 Markdown 演讲备注，用 Ctrl+S 保存为 `.deziro.json`。选择「导出离线网页」得到可断网放映的单文件。默认剥离备注，需携带时可在设置中关闭「剥离演讲备注」。含备注的文件会把备注交给所有收件人。

右上角的设置可切换简体中文、English 和深色模式。初次启动使用[平白](docs/editor.png)，也可换成[液态玻璃](docs/liquid-glass.png)、云母或亚克力。平白和液态玻璃通过 deziro-ui 的桌面配方设置控件样式、窗口材质与模糊，云母和亚克力使用应用配色与 MyGo 系统材质。画布工具条与原生控件同步切换，幻灯片内容不受影响。系统不支持原生背景效果时保留主题色。

## 放映操作

| 操作 | 快捷键 |
| --- | --- |
| 从头放映 / 从当前步放映 | F5 / Shift+F5 |
| 前进 / 倒放 | →、Space、PageDown / ←、PageUp |
| 指定步骤 / 缩略图总览 | 数字 + Enter，0 为初始画面 / G |
| 演讲者窗口 / 浮动备注 | S / N |
| 激光笔、画笔、荧光笔、清除 | L 或 Ctrl+左键、P、H、E |
| 黑屏、白屏、复位视角、退出 | B、W、R、Esc |

有两块屏幕时，原生版会将观众窗口放在第二块屏幕。演讲者窗口显示当前画面、下一步、备注和计时器。放映期间修改项目不会改变已经启动的放映。离线文件请允许弹窗以启用演讲者视图，弹窗被拦截时可用 N 查看备注。本地 HTML 的防休眠能力受浏览器限制。

## 应用更新

正式版启动时自动检查，工具栏出现版本按钮后可在设置里安装并重启。也可启用「后台安装，下次启动生效」。编辑期间后台安装不强制重启。Linux 首次启动时会在 `${XDG_DATA_HOME:-$HOME/.local/share}/deziroslides/runtime` 建立用户可写的运行副本，后续更新无需管理员权限。卸载系统包时保留用户目录。

更新清单来自 GitHub Release 的固定下载地址，失败后尝试 `updates` 分支和 jsDelivr。还可将 `DEZIROSLIDES_UPDATE_BASE` 设为自有 HTTPS 镜像根目录，放置原版 `update-<系统>-<架构>.json` 和对应的 `.update` 文件。客户端依次核验平台、版本、元数据签名与下载包签名，整个过程无需 GitHub API 令牌。镜像不能自行改写清单。详见[构建与发布](docs/releasing.md)。

## 命令行与 MCP

以下命令使用 Windows 安装目录下的程序名。在 Linux 上将 `DeziroSlides` 换成 `deziroslides`。

```sh
DeziroSlides --version
DeziroSlides validate diagram.deziro.json
DeziroSlides export diagram.deziro.json show.html
DeziroSlides export diagram.deziro.json with-notes.html --notes
DeziroSlides --check-feed
DeziroSlides --mcp diagram.deziro.json
```

在 MCP 客户端中指定可执行文件的绝对路径，将 `--mcp` 和可选的项目路径作为参数。stdio 会话打开可见的编辑器，所有修改与用户共享同一份文档。使用 `get_document` 获取版本，`validate_commands` 预检，`mutate_scene` 批量提交。发生冲突时重新读取版本。一次提交可用一次 Ctrl+Z 撤销。仅让可信的本地客户端访问项目。独立预览和调试截图见[配套 Skill](skills/deziro-assembly-animator/SKILL.md)。

## 开发

需要 Go 1.27.5 和 Node.js 22。在仓库根目录执行以下命令，先生成嵌入资源，再运行 Go 程序。

```sh
npm ci --prefix frontend
npm run build --prefix frontend
go run .
```

- [技术规格](spec.md) · [项目 Schema](schema/deziro.schema.json) · [测试与测量记录](docs/verification.md)
- [构建、CI 和版本发布](docs/releasing.md) · [第三方声明](THIRD_PARTY_NOTICES.txt)

## 许可

DeziroSlides 应用及随附的离线播放器采用 [MITNC-1.0](LICENSE)（MIT + NO CLAUDE）。第 2 条列出了对 Anthropic 及相关方的限制。deziro-ui v0.8.1 的原生控件、平白和液态玻璃提供 MITNC-1.0 与 GPL-3.0-only 双许可，本项目选择 MITNC-1.0。其他依赖见[第三方许可声明](THIRD_PARTY_NOTICES.txt)。发布包附有许可文件，导出的 HTML 也在 `deziroslides-player-licenses` 模板中保留播放器和第三方声明。演示文稿中由你创作的内容归你管理。

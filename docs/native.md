# 原生桌面与右键菜单验证

本页记录原生桌面实现与本地验证方法。构建步骤见[构建与发布](releasing.md)，文件交付的差异见[放映与导出](delivery.md)。

## 运行边界

| 入口 | 实际实现 |
| --- | --- |
| 编辑器、幻灯片缩略图、演示预览 | MyGo 画布、富文本控件和 Deziro UI 配方 |
| 观众、演讲者 | 两个原生窗口，共享放映状态，备注保留在演讲者侧 |
| 命令行与 MCP | 默认在内存中通过 MyGo 绘制。`--full` 只检查文件结构、引用与媒体 |
| 动画、导航、布局 | Go 播放核心按文稿时间取样。各会话独立管理交互事件与缓存 |
| 独立 HTML | [同一 Go 核心编译为 WebAssembly](player.md)，由浏览器离线绘制。指定网页渲染或试播导出的 HTML 时，程序可调用独立的 Chromium、Chrome 或 Edge |

桌面端原有的编辑区、观众窗口的两条路径、演讲者窗口、隐藏预览和静态输出共六处内嵌浏览器入口均已移除。[构建脚本](../scripts/build.mjs) 对 GUI 与 CLI 分别检查目标平台的 Go 依赖，发现 WebView、goja、MoeJS 或缺少 Go 播放核心就停止构建。构建时保留 `mygo_nowebview` 标签，避免引入框架可选的浏览器组件。

Linux 的离屏绘制需要 Pango、Cairo 和系统字体。原生版式检查、预览、导出会先试画一组字形。若返回 `TEXT_RENDERER_UNAVAILABLE`，请补齐系统文字库与字体并重启进程。试画通过后，仍需检查当前文稿所用的具体字体。原生 PDF 以页面位图保留外观，附加可搜索文本。需要核对浏览器的断行、复杂矢量图或动画细节时，请另外验证离线 HTML。

## 主题与更新通道

从 v0.5.0-rc.3 起，应用使用 Deziro UI v0.10.5 的五套 MITNC 原生主题。可在设置中预览同一主题的浅色和深色。液态玻璃的面板高光跟随指针，系统开启减少动态效果时保持静止。无法合成窗口背景时回退到不透明底色。主题只作用于界面和播放器控件。

![澄湾浅色主题与更新设置，图中已手动开启后台安装](settings-zh.png)

在「软件更新」中选择稳定版或预览版。后台安装默认关闭。选中预览版并开启启动检查后，应用会比较签名候选版和正式版。详见[更新源](releasing.md#更新源)。

## 右键菜单检查表

建议用[示例文稿](../examples/dzs/geometry.dzs)，分别选择简体中文和英语，并在不改变主题的情况下切换语言。

| 检查位置 | 预期行为 |
| --- | --- |
| 画布空白、文字、图形、页面缩略图和章节 | 按对象提供操作。子菜单悬停展开，在窗口边缘仍可点击 |
| 富文本标题 | 双击后原字不重叠。右键可剪切、复制、粘贴、全选和设置格式。对局部取消加粗后保存重开，其他文字保留原格式 |
| 只读文本、搜索框、多行备注、对话框 | 复制与全选使用当前界面语言，只读区域禁用或隐藏修改操作 |
| 观众窗口、放映工具条、阶段选择器、演讲者预览 | 菜单使用应用主题。打开菜单期间工具条保持可见。选取操作不会额外翻页 |
| 独立 HTML 阅读、放映、地图、搜索和演讲者窗口 | 普通右键使用文稿的菜单与语言。可选中文本的复制操作保留原选区 |

系统文件选择器、输入法候选窗、窗口系统菜单及浏览器自身界面由对应的平台控制。旧 HTML 已嵌入旧版播放器，需要重新导出才能使用新的菜单。

## 回归测试

在仓库根目录安装前端依赖、生成内嵌资源后运行。测试窗口主动声明系统菜单可用，并检查应用仍呈现自己的菜单。`TestInstalledHeadless` 会停用图形会话并指定不存在的浏览器，另测批处理回滚和新生成的预览。

```sh
npm ci --prefix frontend
npm run build --prefix frontend
go test -tags mygo_nowebview ./... -count=1
go test -tags mygo_nowebview ./internal/app ./internal/ui -run 'Menu|Popover|Inline|EditingIME|ContextHover' -count=1
go build -tags mygo_nowebview,mygo_noinspector,dzscli -o .tmp/dzs-test.exe .
$env:DZS_TEST_CLI = (Resolve-Path .tmp/dzs-test.exe).Path
go test -count=1 ./internal/integration
```

本轮在 Windows 11 x64 和同机 WSL 2 的 Ubuntu 24.04 x64 上执行。Linux 桌面使用 Xvfb，另用无显示会话验证命令行和 MCP。浏览器测试覆盖 Edge、Chromium、Firefox。Windows 与 Linux 的 x64、ARM64 安装包均做了本地构建。Linux ARM64 使用 QEMU 验证了命令行、预览和缺库报错，未在 ARM64 真机上测试桌面。

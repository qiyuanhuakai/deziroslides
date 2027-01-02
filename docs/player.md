# Go 播放核心与离线播放器

[主页](../README.md) · [放映与导出](delivery.md) · [Go API](../player/player.go) · [构建](releasing.md)

## 播放配置

v0.5.0 支持[放映时按输入重新计算](playback-controls.md)。普通文稿使用 Standard，随稿附上已审阅控件的文稿可以使用独立的计算 Worker。使用标有同一版本的桌面端和通用播放器。如需打开使用紧凑存储或交互脚本的文稿，请下载 v0.5.0 或更高版本。

## 离线试放

可直接下载 [DeziroSlides.html](https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.5.0/DeziroSlides.html)，也可以用 go.mod 指定的 Go 工具链和 Node.js 22 在仓库根目录构建。

```sh
npm ci --prefix frontend
npm run build --prefix frontend
```

双击下载的文件或构建生成的 `build/player/DeziroSlides.html`，点击选择文件，或将文稿拖入页面。支持 `.dzs`、`.dzss`、`.dzst` 与资源齐全的 `.deziro.json`。浏览器在本机读取用户选择的文件，按公开播放路线放映。单个输入最多 128 MiB，解压后的结构、图片和媒体另有资源上限。含外部资源的 Git 源树需要先在桌面端打包。要换稿，刷新页面后重新选择文件。

分发给听众时，可用 `dzs export talk.dzs talk.html`。单文件包含文稿、播放器、数学字体和播放所需的 WASM。导出时已经生成播放计划，因此文件里省去了通用播放器使用的归档读取和文稿编译代码。按 F 进入全屏，方向键切换步骤，按 S 打开演讲者窗口。演讲者窗口需要浏览器允许弹窗。普通导出默认剔除备注，通用播放器也只传递公开播放计划。

放映时将鼠标移到底边，或在触屏上轻点底边，唤出与桌面版布局一致的控制栏。点页码可定位，图钉可固定或恢复自动隐藏。点击「更多」或右键打开放映菜单，窄屏上收起的工具也能在这里找到。单独打开的播放器按系统深浅色选择平白主题，导出的 HTML 使用导出时选定的界面主题。已导出的 HTML 要重新导出才能用上新控件。

请使用支持 WebAssembly、DecompressionStream 和 MathML 的现代浏览器。两个 HTML 入口都能从 `file://` 打开。禁用 WASM 时会显示启动错误。

## 嵌入 Go 应用

`player` 只需要 Go 依赖。下面的函数接收内存中的文稿，进入第一步并向前播放 400 毫秒。若提前到达步骤边界，宿主会收到边界帧。

```go
package demo

import "github.com/qiyuanhuakai/deziroslides/player"

func FirstFrame(data []byte) (*player.Frame, error) {
    p, err := player.Open(data)
    if err != nil {
        return nil, err
    }
    if p.Steps() > 0 {
        if err := p.Next(); err != nil {
            return nil, err
        }
        if err := p.Advance(400); err != nil {
            return nil, err
        }
    }
    return p.Evaluate()
}
```

- 用 `OpenRoute` 选择命名路线。每个 `Player` 拥有独立的时钟、操作历史和仿真检查点。请串行调用同一实例，把返回的帧视为只读数据。
- `Position` 返回当前场景、步骤、毫秒数和播放方向。`Next`、`Previous`、`Jump` 与放映控件使用相同的导航规则，索引 0 是初始画面。`Advance` 由宿主提供经过的毫秒数。
- `Event` 接收声明式交互。`SetParameter` 接收控件 ID 或绑定的变量 ID，执行控件约束和事件动作。`Seek` 在当前步骤内暂停定位并保留已记录的输入。`Sample` 使用默认输入独立取样，不移动当前光标。
- `Evaluate` 返回排好绘制顺序的 `Nodes` 以及独立求值的 `Panes`。`Frame.Particles` 可以将粒子和尾迹分批交给绘制后端。处理 `spawnFrom` 时，按 `Node.Origin` 的初始投影测量源文字，使用 `Node.Spawn["key"]` 与测出的中心坐标调用 `EvaluateWithText`。未测量或范围失效时使用源对象中心。
- `CompileSVG` 接收源 SVG 的字节、目标 SVG 的字节和动作配置。描边时目标传 `nil`。按两份资源和显式配对配置缓存返回的图层。用 `layer.At(t)` 获取配色，用 `loop.At(i, t)` 读取归一化顶点，同一图层的环共同填充。返回 `nil` 时保留完整原图，变形时用两张原图交叉淡入淡出，避免丢失文字、蒙版或渐变。
- `PlanJSON` 输出可供绘制端使用的公开计划。请保留原文稿用于后续编辑。

## 时间语义及 RC.3 兼容性

**未来输入不得改变过去的画面。** 仿真把输入按时间排序，在生效的固定时间步合并同一属性的多次写入，忽略未改变数值的写入。修改历史只使受影响时刻之后的检查点失效。两个时间步之间的显示采样不会写回积分状态。

匀加速粒子在每段无阻力、无扰动的区间内使用解析解，参数改变时继承位置和速度。存在阻力或扰动时使用文稿指定的欧拉法或 RK4，弹簧和流场也保留各自的积分器。输入在达到事件时间的首个仿真步生效。算法不改写文稿中的积分器字段、事件或原始参数。

RC.3 在事件表非空时会从起点重算整段数值积分。对受此问题影响的旧稿，新版有意修正历史轨迹，可能改变旧版含事件粒子的像素位置。以[回归文稿](../internal/engine/testdata/particle.deziro.json)为例，初始速度为零，加速度为 1,000 px/s²。在 1,000 ms 改为 2,000 px/s² 后，回到 400 ms 仍为 80 px，轨迹、图线和读数保持不变。继续至 1,400 ms 是 1,060 px。若在 1,000 ms 再次输入初始值，1,400 ms 的位移仍为 980 px。

`Seek` 的时间相对于当前步骤，仿真输入记录在场景时间轴上。例如同一场景的三步分别播放 400、600 和 400 ms，第二步结束时调整参数，事件就发生在 1,000 ms。倒放至第一步时，读数、轨迹、曲线和滑块都会恢复到 400 ms 的状态。再次前进时会重放该事件。在较早的位置重新操作同一个控件会替换该控件从此时起的现场输入，其他控件保留各自的历史。

## 平台分工

| 组件 | 职责 |
| --- | --- |
| [内部引擎](../internal/engine) | 时间轴、约束、表达式、相机和图形投影、布局、转场、路线、交互、仿真及绘制指令 |
| [SVG 变形](../internal/engine/vector) | 提取轮廓、匹配子路径、统一方向和起点、识别需要淡入淡出的图层 |
| [原生舞台](../internal/stage) | MyGo 字形测量与绘制、媒体、画布、命中测试和可复用的帧数据 |
| [共享采样](../internal/pose) | 原生和浏览器共用对象变换、轨道、颜色和页面过渡采样。复杂样式、媒体及交互可回退至完整帧 |
| [WASM 入口](../cmd/dzs-player-wasm) 与 [传输层](../internal/webplayer) | 文稿或播放计划加载、会话隔离、绘制数据与粒子缓冲区传输 |
| [浏览器](../frontend/engine) | DOM、SVG、Canvas、WebGL、字体、媒体与输入适配 |
| [公式](../internal/formula) | 两端共用的 TeX 和 Typst 数学表达式解析，输出 MathML |

浏览器和原生宿主可以有不同的字形、换行、图像解码和特效采样。自动布局保留 `dagre`、`force` 接口名，重新执行时使用 Go 的分层或力导向算法，结果可能与旧版建议不同。已保存的对象坐标保持原样。

密集动画在 Go 端只编译活动步骤。浏览器确认已加载的画笔表后，后续帧只传递绘制数据和变更的颜色。文本仍由 DOM 排版，按原始图层顺序穿插绘制。投影、实时交互或画布不可用时，在同一时刻回到完整帧。暂停时可预备紧邻的页面过渡与下一步。跳转不依赖预备结果。

网页只在播放、交互或收到更新时请求绘制，静止时不持续轮询。独立播放器和导出的 HTML 共用以下绘制策略。

- 普通矢量对象使用 Canvas 2D。高分辨率下的连续折线或绘制持续耗时较高的密集路径，可用一个 SVG 保持顶点、变换和图层顺序。
- 在有硬件加速的大画面上，播放器可在停驻时用当前步骤的 Go 采样器估计轮廓范围，预分配一张 WebGL 2 画布。绘制前仍检查当前帧的全部顶点。半透明折线在自身交叉处只混合一次，各条线按文稿顺序叠加。带填充的轮廓使用非零环绕规则。不同后端的抗锯齿边缘会略有差异。
- 自动模式跳过已知的软件 WebGL 实现。兼容模式关闭这条加速路径。缺少空闲准备时间、绘制超出支持范围或上下文丢失时，播放器会用 SVG、Canvas 或常规帧绘制当前时刻。没有跳步或降低动画采样精度。换页、切换视图或退出会释放不再使用的画布。

在仓库根目录运行 `npm run build --prefix frontend` 同步构建导出模板和独立播放器。运行 `npm run player:check --prefix frontend` 可核对共享 Go 依赖、前端源码及生成文件。`node scripts/build.mjs` 在打包前自动刷新不匹配的产物。直接使用 `go build` 时请先构建前端。已分发的离线 HTML 固定嵌入导出时的核心，更新播放器后要重新导出才能受益。

[构建目标](../scripts/wasm-targets.mjs)统一定义通用播放器、导出播放器和计算 Worker。检查会分别读取三个目标在实际编译标签下的依赖和嵌入文件，核对两个播放器是否包含同一组核心包。两个 HTML 的 `<meta name="deziroslides-player">` 都会记录应用版本和同一个源码摘要前缀。在浏览器控制台运行 `document.querySelector('meta[name="deziroslides-player"]')?.content` 可以对照。CLI 导出结果的 `delivery.playerSource` 也会给出这一标识。`delivery.playerBuild` 标识具体的导出模板，Standard 和 Interactive 的值会不同。通用版负责读取源文件，导出版读取编译后的计划，因此两份 WASM 的字节摘要不同。

`scripts/wasm.mjs` 使用同一 Go 工具链的 `wasm_exec.js`，将模块压缩后嵌入页面。浏览器用上一帧的序号确认绘制状态。位置、透明度、层级等数值变化可批量传输，显示或隐藏个别对象时按 ID 复用其余几何数据。错过一帧、切换场景或文稿对象顺序改变时，核心会按需返回完整数据。旧脚本求值器只用作测试对照。生产构建会拒绝打入旧引擎或测试模块。

## 回归检查

```sh
go test ./player ./internal/engine/... ./internal/webplayer
go test -tags mygo_nowebview ./...
npm test --prefix frontend
```

[CI](../.github/workflows/ci.yml) 在 Linux 上将 `player`、`internal/engine`、`internal/engine/vector` 的同一套 Go 测试再编译成 WASM，用 Node 运行。这样会同时检查两种目标下的事件边界、同值输入、检查点回放和 SVG 孔洞。

运行浏览器测试前先完成上面的前端构建。在仓库根目录执行 `go build -tags mygo_nowebview,mygo_noinspector,dzscli -o .tmp/dev .`，Windows 请将输出名设为 `.tmp/dev.exe`。也可以用 `SLIDES_BIN` 指定已构建的 CLI。进入 `frontend` 目录后执行以下命令。

```sh
npx playwright install chromium
npx playwright test --project=chromium tests/wasm.spec.ts
```

[跨引擎对照](../frontend/tests/shared-core.test.ts)检查公开示例的对象顺序、内容、几何和多视图时间。[浏览器回归](../frontend/tests/wasm.spec.ts)检查真实文件、断网、演讲者同步和反向播放。[仿真测试](../internal/engine/dynamics_test.go)以解析值和历史不变性为准。[Go 播放接口测试](../player/player_test.go)在原生和 WASM 目标上都包含跨步骤回放。

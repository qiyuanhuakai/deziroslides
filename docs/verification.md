# v0.0.2 验证记录

## 检查范围

- [外观测试](../internal/ui/appearance_test.go)逐项比较 deziro-ui v0.8.1 平白、液态玻璃的明暗配色、桌面圆角和窗口模糊参数。保持设置窗口打开并切换外观，检查未提交的演讲备注。Windows 和 Linux 原生测试在选中图元时切换四套外观及深浅模式，核对画布、当前步和选区。
- [Go 编译器](../internal/store/compiler_test.go)和[前端时间轴](../frontend/tests/plan.test.ts)读取相同的 [18 个契约用例](../schema/conformance-tests/steps.json)。Go 负责校验和编译绝对时间轨道，两个播放器共用 TypeScript 求值器。成功用例比较完整持久态、显示态、时长和给定中间值，错误用例检查拒绝原因。[导出一致性测试](../frontend/tests/conformance.spec.ts)对全部用例调用应用程序，核对导出的时间轴、顺播、跳转和倒放后的画面元素以及错误用例的退出状态。
- [文件和编辑](../internal/store/edit_test.go)覆盖保存、重载、扩展字段、引用错误回滚、延迟入场和更换翻面轴。[第 50 步测试](../internal/presenter/replay_test.go)在同一步删除图元、更换父组并运镜，反复换向和还原 100 次。
- [原生控件](../internal/ui/chrome_test.go)测试四套外观与两种语言。[主窗口测试](../main_test.go)验证焦点仍在备注内时保存、20 步 MCP 操作一次 Ctrl+Z 撤销。[MCP 测试](../internal/mcp/server_test.go)验证批量失败零写入、版本冲突和布局锁。
- [真实窗口](../smoke.go)测试在 Windows WebView2 和 Ubuntu 24.04 WebKitGTK 6.0 运行。双窗口在后台启动，验证两个方向的控制、黑屏和演讲者重连。[独立预览测试](../scripts/mcp-smoke.mjs)检查截图、临时文件回收、主编辑器停驻位置和布局算法。
- [浏览器测试](../frontend/tests/offline.spec.ts)直接打开断网的 `file:///` 文件。验证弹窗、批注、倒放、跳转、备注剥离、恶意标记净化和无外部网络请求。使用模拟时钟连续执行 100 轮前进和倒放，逐一比较初始和最终的 DOM 位置、样式、文字与 SVG 路径。
- [更新测试](../internal/updates/feed_test.go)模拟清单请求限流、内容被修改、跨平台清单和非 HTTPS 地址。发布前再从公钥复核四平台签名包。

- [Windows](../packaging/test-windows.ps1) 和 [Linux](../packaging/test-linux.sh) 安装测试在 x64 和 ARM64 执行器上检查程序哈希、版本、快捷方式或桌面入口、覆盖升级、离线导出及卸载。卸载保留用户的项目文件。Linux 还检查只读环境回退以及应用内更新版本高于已安装系统包时的行为。
- 原生和离线测试都检查演讲者窗口「下一步」画面的四条边，确保预览处于可见区域。

## v0.0.1 性能测量

本机为 Intel Core Ultra 9 275HX，Intel Graphics 核显，64 GB 内存，240 Hz 屏幕。使用 Edge 160 无头窗口，ANGLE Direct3D 11，1920 × 1080 CSS 像素，deviceScaleFactor = 1。该机器不同于规格的 Iris Xe / Radeon 680M 和 16 GB 组合。以下结果只代表本机浏览器采样。

[压力脚本](../frontend/tests/benchmark.mjs)生成 100 步，每步 800 ms。80 个文本、60 个形状和 60 条边，每步移动 20 个节点、翻转另外 10 个并同时运镜。预热一轮后连续测三轮。只统计 requestAnimationFrame 中播放器时间轴上实际变化的绘制位置，以累计动画时间计算。按 `(37 × i) mod 100 + 1` 遍历跳转，等待两个绘制回调并核对目标文本。

| 轮次 | 有效帧 | 动画时间 | 平均 FPS | 最慢跳转 |
| --- | ---: | ---: | ---: | ---: |
| 预热 | 18,963 | 80.416 s | 235.81 | 14.8 ms |
| 1 | 18,887 | 80.448 s | 234.77 | 9.1 ms |
| 2 | 18,959 | 80.427 s | 235.73 | 12.1 ms |
| 3 | 18,114 | 80.518 s | 224.97 | 16.2 ms |

## v0.0.1 双窗口采样

对同一台机器上的两个窗口并发读取当前帧时间轴位置，记录运动期间的位置差。原生测试显式广播状态，避免后台窗口的动画回调被系统限频。离线版用实际独立弹窗，在断网下通过 postMessage 同步。

| 环境 | 运动中采样数 | 本次最大差值 |
| --- | ---: | ---: |
| Windows 原生窗口（平白） | 10 | 0.15 ms |
| Ubuntu / Xvfb 原生窗口 | 10 | 0.25 ms |
| 离线 Chromium | 12 | 22.05 ms |
| 离线 Firefox | 7 | 18.50 ms |
| 离线 Edge | 11 | 21.30 ms |

这些是软件时间轴采样。尚未在两台物理显示设备上测量面板或投影仪的端到端延迟。这些历史样本中的 Linux 使用虚拟显示器。ARM64 安装测试不包含硬件图形性能测量。

## 复测

```sh
npm ci --prefix frontend
npm run build --prefix frontend
go vet ./...
go test ./...
go test -race ./internal/...
npm test --prefix frontend
mkdir -p .tmp
go build -trimpath -tags e2e -o .tmp/dev .
SLIDES_SMOKE=.tmp .tmp/dev
node scripts/mcp-smoke.mjs .tmp/dev
cd frontend
npx playwright install chromium firefox
npx playwright test --project=chromium --project=firefox
node tests/benchmark.mjs ../.tmp/dev
```

上述为 Linux shell 示例，需有图形会话。Windows 生成 `.tmp/dev.exe`，使用 PowerShell 设置对应环境变量。在安装 Edge 的环境下可用 `--project=edge` 和 `BENCH_BROWSER=msedge`。设置 `SLIDES_TIMING=1` 可对离线窗口应用 50 ms 断言。不同负载和后台节流可能改变结果。

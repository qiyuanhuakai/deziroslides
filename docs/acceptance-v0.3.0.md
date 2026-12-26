# DeziroSlides v0.3.0 验收记录

本页记录发布前本地实测。对应提交、安装包和升级测试见 [CI](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml) 与 [Release](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/release.yml)。[交付能力与限制](delivery.md) · [构建和校验](releasing.md)

## 环境

- Windows 11 家庭版 Insider Preview，内部版本 29728，x64。Intel Core Ultra 9 275HX，64 GB 内存。机器配有 Intel Graphics 和 NVIDIA GeForce RTX 5080 Laptop GPU。本页的软件绘制测试未用独显性能作为基线。
- 同机 Ubuntu 24.04，WSL 2，x64。用 Xvfb 和 WebKitGTK 运行桌面测试，虚拟显示器没有可用的 Vulkan 设备。本机未实测 ARM64 硬件。
- Go 1.27.5、Node.js 22、MyGo 1.0.0-beta.11。Windows 文件检查使用 Open XML SDK 3.5.1、LibreOffice 26.8.4.1 和 FFmpeg 7.1.3。

## 创作、保存与协作

| 用例 | 结果 |
| --- | --- |
| 中英文内置文稿 | 流程、对比、曲线、多视图、相机、总结共 12 份。逐份生成 PNG 并检查停驻画面。全部通过。放大特写中的有意裁切在报告中单列，多视图使用 Web 兼容后端 |
| 桌面操作 | Windows 和 Ubuntu 运行原生应用。验证插入组件、成员变化、对照提案、部分接受、恢复原稿、预览时的输入和选区保护 |
| 无窗口 CLI 与 MCP | 两个平台完成 2,000 项批量修改、失败回滚、局部预检、隔离预览、请求重试、撤销和工作副本另存。按公开示例起草、另拟精简路线并在并发编辑后保留作者更改 |
| 文稿兼容性 | 独立 Python 解码器检查 7 个公开样本、ZIP64、可选扩展与损坏样本。Git 源树按访问片段保存录制，独立 JSON、Git 与 DZS 往返检查身份、资源、增量回写和外部冲突 |
| 权限与隐私 | 验证手动编辑与显式锁定分离、过期提案、依赖、三方冲突和作者批准。检查录音、提案、备注、未知创作扩展和未使用变量的交付边界 |

## 放映、录制与导出

- Windows 和 Ubuntu 的桌面冒烟测试实际打开 MyGo 观众舞台与演讲者窗口。核对屏幕绘制、菜单交互、切换后端、步骤和会话恢复。虚拟屏幕测试不覆盖真实投影仪热插拔。
- Playwright 在 Chromium、Firefox 和 Edge 合计 186 项通过。包括单文件与整体移动后的文件夹、阅读和放映定位、屏蔽网络、全屏被拒、双窗口、触屏控件和拖动编辑。前端单元测试 62 项通过。Go 测试、静态检查和 Linux 并发检测通过。
- 软件渲染快速测试使用 1600 × 900、设备像素比 1。2,000 个粒子使用 Canvas，六次抽测的平均帧率在 54.69 至 56.78 fps 之间。200 条 SVG 曲线为 59.92 至 60.06 fps。第 20 次释放后活动实例为 0。数值只反映这组浏览器样本。
- 录制验证暂停、继续、回放、重录和保存。Windows 使用合成音频检查拒绝授权、输入电平、断开与静音续录，以及 AAC 音轨。未调用真实麦克风。验证默认无声输出和显式选择旁白。
- 导出 1080p、30 fps 的流程示例。四个停驻点各停留 1,500 ms，动画合计 840 ms，预检与实际编码均为 206 帧。另检查 4K、60 fps 短片、透明 PNG 序列、连续帧编号及取消后保留目标文件。
- 用 Office 2021 规则检查 10 个 PPTX 样本共 29 页，Open XML SDK 未报告结构错误。LibreOffice 实际打开并转出 PDF，检查页数及文本提取。嵌入视频样本含 2 个 332 × 110 的 H.264 片段，每段 9 帧。未在 Microsoft PowerPoint 实机验证断行、Morph、媒体播放或兼容性。

## 复核入口

```sh
go vet ./...
go test -count=1 ./...
npm test --prefix frontend
node scripts/headless.mjs .tmp/dzs
node scripts/mcp-authoring.mjs .tmp/dzs
node scripts/mcp-workflows.mjs .tmp/dzs
python3 scripts/dzs-interop.py .tmp/dzs
python3 scripts/dzs-delivery.py .tmp/dzs --video
```

先按[构建说明](releasing.md)安装依赖并生成前端资源。在仓库根目录创建 `.tmp` 后用 `go build -tags dzscli -o .tmp/dzs .` 构建测试命令。Windows 文件名加 `.exe`。独立解码测试需要 Python msgpack，视频测试需要 FFmpeg、libx264 和 ffprobe。完整的跨平台步骤见 [CI 配置](../.github/workflows/ci.yml)。

视觉诊断按指定视口、后端和采样时刻检查。仍需人工复核语义、实际投影可读性、未采样画面，以及接收设备的字体与解码能力。

# DeziroSlides v0.1.0 验收记录

功能基线为 [680a81a](https://github.com/qiyuanhuakai/deziroslides/commit/680a81a935882154fa2e7b689726f8e40bae5175)。[主分支 CI](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50655434991) 的 7 个任务全部通过。版本标签会重新执行相同的检查。最终签名包的回下载记录见 [Release 工作流](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/release.yml)。本报告只计已完成的测量。

## 平台与实际覆盖

| 平台 | 安装与升级 | 桌面操作与静态交付 | 断网浏览器 |
| --- | --- | --- | --- |
| Windows x64 | [通过](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50655434991/job/156306971702) | [WebView2、MCP、PDF、PNG 通过](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50655434991/job/156306184870) | Edge 24 项通过 |
| Ubuntu 24.04 x64 | [通过](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50655434991/job/156306971721) | [WebKitGTK 6、MCP、PDF、PNG 通过](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50655434991/job/156306184852) | Chromium、Firefox 共 48 项通过 |
| Windows 11 ARM64 | [通过](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50655434991/job/156306971672) | 正式程序启动、MCP 读取旧稿、HTML 导出通过。完整编辑与 PDF、PNG 回归未测。 | 未测 |
| Ubuntu 24.04 ARM64 | [通过](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50655434991/job/156306971694) | 正式程序启动、MCP 读取旧稿、HTML 导出通过。完整编辑与 PDF、PNG 回归未测。 | 未测 |

四台托管执行器分别下载对应架构的 v0.0.2 安装包，按[固定摘要](../packaging/baseline.mjs)核对后安装。升级本次候选包，核对二进制和许可文件，另存、重开、导出，再覆盖安装、卸载并核对用户的旧稿和新副本，最后测试全新安装。详见 [Windows](../packaging/test-windows.ps1) 和 [Ubuntu](../packaging/test-linux.sh) 脚本。

[更新后首次启动测试](../packaging/test-update-start.mjs)在临时目录运行生产版程序。分别写入更新刚完成和首次启动意外中断的记录。前者须能读取 v1 文稿，确认成功后保留新可执行文件。后者须恢复原 v0.0.2 的文件摘要与版本。两条路径均比较用户文稿摘要。实际签名下载由发版工作流单独核验。

## 文稿、编辑与放映

- **格式和兼容性**　[原始一致性向量](../schema/conformance-tests/steps.json)与[离线播放器测试](../frontend/tests/conformance.spec.ts)保留。迁移测试比较每步的 P、S、镜头、时长与备注，核对扩展属性和源文件摘要。[首次保存](../internal/app/migration_test.go)覆盖取消、再次另存、后续保存和拒绝覆盖。
- **编辑**　[页面与布局](../internal/store/pages_test.go)、[版式重绑](../internal/store/starter_test.go)、[跨页复制](../internal/app/page_clipboard_test.go)、[引用](../internal/store/references_test.go)、[资源与字体](../internal/store/fonts_test.go)和[草稿](../internal/store/draft_test.go)覆盖正常路径与回滚。20 条跨页命令的第 10 条失败时零写入，成功批次一次撤销。修订号继续递增。
- **外观和输入**　[原生控件](../internal/ui/appearance_test.go)与[实际编辑窗口](../internal/app/smoke.go)覆盖简体中文、英文、四套外观、明暗模式与紧凑窗口。本地 Windows 在 1090 × 670 逻辑窗口下检查起始页、版式库和菜单。用实际富文本编辑面测试[跨页独立预览](https://github.com/qiyuanhuakai/deziroslides/blob/v0.1.0/smoke_preview.go)，核对未提交文字、焦点、选区、页步、修订号与截图释放。
- **演示**　[第 50 步回退](../internal/presenter/replay_test.go)、[跨页循环](../frontend/tests/book.spec.ts)、[空间投影](../frontend/tests/space.spec.ts)和[交互](../frontend/tests/journey.spec.ts)覆盖反放、变向、100 次循环、标签与端点、遮挡命中、两层返回、单列与多列切换、缺失阶段、追踪、重连和减少动态效果。
- **交付**　[静态交付测试](../internal/exporter/delivery_test.go)检查 PDF、PNG 和备注排除。[普通汇报](../frontend/tests/gallery.spec.ts)验证 5 页全稿、3 页短讲、同源图表与表格，以及防覆盖。离线测试从本地文件启动，检查未请求外部资源。直接运行指南中的命令，生成了 5 页、960 × 540 pt 的 PDF 和 2560 × 1440 的指定阶段四栏 PNG。
- **自动化**　Windows 和 Ubuntu x64 均运行 Go 静态检查、单元测试、绑定与第三方声明比对、33 个前端单元测试和四套实际 MCP 会话。Ubuntu CI 与本地 Windows 另跑 Go 竞争检测。MCP 覆盖预检、冲突、撤销、布局、数据、交互、捕获与导出。[文档请求也纳入执行](../internal/integration/author_test.go)。

本地另用三份非公开样稿验证普通汇报、单场景说明和四栏对比。逐页或按关键停驻点核对编辑器、放映与 MCP 预览，分别检查静态交付、嵌套返回与并排比较。公开的可复现示例只使用[普通汇报](../examples/geometry.deziro.json)、[路径遍历](../examples/traversal.deziro.json)、[跨页](../examples/route.deziro.json)和[几何轨道](../examples/explore.deziro.json)。

## 双屏同步

Windows 和 Ubuntu 原生双窗以及 Chromium、Firefox 和 Edge 离线双窗均通过播放同步检查。演讲者的下一步预览在窗口内可见。

## 限制与未测项

- 上述用例未留下已知失败。ARM64 的完整手势、双屏、静态输出及性能未单独测量。Ubuntu 本地在 WSL 与虚拟显示器下复测，透明效果和 GPU 加速取决于桌面环境。
- 系统字体和授权随机器变化。本机识别到 267 个字体家族，包含 Maple Mono NF CN。旧版示例保留 Segoe UI 声明，在本机预检可能报告中文缺字。请复核字体替代后再分发。实际视频编解码能力取决于目标系统。
- 安装程序未做 Windows Authenticode 签名。清单与应用内更新包采用独立签名。自有镜像和网络故障通过模拟响应验证，未连接用户私有镜像。
- 当前版本不提供 PPTX 往返或通用 Quarto 导入。请交付项目、离线 HTML 或静态文件。

[旧版验收记录](https://github.com/qiyuanhuakai/deziroslides/blob/v0.0.2/docs/verification.md) · [构建、发布与校验](releasing.md)

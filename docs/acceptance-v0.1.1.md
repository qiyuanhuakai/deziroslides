# v0.1.1 验收记录

2026-12-21。本次覆盖 DZS 1.0 文稿、模板和场景，另含文本框及图片缩放回归。使用[七份公开样稿](dzs.md#样稿对照)和合成数据。用户文稿不进入项目、自动化或发布包。

## 文本框和图片

在 Chromium、Firefox、Edge 的离线环境中，分别用鼠标从八个手柄放大文本框和图片。比较拖动中和松开后的矩形位置与宽高，检查固定边。再开启吸附，不按修饰键从右下角缩小。[浏览器用例](https://github.com/qiyuanhuakai/deziroslides/blob/v0.1.1/frontend/tests/editor.spec.ts)确认每次手势只提交一次。[撤销用例](../internal/app/resize_test.go)检查撤销、重做和文件重开。

[原生窗口用例](https://github.com/qiyuanhuakai/deziroslides/blob/v0.1.1/smoke_dzs.go)在内嵌网页里向右下角手柄发送按下、连续移动和松开事件，经编辑桥接提交到 Go 仓库。两次手势各增加一版，左上角误差小于等于 2 个画布单位。以下是同一组操作的实测值，按一位小数显示。不同引擎对投影边界的舍入略有差异。

| 对象 | 初始宽 × 高 | Windows WebView2 | Ubuntu WebKitGTK |
| --- | ---: | ---: | ---: |
| 文本框 | 360 × 90 | 475.8 × 163.4 | 474.1 × 162.8 |
| PNG 图片 | 120 × 120 | 235.5 × 193.8 | 233.9 × 192.8 |

在图片属性栏修改图片适配后，原对象的 ID、位置和手动调整的尺寸保持不变。保存后重新全量读取并核对两个对象的 `x`、`y`、`w` 和 `h`，与保存前一致。再打开编辑器检查图片已加载，文件包含 WebP 封面和页面缩略图。[属性栏测试](../internal/ui/chrome_test.go)还在中英文界面检查十种对象的标识和编辑入口。

## 文件和编辑验证

| 编号 | 验证和结果 | 复现入口 |
| --- | --- | --- |
| F01 | 对照旧稿迁移后的逻辑模型、各场景各步的持久态和显示态、相机、时长、备注与资源。往返后等价，原始 JSON 字节不变。用 v0.1.0 的 Windows x64 程序验证了五份文稿导出的 v2 JSON。 | [项目往返](../internal/store/project_test.go) |
| F02 | 三类文件分别进入编辑、新建、预览。内容与后缀冲突时禁止误写。普通 ZIP 和异常文件检测与 CLI 诊断通过。菜单、拖入和桌面文件参数共用打开逻辑。 | [桌面分派](../internal/app/files_ui_test.go) · [互操作](../scripts/dzs-interop.py) |
| F03 | 两份模板实例各有独立身份，可在移除模板后使用。模板原件、另一份实例及其素材保持不变。 | [模板与场景](../internal/store/library_test.go) |
| F04 | 两次插入同一组包含连线、动画、相机、交互、子场景、变量和图表的对象。依赖各自指向新实例，预检不修改目标，撤销一次只移除第二份。 | [复合场景](../internal/store/insert_data_test.go) |
| F05 | 生成精确 5 MiB 的有效 PNG，引用 30 次。保存后只有一个媒体条目。单处替换后重开，原图仍有 29 个引用。 | [资源实例](../internal/store/resource_instance_test.go) |
| F06 | 子进程中途退出、写入器注入磁盘满错误、目标加锁、临时文件变化、校验失败、修订与外部指纹冲突。保留可读原件与未保存状态，验证恢复基线、会话隔离、定时检查点。 | [保存事务](../internal/dzs/atomic_test.go) · [草稿](../internal/store/open_recovery_test.go) |
| F07 | 损坏预览可再生成。媒体可以重新定位，坏页进入抢救清单，无法读取全局索引时停止并提示恢复草稿或备份。 | [损坏处理](../internal/store/salvage_test.go) |
| F08 | 拒绝不安全路径、重复键、越界尺寸、不一致的目录和非法数值。未知主版本及必需能力限于检查。独立 Python 解码七份样稿，写入 ZIP64 样本，验证未知可选扩展原样保留。 | [容器测试](../internal/dzs/archive_test.go) · [生成器](../scripts/dzs-interop.py) |
| F09 | 无修改重打包保持正文摘要。仅编辑一页时核对变化范围。改动共享媒体后重算路径和两条逻辑引用，拒绝链接逃逸。 | [CLI](../internal/app/files_cli_test.go) · [解包目录](../internal/dzs/atomic_test.go) |
| F10 | 离线 HTML、双窗口、倒放、嵌套返回和四视图联动通过。核对 PDF、PNG、公开封面、备注哨兵及无关媒体。整表导出遇私有行列时阻止，单个公开绑定只携带所需单元格。 | [公开投影](../internal/store/public_test.go) · [导出](../internal/exporter) · [离线回归](../frontend/tests) |
| F11 | Windows、Ubuntu 的 x64 和 ARM64 安装、升级、回退和卸载见下方矩阵。 | [Windows](../packaging/test-windows.ps1) · [Linux](../packaging/test-linux.sh) · [桌面启动](../packaging/test-open.mjs) |
| F12 | 真实 MCP 客户端与桌面共用修订，验证选择性读取、媒体分块、越权拒绝、预检、插入、过期修订冲突、预览释放、另存及重开。独立预览不改变编辑焦点、选区和修订。 | [MCP 用例](../scripts/mcp-dzs.mjs) · [指南用例](../scripts/mcp-guide.mjs) |

## 环境与发布验证

- 本机使用 Windows 11 x64，测试未强制选择显卡。Ubuntu 24.04.5 LTS x64 使用 WSL2 与 Xvfb。该显示会话没有可用的 Vulkan 设备，原生 WebKitGTK 功能测试仍通过。以上记录用于功能复现。
- Windows 和 Linux 使用 Go 1.27.5。Windows 使用 Node.js 22.24.0。本地 `go test -count=1 ./...`、`go vet ./...` 及 Linux `go test -race -count=1 ./...` 通过。前端单元测试 33 项、浏览器离线测试 84 项通过。五组 MCP 脚本以及 Windows 原生导出测试通过。
- [首轮 CI](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50730942418) 和加入 v0.1.0 升级与桌面文件启动验证的[第二轮 CI](https://github.com/qiyuanhuakai/deziroslides/actions/runs/50734241250) 均为 7 项通过，包括 Windows 与 Ubuntu 编辑器、安装包构建及四种系统架构组合。安装脚本覆盖 v0.0.2 和 v0.1.0 的真实安装包及中断回退。[主分支 CI](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml?query=branch%3Amain) 和 [v0.1.1 发布任务](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/release.yml?query=branch%3Av0.1.1) 保存后续逐项结果。
- Windows 检查三组 ProgID、打开命令、图标、打开方式、既有其他程序关联、缩略图 DLL、中文和空格路径、长路径读写。Ubuntu 检查桌面入口、三种 MIME 和缩略图、原默认配置不变。自动化使用实际安装的程序和单文件参数，在隔离配置中核对最近打开记录及原件字节。系统文件管理器是否即时显示缩略图还受缓存、用户选择和桌面设置影响。
- 安装测试使用托管环境，覆盖 Windows x64、Windows 11 ARM64、Ubuntu 24.04 x64、Ubuntu 24.04 ARM64。签名流程复用测试过的安装包与程序，再从草稿和正式发布分别回下载校验。参见[构建与验签步骤](releasing.md)。

## 依赖与许可

ZIP 和摘要使用 Go 标准库。受限 MessagePack 读写器在 [internal/dzs](../internal/dzs) 内实现。WebP 编码使用 MIT 许可的 `nativewebp`，解码使用 BSD 许可的 `golang.org/x/image/webp`。Python `msgpack` 仅用于独立互操作测试。应用及离线播放器沿用 [MITNC-1.0](../LICENSE)，打包时带上[第三方声明](../THIRD_PARTY_NOTICES.txt)。

# v0.2.0 验收记录

[发行说明](releases/v0.2.0.md) · [动画与空间](motion.md) · [自动化测试](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/ci.yml) · [发布与验签](https://github.com/qiyuanhuakai/deziroslides/actions/workflows/release.yml)

## 编辑器回归

本机使用 Windows 11 x64、Core Ultra 9 275HX、64 GB 内存，配有 Intel Graphics 和 GeForce RTX 5080 Laptop GPU。Windows 本机检查覆盖 WebView2、Chromium、Edge 和 Firefox。跨平台安装验证由 GitHub 执行器运行。公开测试使用仓库样稿和合成数据。

| 场景 | 检查方法与预期 |
| --- | --- |
| [文字选择](../frontend/tests/editor.spec.ts) | 在同一段中混排中英文、数字、粗体和不同字号。移动光标或选取部分字符，分别检查字号和颜色。混合值独立显示，等价的 RGB 与十六进制颜色合并。键盘快速扩选后立即输入小数字号，末字也应生效。 |
| [整框与步骤](../richtext_test.go) | 同时选中文本框和有文字的图形。依次统一字号与颜色，分别撤销，检查其他样式、链接、字符实体与上下标。再验证仅当前步与从当前步起的差异。 |
| [属性栏](../internal/ui/chrome_test.go) | 中英文界面分别输入小数字号和颜色，检查混合提示与提交值。页面栏的展开和折叠按钮均为 26 × 26 CSS 像素。 |
| [后台保存](../internal/store/snapshot_test.go) | 生成预览及写入期间继续编辑。磁盘对应保存请求时的快照。新编辑仍可撤销和恢复。撤销回保存点时取消未保存标记。另存为后保留可用的恢复副本。 |
| [连续保存](../files_ui_test.go) | 在首次写入期间多次保存，检查最后一次请求包含的内容。后续输入继续留在编辑器，取消写入时清空等待队列。 |
| [写入冲突](../internal/store/project_test.go) | 检查外部文件改写、另一笔保存、取消、重新打开及显式版本校验。冲突时不得覆盖现有文件。 |

## 放映与交付

- 本机检查包括 Go 测试与静态检查、生成绑定一致性、前端单元测试、原生窗口、MCP、浏览器放映和[静态导出](../internal/exporter)。原生测试覆盖文本框和图片缩放、时间轴编辑、双窗口播放、临时跳转返回、备注隔离和带预览的文稿重开。
- [CI](../.github/workflows/ci.yml)在 Windows 和 Ubuntu 运行编辑器检查，在 Linux 加跑竞争检测和软件渲染测试。Windows x64、Windows ARM64、Ubuntu x64、Ubuntu ARM64 各自验证安装、升级和卸载。
- [发布流程](../.github/workflows/release.yml)从标签重新执行 CI。四个安装包分别按标签、提交和文件摘要核对 GitHub 构建来源。更新清单和归档另用 Ed25519 验证。草稿与公开下载都核对固定资产列表和摘要。备用清单分支通过 GitHub 签名提交同步。
- 运行结果以本页顶部链接中对应提交和标签的记录为准。Windows 安装程序没有 Authenticode 签名。Linux 的测试目标为 Ubuntu 24.04。

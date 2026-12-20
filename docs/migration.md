# v0.0.x 文稿迁移到 v0.1.0

应用版本和文稿格式独立。v0.0.2 写入的单画布文稿使用 [1.0.0](../schema/deziro.schema.json)。v0.1.0 可以打开它，新保存的文稿使用 [2.0.0](../schema/deziro-v2.schema.json)。两个版本都使用 `.deziro.json` 后缀。请保留旧稿，新格式没有向旧版回写的功能。

## 在编辑器中迁移

1. 在旧版保存文稿并退出。通过应用内更新或同平台的安装包升级。v0.0.1 的独立程序用户如需系统快捷方式和卸载入口，直接安装新版。
2. 选择「文件 → 打开」。原画布成为第一张幻灯片，原始图元、步骤、镜头和备注随之保留。检查时间轴上的初始画面、中间步骤和最后一步，再试一次倒放。
3. 按 **Ctrl+S**，首次保存会建议一个带 `-v2` 后缀的新文件。选择未占用的文件名。取消对话框会继续保留内存中的文稿。再次保存时使用刚才选定的路径。
4. 重新打开新文件，在要放映的设备上检查字体、版式和媒体。需要更换字体时先预览影响范围。旧稿保留原有字体约定，新建文稿默认使用系统界面字体。
5. 异常退出后如有恢复草稿，可先看首屏和页数，再决定恢复或丢弃。恢复的内容请另存。草稿与原文件分开保存。

## 在命令行中迁移

把 [旧版分步示例](../examples/traversal.deziro.json) 放入工作目录。安装目录下的 Windows 程序名是 `DeziroSlides.exe`，Linux 使用 `deziroslides`。

```sh
DeziroSlides validate traversal.deziro.json
DeziroSlides migrate traversal.deziro.json traversal-v2.deziro.json
DeziroSlides validate traversal-v2.deziro.json
DeziroSlides export traversal-v2.deziro.json traversal.html
DeziroSlides export traversal-v2.deziro.json steps.pdf --states all --preflight
```

`migrate` 只写入新的项目文件。目标已存在时返回 `OUTPUT_EXISTS`，无法用 `--overwrite` 绕过。旧项目可直接校验和导出，迁移只在需要保存新版项目时进行。`--preflight` 输出页数、尺寸、文件名和警告，不写入 PDF。静态文件实际渲染需要系统 WebView 和图形会话。

### 预检提示缺字时

在本机用旧版中文示例执行最后一条命令时，原有的 Segoe UI 字体会触发 `GLYPH_MISSING`。这表示选定字体缺少某些字形，屏幕上仍可能看到系统回退字体绘制的文字。打开「设计 → 字体与资源」，选择受影响的字体，逐一核对对象和字符。在「替换为」中选择覆盖这些字符的本机字体，预览后应用，再次预检。请把更改保存在新版副本中。

## 数据位置的变化

| 单画布 | 多页文稿 |
| --- | --- |
| `meta` | 仍保留在文稿级。原题目也用作首张幻灯片的标题。 |
| 隐含的单页 | 章节 `sec1` 按 `slideIds` 列出页面 `p1`，页面的 `sceneId` 指向 `s1`。 |
| `base` 和 `steps` | 位于 `scenes` 中的 `s1`，保留对象、动作与步骤 ID。各场景的局部 ID 相互独立。 |
| 初始画面和第 n 步 | 第 1 页第 0 步和第 1 页第 n 步。单页放映仍用步号定位。 |
| 自动化客户端 | 单页可省略目标，多页请求指定 `slide_id`、`scene_id` 或相应选择器。详见 [MCP 指南](mcp.md)。 |

遇到不支持的格式版本、损坏的资源或悬空引用时，请保留原件并检查校验输出中的路径。仅修改 `schemaVersion` 无法重建页面及场景的引用关系。

[迁移实现](../internal/store/book.go) · [首次保存与文件保护测试](../migration_test.go) · [逐步一致性测试](../internal/store/book_test.go) · [English guide](en.md)

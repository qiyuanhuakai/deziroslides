# 从旧版 JSON 迁移到 DZS

v0.1.1 默认使用 DZS 1.0 保存文稿。容器保存的逻辑文档仍符合[多页模型 2.0.0](../schema/deziro-v2.schema.json)。[单画布 1.0.0](../schema/deziro.schema.json) 和多页 JSON 都可以直接打开。

Git 源树的入口同样使用 `.deziro.json` 后缀。包含 `sourceFormat: deziro-git/1` 的文稿会直接保存到源树，详见 [Git 工作流](dzs.md#git-工作流)。

## 从 v0.2 升级到 v0.3

打开旧稿时保留原始布局、动作、明确锁定和既有文稿身份。缺少来源记录的字段显示为未知。无需先给每个图元补充角色。可从经常修改的标题、图注和数字逐步建立实体和绑定。

1. 需要保留原件时先另存副本。纯格式转换保留文稿身份，另存文稿和从模板新建会生成独立身份。旧身份下的待审提案不会自动套到新文稿。
2. 新增语义关系、组件、显式保护、控件或录制后，容器按实际内容声明[必需能力](dzs.md)。旧版如果无法识别这些能力，请使用兼容版本编辑。继续协作时交付 DZS 与完整的 Git 资源目录或独立副本。
3. 更新后重启已连接的 MCP 服务，运行 `dzs --version`、`dzs mcp --help` 和 `dzs --skill-path`。使用安装版返回的稳定位置。手工复制的指南需要自行同步，更新器不会覆盖它们。旧 HTML 可继续离线运行，需要新版播放器时从源稿重新导出。

## 在编辑器中迁移

1. 启动新版，打开旧稿。单画布稿会在内存中成为一页，保留原有对象、相机、步骤和备注。
2. 按 **Ctrl+S**。打开 `talk.deziro.json` 时建议同目录的 `talk.dzs`。若有同名文稿则建议 `talk (2).dzs`，可取消并继续编辑。
3. 重开保存的文件，检查首尾页、字体和图片，放映并试一次倒放。保留原始 JSON 作为备份。
4. 协作者仍在使用 v0.1.0 时，选择「文件 → 另存与分享 → 可编辑 JSON」，发送独立的 v2 副本。此操作保留工作路径。v0.0.x 只能打开旧的单画布稿。

模板默认新建文稿，场景默认打开独立预览。需要修改源文件时，请使用「最近文件与模板」里的源文件编辑入口。新版会在 JSON 中保留模板起始页、组件锚点和可选扩展。转回时使用原后缀。旧版编辑器可能忽略这些信息，跨版本协作请保留原包。

## 在命令行中迁移

把[单画布示例](../examples/traversal.deziro.json)放入工作目录。Windows 和 Linux 均在终端运行 `dzs`。

```sh
dzs convert traversal.deziro.json traversal.dzs
dzs inspect traversal.dzs --json
dzs validate traversal.dzs --full
dzs convert traversal.dzs restored.deziro.json
dzs export traversal.dzs traversal.html
dzs export traversal.dzs steps.pdf --states all --preflight
```

`inspect` 只检查清单与封面。请用 `validate` 检查整个文稿。旧命令 `migrate traversal.deziro.json traversal-v2.deziro.json` 仍可直接生成 v2 JSON。未改动的 v1 JSON 经 `convert` 往返仍是 v1。详见[单文件往返](dzs.md#单文件往返)。默认保护同名目标，命令行不会自动选新名称。默认的静态渲染使用 MyGo，可在无图形会话的环境中运行。

## 发生冲突或损坏时

- 保存前发现磁盘版本变化时，先选择另存副本，比较两个版本。仅在确定放弃内存改动时重新加载。
- 编辑暂停 2 秒后创建恢复点，持续编辑时每 30 秒安排一次写入。重启后核对草稿标题、时间、页数及预览。恢复到独立副本，确认完成保存后再清理其余草稿。
- 封面损坏时可继续编辑，重新保存后生成新预览。图片或页面损坏时，先保留原件，在抢救界面检查受影响页面。可以重新指定媒体，再把通过校验的页面另存为新文稿。
- 目录、清单或全局索引已不可读时，使用恢复草稿、备份或版本库里的副本。详见[格式与工具](dzs.md)。

## 预检提示缺字时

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

[迁移实现](../internal/store/book.go) · [首次保存与文件保护测试](../internal/app/migration_test.go) · [逐步一致性测试](../internal/store/book_test.go) · [English guide](en.md)

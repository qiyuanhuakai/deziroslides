# 讲解已有记录

[样例输入](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/extensions/alignment-input.json)使用 MOON 和 MON 两组字符卡片。[独立对照文件](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/extensions/alignment-expected.json)列出原位置、部分格子、给定的终点值和路径。示例只重放提供的记录，不执行序列分析，也不验证分析结论。

## 创建独立文稿

在仓库根目录运行以下命令。每个输出路径都需要是新文件。执行生成器只需在构建时授权。测试时可设置环境变量 `DZS_PACKAGE_DIR` 指向临时目录，这样不会改变日常使用的包目录。

```sh
dzs package pack examples/extensions/alignment --out records.dzsp
dzs package install records.dzsp
dzs package build org.deziro.bioinformatics/alignment --input examples/extensions/alignment-input.json --out cards.dzs --allow-generator
dzs inspect cards.dzs --events lesson --json
dzs export cards.dzs cards.html --headless
```

将输出名改为 `cards.json` 可得到直接供 Go 使用的 `scene.v1`。DZS 将讲解视图编成可编辑文字、形状、矩阵和页面步骤。命令创建的默认场景名为 `lesson`，实例键为 `unit`。每个矩阵只存一份数据，放映步骤保存事件游标。导出的 HTML 内含数据和播放器，去掉原包、作者源码、备注及重建参数。更新讲解后需重新导出。

## 讲解方式

- `columns[].id` 是对齐列键，`label` 是显示标题。两行可以拥有不同的原位置起点和方向。区间两端都包括在内。空位跳过原位置，缺失字符仍占一个位置。通过编辑器的图表部件选择行列。移动、重新排序后，手动颜色跟随原键。
- 默认 `route` 为 `brief`。将其改为 `full` 可从 12 个停顿展开到 16 个。记录的先后顺序保持不变。每一段的备注与步骤 ID 关联，答疑跳转也应引用步骤 ID。改路线丢失目标时需重新审阅。
- 第 6 步示范同分的两个来源。金框标出记录给出的来源，绿色指向当前格和对齐列，蓝色路径只连接记录中相邻的访问。点表示没有计算记录，长横线表示显式缺失。数字 0 表示已记录的数值。
- 删除 `matrix` 后只展示对齐字符和列映射。没有独立事件时不产生矩阵或路径。修改 `requested` 可以表明准备改变的参数。它与旧 `parameters` 不符时停止重建，原稿仍可回放。提供新结果时同时更新来源、参数和相匹配的版本。
- `--events SCENE_ID` 读取静态矩阵的事实层和旧排序记录。它保留字段和事件键，省略布局文字、备注及脚本。它不包含完整的页面外观。要取得整套图元和停顿，用 `package build … --out scene.json`。

## 外部 Go 程序

通过 `core.Decode` 打开完整场景，再调用 `Seek(ctx, "cell/tie", nil)` 得到精确事件。由 `inspect` 读取的 DZS 事件需加实例前缀，例如 `unit/cell/tie` 和 `unit/scores`。旧排序场景继续使用其原事件 ID 和 `event_` 步骤 ID，图元 `item_原键` 的 X 为从 0 起算的位置。

使用 `Frame.Cell` 区分未计算、缺失和零值。使用 `GridWindow` 读取行列键和视口内的格子。省略视口时采用场景设置，否则传入带起始键及行列数的 `core.GridView`。每个视口最多 4096 格。大矩阵不会展开为整表。使用 `Frame.Visits` 可取得按访问次序排列的坐标，含同格再访。

`go run scripts/check-client.go` 在独立模块中验证生成与回放。把 `DZS_TEST_CLI` 设为同一版 `dzs` 的绝对路径可同时验证 CLI 和外部生成结果的字节一致性。

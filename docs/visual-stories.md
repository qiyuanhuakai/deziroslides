# 图与数据的分步讲解

[示例包](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/extensions/views)可以从已有记录生成一页可编辑的演示。输入位于 [views-data](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/extensions/views-data)。每个输入文件都写明来源和版本。所有示例都使用合成数据。

```sh
dzs package pack examples/extensions/views --out views.dzsp
dzs package install views.dzsp
dzs package inspect org.deziro.views/comparison
dzs package build org.deziro.views/comparison --allow-generator --input examples/extensions/views-data/mapping.json --table rows=examples/extensions/views-data/measurements.csv --out comparison.dzs
dzs validate comparison.dzs --visual --full
dzs export comparison.dzs comparison.html --headless
```

输出文件名须空闲。改用完整的 `comparison.json` 时去掉 `--table`。其他三项直接用同名 JSON，例如 `dzs package build org.deziro.views/graph --allow-generator --input examples/extensions/views-data/graph.json --out graph.dzs`。去掉组件包后仍可观看和编辑成品。

## 按输入挑选示例

| 导出名 | 讲解顺序 | 检查点 |
| --- | --- | --- |
| graph | 两条路径靠拢、合并、沿已记录的路径着色、拆分 | A、B、C、D 的位置不变。合并节点的 `x-sourceEntities` 记录输入成员。未记录的路径没有高亮。 |
| intervals | 选中范围、局部展开、返回总览 | 端点左闭右开。坐标方向由 direction 指定。总览按样本个数分组，竖线表示最小值到最大值，圆点表示均值。放大后逐点显示原值。金色点始终是位置 210 的记录值 93。 |
| comparison | 选择一行、筛选并按 X 稳定降序、切换选择、返回 | 两轴和颜色共用 0 至 100 的原值尺度。S3 的 Y 缺失，未生成点。X ≥ 50 且 Y 有值的行依次是 S4、S1、S6。S1 和 S6 同值，保留原次序。 |
| figure | 橙框定位、放大、标注、返回 | 使用 comparison 初始画面导出的原始 PNG。两块画面共享一份带来源与许可的资源。裁切坐标相对原图左上角，宽高归一化。点位只说明图中文字。 |

筛选与回退使用稳定记录键。图层保留原始列和稀疏修改，每次使用已录制的游标取值。修改标题、配色和位置不改变键。输入改变后应重新构建并检查结果。这个包适合用作课件起点，保留了示例图的尺寸范围。用其他图时需同时修改资源、引用摘要、来源、裁切与标注。

## 显式导入数据

`--table FIELD=FILE` 只为一个尚未赋值的数组参数提供数据。CSV 和 TSV 使用 UTF-8，首行必须对应记录的标量字段。类型由组件 Schema 决定，文本键中的前导零会保留。布尔值用 `true`、`false`。空单元格和 JSONL 中的 `null` 表示未给出该字段，必填项缺失会报错。JSONL 每个非空行是一条完整的 JSON 对象。重复的列名、未知列、重复的唯一键和超出范围的数值都会阻止生成。单次导入最多 6 MiB，生成器另有入参、时间和输出限制。

# 公式与行内公式 · Math in slides

[阶梯求和示例](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/typst.deziro.json)的第一页用两步推导求和公式，第二页在同一段正文里混排 Typst 和 LaTeX。用 DeziroSlides 打开后可直接编辑，也可用 `dzs convert typst.deziro.json sum.dzs` 打包。

## 独立公式

点「插入」里的「公式」，在源码栏选择 LaTeX 或 Typst。「结构」与「符号」会随语法切换。下方可以选择独立排版、对齐方式与编号。按 Ctrl+Enter 应用，按 Esc 取消。双击公式可再次编辑。

只切换语法会按新的语法解释原文。除新建时的默认示例外，编辑器会保留输入的源码。若解析失败，画布保留最近一次有效的预览。

| 结构 | Typst | LaTeX |
| --- | --- | --- |
| 分式 | `(a + b) / c` | `\frac{a+b}{c}` |
| 求和 | `sum_(i=1)^n i^2` | `\sum_{i=1}^n i^2` |
| 根号 | `sqrt(x^2 + y^2)` | `\sqrt{x^2+y^2}` |
| 矩阵 | `mat(a, b; c, d)` | `\begin{pmatrix}a & b \\ c & d\end{pmatrix}` |
| 分段函数 | `cases(x & x >= 0, -x & x < 0)` | `\begin{cases}x & x\geq0 \\ -x & x<0\end{cases}` |

## 正文

把光标放在插入位置，或选中单行文字。点文字快捷栏的 Σ，选择「Typst 行内公式」或「LaTeX 行内公式」。没有选中文字时会插入一段可替换的示例。退出文字编辑后显示公式，进入编辑时显示可修改的源码。

- 同一段可以写 `比值为 $typst: a / b$，平方为 $x^2$。`
- 选中文本框，在 Σ 菜单的「本框默认语法」中选 Typst，就能直接写 `$a / b$`。如需混排，用 `$latex: \frac{a}{b}$` 指定单个公式。
- 旧稿默认按 LaTeX 解释。双美元符号可以使用较大的公式排版。请把每条行内公式放在同一行、同一段格式内。代码块不参与公式排版。

本机与离线 HTML 使用 [Untie](https://github.com/caelyreth/untie) 在本地把公式解析为 MathML。桌面端交给 MyGo 排版，浏览器使用内置的 STIX Two Math 字体。支持常见的 [Typst 数学表达式](https://typst.app/docs/reference/math/)，不执行 Typst 脚本、文档命令、导入或包。不同渲染器的字体与间距可能有差异。传统文档导出沿用现有的公式外观保留策略。

## English

Open the [editable sum example](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/typst.deziro.json). Advance twice to complete the rectangle and derive the result. On the next slide, double-click the text to inspect mixed inline math.

Use **Insert → Equation** and select Typst or LaTeX. The templates, symbols and recent expressions follow that selection. The syntax switch keeps your source. Check the preview, press Ctrl+Enter to apply or Esc to cancel. Double-click a formula to edit it again.

Select text or place the caret and open **Σ → Typst inline math**. Use `$typst: a / b$` alongside `$x^2$`. Select the text box and choose **Σ → Default syntax for this box → Typst** for plain `$a / b$`. Use `$latex: x^2$` for an explicit override. Keep a formula on one line in one formatting run.

## Document model

Standalone equations store the original expression in `source` and the syntax in `data.syntax`. The display flag and number are independent. For a text box, set `style.mathSyntax` to `typst` or `latex`. Missing syntax means LaTeX. The optional `typst:` and `latex:` prefixes live inside the inline delimiters.

```json
{
  "id": "total",
  "type": "equation",
  "x": 100, "y": 120, "w": 620, "h": 144,
  "source": "sum_(i=1)^n i = (n(n+1)) / 2",
  "data": { "syntax": "typst", "display": true, "number": "1" }
}
```

The desktop and offline players use the same Go parser, [Untie](https://github.com/caelyreth/untie), to produce MathML. Both support common TeX and Typst math expressions. Scripts, imports, packages and document markup are unsupported. Each formula is limited to 32,768 UTF-8 bytes. Typst input is also limited to 8,192 Unicode code points and 48 nested delimiters. Spacing can vary between MyGo and the browser's MathML renderer.

## 动画中的公式

在步内编辑模式下，将时间尺拖到公式出现的位置，双击公式或在「字段来源」中选「公式源码」。源码栏显示当前时刻、写入方式和来源。输入不完整时，先修正公式或按 Esc 取消，再切换时刻。

例如同一对象依次显示 `x^2`、`x^3`、`x^4`，在第二个表达式中途改成 `a / b`。用「改来源」会修改控制第二个表达式的动作。用「从此刻起」可让第二个表达式保留到当前时刻，再切换到新式子。已有的第三次更新仍会按时生效。语法、编号和对齐属于独立的设置，修改它们可能影响继承这些设置的其他时刻。

行内公式随所在文本框的文字更新一起编辑。想在当前时刻插入公式，先选「从此刻起」，再进入文字编辑。

### 只改第二步的公式

把[示例源稿](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/typst.deziro.json)保存为 `typst.deziro.json`，将以下数组保存为同一目录下的 `changes.json`。这条命令定位到 `halve` 步内的第 180 毫秒，修改当时显示的公式。第一步展示的矩形总点数保持不变。

```json
[
  {
    "type": "update_content",
    "scene_id": "pairs_scene",
    "step_id": "halve",
    "at_ms": 180,
    "element_id": "both",
    "time_target": "source",
    "patch": {
      "source": "S_6 = 42 / 2 = 21"
    }
  }
]
```

```sh
dzs convert typst.deziro.json sum.dzs
dzs apply sum.dzs edited.dzs --commands changes.json --dry-run
dzs apply sum.dzs edited.dzs --commands changes.json
```

## Math during an animation

Seek to a visible formula and open its source. Editing the source changes the action responsible for the current expression. To keep earlier text, select **From this time** first. Later independent updates still take effect. Syntax, numbering and alignment can be inherited across expressions. Inline math follows the text of the containing box.

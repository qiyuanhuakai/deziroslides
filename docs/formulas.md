# 公式与行内公式 · Math in slides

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

本机与离线 HTML 用同一套转换规则，均可离线使用。支持常见的 [Typst 数学表达式](https://typst.app/docs/reference/math/)，不执行 Typst 脚本、文档命令、导入或包。不同渲染器的字体与间距可能有差异。传统文档导出沿用现有的公式外观保留策略。

## English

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

The native app and the offline player convert common Typst math expressions locally using [tex2typst](https://github.com/qwinsi/tex2typst) and [KaTeX](https://katex.org/). Scripts, imports, packages and document markup are unsupported. Keep Typst input within 8,192 UTF-16 code units and 48 nested delimiters. Layout can differ from Typst's own typesetter.

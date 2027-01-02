# 本地组件和示例

运行 `dzs new blank.dzs` 创建空白文稿。打开、播放、手动编辑或导出已生成的课件都不需要安装原包。

## 在编辑器中使用

1. 在“插入”中选择“组件与模板”。首次使用时，在“导入组件包”中选择本机的 `.dzsp`。也可以拖入文件，或通过已注册的文件关联打开。先核对名称、版本、来源、依赖与摘要。有官方签名目录时再选择目录文件。验签失败后不能直接安装，请核对文件再试。
2. 输入组件名称、标签或参数名。默认显示各包的当前版本。打开“全部版本”可选择已安装的其他版本。“管理资源包”中可以查看来源和移除版本。
3. 选择“设置参数”。可更改文本、数值、颜色与选项，展开高级参数可替换数据。记录列表支持与字段类型一致的 CSV、TSV、JSONL 和 JSON。根据需要调整插入位置和比例。预览通过后插入当前页。查看示例可按示例另建文稿，单页示例也可通过场景导入面板插入。只有符合条件的静态组件才能展平为页内对象，带独立时间轴的场景支持整页和子场景。
4. 在画布上直接改字、调色或改时间轴。选择生成的对象，在右侧属性栏或右键菜单打开“生成来源与参数”，也可以在组件库的“本页来源”里找到它。查看作者源码只读，不开放组件包源代码。预览脚本或生成器时按次授权。
5. 选择“预览重建”。兼容的手调会保留。同一字段被双方修改、对象消失等情况会打开整稿对照试播。可选择“使用新版”或“保留原稿”，关闭即保留原稿。应用时使用已检查的结果，可一次撤销。
6. 想独立编辑时选择“解除绑定”，核对影响的参数和依赖后确认。对象、手调、步骤和动作保留。解除操作也可一次撤销。

若作者源码或授权数据已变更，放映和导出仍使用最后一次成功生成的版本。导出面板与预检的 `PENDING_REBUILD` 提醒会标出相应场景、绑定和已用版本。作者需要重新生成时主动打开参数面板并核对预览。

## 使用离线包

从本地文件安装所需的包。安装时会验证格式、依赖、路径和校验和，不执行生成器。校验和能排查内容变化，不能证明作者身份。来源由包管理器单独显示。

有签名目录时，使用 `dzs package install academic.dzsp --catalog packages.json`。目录和组件包须来自同次发布。签名只核对来源，执行生成器仍须单独授权。用户选择本地导入时无需联网。

```sh
dzs package verify academic.dzsp
dzs package install academic.dzsp
dzs package search --kind example
dzs new talk.dzs --example flow --language zh
dzs package remove org.deziro.academic
dzs export talk.dzs talk.html --headless
```

从源码构建时可在仓库根目录运行 `dzs package pack examples/extensions/academic --out academic.dzsp`。使用新文件名保存，避免覆盖已有包。其他包使用同名目录。

| 包文件 | 原有示例名称 |
| --- | --- |
| academic.dzsp | flow、comparison、matrix、camera、summary、geometry、explore、traversal、route、typst |
| mathematics.dzsp | sine、linear、tangent、rearrange、curve |
| computer-science.dzsp | sort、sortCompare |
| physics.dzsp | spring、vortex |
| motion.dzsp | waves、contours、layers、动画示例库 |
| data-visualization.dzsp | gridRule |

独立稿保留原语言。其他示例可用 `--language en` 或 `--language zh`。另见[组件协议](packages.md)和[作者脚本](lua.md)。

## 更改已有排序讲解

更改停顿、讲解顺序或路线时使用文稿里的事件记录。修改输入后重算需要安装计算机科学包，CLI 需在该次命令中加 `--allow-generator`。MCP 的授权名为 `--allow-generator org.deziro.computer-science/trace`。生成器只接收稳定键、数值和算法选择。生成结果需通过事件和标识校验。禁用生成器时保留原稿，也可以导入一份完整的外部记录。


用程序读取事件时，保存以下内容为 `inputs.json`。运行 `dzs package build org.deziro.computer-science/trace --input inputs.json --out trace.json --allow-generator` 可以得到经过输出 Schema 校验的事件数组。

```json
{"method":"insertion","items":[{"id":"left","value":8},{"id":"right","value":4}]}
```

## 创建学术演示页

安装 `academic.dzsp` 后，运行 `dzs package search --kind recipe`。每页有两个停顿，配色、来源、角色和可替换字段写在组件说明里。示例数据均为合成数据。

| 导出项 | 页面 | 适合调整的内容 |
| --- | --- | --- |
| paper | 论文解读 | 结论、关键数字、比较对象、证据和局限 |
| methods | 方法比较 | 两种做法、优势、代价和选择依据 |
| discussion | 结果讨论 | 两组的毫秒读数、条形和差值联动 |
| questions | 答疑补充 | 问题、回答、适用边界和验证方案 |

```sh
dzs package inspect org.deziro.academic/discussion --guide
dzs package build org.deziro.academic/discussion --out results.dzs
```

例如，用 `--input times.json` 传入 `{"ms0":32,"ms1":45,"accent":"#4655A2"}`。条形会改变长度，差值也会更新。标题和来源由作者填写，换数据时要一起核对。

## 更新与提取

`refresh_package_item` 默认锁定生成时的版本和依赖。显式升级时传入原有的 `source_digest`、带版本的 `ref`（如 `org.deziro.academic@1.1.0/discussion`）及目标包的 `target_sha256`。同一次更新不能换包或换导出项。目标参数必须通过新版验证。发生冲突时保留原稿，先审阅候选。

```sh
dzs inspect results.dzs --generators
dzs package extract results.dzs --component unit --dry-run
dzs package extract results.dzs --component unit --out results.dzsp
```

`--component` 指稳定绑定或实例键。跨场景重名时加 `--scene ID`。动态提取仅复用原包声明的自包含可移植导出项。自动许可检查当前识别随项目提供的 MITNC-1.0 许可文件，资源也须有相容的再分发声明。输出是一个新的本地包，不自动安装或上传。

- 需要生成器的条目必须显式加 `--allow-generator`，才会用文稿输入在本机核对新旧组件输出，并用独立示例复验。未授权的预检只返回文件和授权范围。
- 动态提取保留组件定义、参数结构和获准的依赖图像。包内有独立输入示例、预览图、预期结果和使用说明。不会带出作者源码、原表、备注、手工标注和文稿中改过的参数。导出前仍须核对组件作者提供的代码、样例和许可。
- 整稿 Lua、外部依赖或许可无法确认时，可以显式用 `--static` 获取本地布局草稿。它只取基本位置、尺寸和配色，用占位内容代替原始文字、曲线和图像，不含数据、动画和脚本。分发前须另行核对授权。

安装提取结果后，在 `dzs package build` 中使用返回的包 ID、导出项和 `--sample` 即可复演独立示例。该选项和 `--input`、`--table` 互斥。

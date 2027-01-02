# DZS 1.0 文件格式与开发工具

[用户指南](../README.md) · [旧稿迁移](migration.md) · [MCP](mcp.md) · [验收记录](acceptance-v0.1.1.md) · [参考实现](../internal/dzs)

一个文件包含可编辑内容、资源和可选预览。`.dzs`、`.dzst`、`.dzss` 共用 ZIP 与 MessagePack 编码。文稿按 [v2 Schema](../schema/deziro-v2.schema.json) 解释。容器不加密，没有口令、脚本运行时或作者认证。SHA-256 用于检测字节损坏。向观众分发时，请使用默认移除备注的离线 HTML。

## 能力协商

容器仍为 1.0，模型仍为 2.0.0。播放器的 Scene IR 和 Frame IR 只在运行时生成。将源文档中的普通可编辑对象、组件依赖与元数据一并保留，避免把求值后的单帧写回正文。

| 必需能力 | 内容 |
| --- | --- |
| `authoring.semantics.v1` | 实体与呈现、约束关系、局部覆盖、讲解单元、精简路线的停驻映射和多视图初选 |
| `authoring.components.v1` | 组件定义与版本、实例和参数 |
| `authoring.controls.v1` | 按钮、开关、滑块、选项与拖动手柄 |
| `authoring.protection.v1` | 作者明确设置的优先保留和锁定规则 |
| `storage.series.v1` | 大场景内的无损数列与对象表。只影响归档，编辑、导出与 Git 源树仍使用完整对象 |
| `recording.v1` | 演讲记录、访问片段和旁白资源 |

- `origins` 记录最近的真实修改来源。它本身不要求保护能力。缺失时按未知来源处理，手动编辑不会自动加锁。提案、临时任务约束、回执与预览存放在本机，源文件不含完整审阅历史。
- 实体和定义在文稿内共享。呈现、图元、操作和步骤按所属场景定位。数据按行键和列键引用。仅修改一个实例时保留其他实例与默认值。精简路线复用底层步骤，跳过的停驻不会额外触发手动交互。
- `dzs locate src/project.deziro.json --entity ID` 可定位实体。另可查 `--occurrence`、`--control`、`--route`、`--visit`。录制按访问拆分，音频按内容去重。修改备注或替换旁白时，未变且有效的视觉预览可以复用。
- 观众导出仅使用公开播放所需的数据。DZS、可读 JSON 和 Git 源树仍是创作材料，可能含讲稿与录音。请按原始材料管理访问权限。单文件 JSON 和 Git 源树均保留未知的可选扩展。

### 密集动画的存储与兼容

大场景保存时会比较普通编码和紧凑编码的实际收益。相同字段的对象可共享键表，关键帧和路径可按数列存储。读取时恢复原始顺序和数值，无法无损表示的列保留原编码。图片和视频沿用原始字节。Git 源树和可编辑 JSON 不含归档专用扩展。

```sh
dzs convert talk.dzs small.dzs --storage compact
dzs convert small.dzs compatible.dzs --storage legacy
dzs pack src/ compatible.dzs --storage legacy
```

需要交给 RC.6 或更早的客户端时，用新版 CLI 输出另一份 `legacy` 文件。它只移除紧凑存储要求，文稿使用的其他能力仍要由接收端支持。接收端仅需放映时也可直接使用新导出的离线 HTML。

### 沿用的运动与空间能力

[动作 Schema](../schema/motion.schema.json) 定义动作版本、目标、参数与五套风格。写入时按照实际内容推导必需能力。时间线使用 `motion.timeline.v1`，[属性关键帧](keyframes.md) 还需 `motion.keyframes.v1`，几何变换使用 `motion.geometry.v1`，命名视角和空间地图使用 `space.map.v1`，动态布局使用 `views.layout.v1`。有静态回退的装饰可以只声明可选能力 `motion.decoration.v1`。GPU 后端由放映端选择。

- `content.layout.v1` 表示取景框、可调形状、图表或表格局部样式、自动时间或媒体片段等会影响显示的内容。`crop.space = "source"` 的坐标相对按方向校正后的源图，先取景再应用实例翻转。缺少 `space` 的旧稿仍沿用旧的取景算法。
- `motion.keyframes.v1` 对应属性轨道。`motion.sequence.v1` 用于分段时钟、相邻步骤连续播放、相对路径或按数据键排序等动画。`stopBefore.stepId` 指向原步骤，`atMs` 是该步骤的时间。`joinNext` 保留原步骤和备注。
- 表格局部样式按表格、表头、列、行、单元格的顺序逐项覆盖。图表标签通过 `data.labelOverrides` 独立保存。脚本使用场景、对象和数据成员的稳定 ID，避免用屏幕序号定位。具体写法见 [CLI](cli.md) 和 [MCP](mcp.md)。

遇到不理解的必需能力，请保留原包并换用兼容的编辑器。默认离线 HTML 适合分享给只需要观看的人。另存 JSON 会保留动作字段，旧版播放器可能忽略它们。参阅[动画与交付指南](motion.md)。

## 样稿对照

| 可下载样稿 | 对照输入 | 页数 | 观察点 |
| --- | --- | ---: | --- |
| [minimal.dzs](../examples/dzs/minimal.dzs) | [生成程序](../scripts/dzs-samples.mjs) | 1 | 红点从零移动到中点，随后显示数值。 |
| [minimal.dzst](../examples/dzs/minimal.dzst) | minimal.dzs 的设计 | 1 | 新建带母版和主题的空白文稿。 |
| [minimal.dzss](../examples/dzs/minimal.dzss) | minimal.dzs 的 `ruler` 场景 | 1 | 预览动画，插入为新页或子场景。 |
| [traversal.dzs](../examples/dzs/traversal.dzs) | [v1 单画布](../examples/traversal.deziro.json) | 1 | 初态、逐步遍历与倒放。 |
| [geometry.dzs](../examples/dzs/geometry.dzs) | [v2 静态文稿](../examples/geometry.deziro.json) | 5 | 图表和表格共享数据，`short` 路线选三页。 |
| [explore.dzs](../examples/dzs/explore.dzs) | [v2 互动文稿](../examples/explore.deziro.json) | 2 | 进入细节、逐层返回、四视图和语义关联。 |
| [route.dzs](../examples/dzs/route.dzs) | [v2 跨页转场](../examples/route.deziro.json) | 3 | 跨页连续对象、正向播放与回退。 |

生成样稿需要有图形会话的桌面渲染器。每次新建都分配新 UUID。示例使用公开素材和合成图形。

```sh
node scripts/dzs-samples.mjs ./build/dev .tmp/new-samples
```

## 读取与写入顺序

1. 从文件第一个字节开始读取单卷 ZIP 或 ZIP64。只接受 Store 和 Deflate。首个本地条目和中央目录首项为 `manifest.msgpack`，压缩方式为 Store。检查目录、偏移、数据描述符与本地头是否一致。
2. 解码清单，确认 `format`、版本、必需能力和类型。后缀不一致时提供只读检查与正确后缀提示。不能把 ZIP 解析失败当作旧版 JSON。系统缩略图和 `inspect` 在此层结束，可以额外读取封面。
3. 按清单内的 `size` 和 `sha256` 核对解压后的 `document.msgpack`。检查每个索引行的路径、ID、顺序和依赖。先读入口页及其依赖，随后建立全稿引用索引。小文稿直接解码全部结构。媒体只在使用时读取。
4. 逐页组装逻辑对象，经 Schema、引用和场景编译器检查。完整校验还读取所有正文、资源和扩展字节。损坏的预览可以再生。
5. 保存前完成文本和备注输入，冻结修订与磁盘基线。在目标目录独占创建临时文件，写完整 ZIP，刷新并复读校验。在提交锁内再次比较磁盘身份、内容摘要与工作区修订。首次创建保证不覆盖已有文件，后续保存以原子替换提交。原始压缩数据可复用，磁盘仍需容纳完整的新文件。

### 清单

| 字段 | 约束 |
| --- | --- |
| `format`、`formatVersion`、`documentVersion` | 固定标识 `DeziroSlides`，本文使用 `1.0` 和 `2.0.0`。兼容的容器小版本会保留。逻辑模型须能通过当前 Schema。 |
| `kind`、`documentId` | `presentation`、`template` 或 `scene`。文档身份是非零 UUID。普通保存、文件改名和开发者打包保留身份。另存副本、模板实例、场景提取和恢复产生独立身份。 |
| `createdWith`、`modifiedWith` | 非空版本字符串，供诊断使用。 |
| `requiredFeatures`、`optionalFeatures` | 两个互不重复的字符串数组。1.0 核心不要求额外能力。未知必需能力只能检查元数据和封面。保留可选声明、`x-*` 字段和已声明的扩展条目。 |
| `pageCount`、`entry` | 逻辑页数，包含隐藏页。全局入口固定为 `document.msgpack`。 |
| `entries` | 以条目路径为键。除清单自身外，每项包含非负整数 `size` 和 64 位小写十六进制 `sha256`。摘要针对未压缩原始字节。 |
| 可选 `title`、`cover`、`assetCount` | 显示标题、`previews/cover.webp` 和逻辑资源数。未提供资源数时，快速检查以媒体条目数作估计。`x-coverSlideId` 记录作者指定的公开页。 |

### 逻辑映射

`document.msgpack` 的 `header` 等于 v2 根对象去掉 `slides`、`scenes`、`datasets`、`assets` 之后的字段。`sections[].slideIds` 决定阅读顺序。集合缺省和空数组分别保存。

| 索引 | 记录 |
| --- | --- |
| `slides`、`scenes`、`datasets` | 各自为有序的 `{id, path}` 数组。正文示例为 `scenes/00000001.msgpack`，记录内 `id` 必须匹配。路径键从 00000001 分配，重排时尽量复用，文件名中没有页面标题或用户 ID。 |
| `assets` | 有序的 `{record, path}` 数组。`record` 为去掉 `data` 的资源对象。`path` 为 `assets/sha256/ab/` 加完整摘要，其中 `ab` 是摘要前两位。相同字节最多一项，逻辑 ID 各自独立。输出兼容 JSON 时恢复 Base64。 |
| `entryPoint` | 文稿为 `{slideId}`。模板为 `{slideId, exampleSlideIds}`，起始页和示例覆盖全部页面。场景为 `{sceneId, mode, anchor}`，`mode` 是 `scene` 或 `component`，`anchor` 为 `{x,y}`。根场景与单页包装的 `sceneId` 相同。组件插入时没有包装页。 |

预览是可丢弃的 WebP 缓存。`previews/cover.webp` 长边最多 1280 像素，`previews/slides/00000001.webp` 长边最多 384 像素。默认使用第一个公开页的初始画面，无法确认可见性或渲染器不可用时使用通用图标。关闭预览后，下次保存移除所有预览。Linux thumbnailer 和 Windows [IThumbnailProvider](https://learn.microsoft.com/en-us/windows/win32/shell/building-thumbnail-providers) 只读取嵌入封面，不启动放映。

扩展的原始字节放在 `extensions/lab/reference.bin` 这类路径下。命名空间 `lab` 由能力名 `lab`、`x-lab` 或 `extension:lab` 声明。路径仅含规范允许的小写 ASCII，分隔符为正斜杠。外部读写器应原样保留不认识的可选内容，无法保证无损写入时使用只读模式。

### 二进制约束与预算

- 每个结构条目只有一个 MessagePack 对象。map 键为不重复的 UTF-8 字符串，写入时按字节升序排列。数组保持原顺序。数值必须有限，整数在 ±(2⁵³−1) 内，非整数写 float64。其余值可为布尔、字符串或 null。原始媒体独立存放。禁止 MessagePack 二进制值、扩展类型、尾随对象和无效 UTF-8。
- 桌面上限为 100,000 项、64 MiB 中央目录、32 MiB 清单、128 MiB 单个结构、2 GiB 单个资源、8 GiB 解压总量、128 层嵌套。解压后超过 16 MiB 且压缩比超过 500 倍会拒绝。结构解码另有节点预算。
- 位图最多 64 × 1024² 像素，单边不超过 32768，编码字节最多 128 MiB。SVG 最多 16 MiB，字体最多 64 MiB，MP4 分块检查。禁止加密、分卷、自解压前缀、链接、设备、重复或重叠条目、路径逃逸与不匹配的本地头。
- 错误码包括 `INVALID_CONTAINER`、`KIND_MISMATCH`、`UNSUPPORTED_VERSION`、`UNSUPPORTED_FEATURE`、`LIMIT_EXCEEDED`、`UNSAFE_PATH`、`BAD_DIGEST`、`MISSING_DEPENDENCY`、`CONFLICT`、`WRITE_FAILED`。命令成功返回 0，失败返回非零。使用 `--json` 时结果走标准输出，诊断走标准错误。

## Git 工作流

### 按场景和步骤拆分

```sh
dzs unpack talk.dzs src --git
dzs locate src/project.deziro.json --op p01_001
dzs locate src/project.deziro.json --element el2 --scene main
dzs pack src rebuilt.dzs --json
dzs validate rebuilt.dzs --full
```

`src/project.deziro.json` 是入口。也可以用 `dzs convert talk.dzs talk.deziro.json --git` 指定入口名，在其旁生成 `talk.files/`。输入此入口时，编辑器与 CLI 自动读取配套文件。移动或重命名时请一并处理同名 `.files` 目录。导出仅创建新文件集。在编辑器打开文稿入口，按 **Ctrl+S** 直接回写源树。“另存为”创建独立容器并切换到副本。普通单文件 JSON 仍按原有方式另存。

保存会核对打开时的入口和源树，保留未改文件的时间戳及手工排版，只写有变化的记录和新增媒体，并移除已删除记录对应的文件。若其他程序改过源树，编辑器会拒绝覆盖。请先另存本地修改，再重开入口合并。写入出错时会尝试恢复已替换的文件。跨文件提交无法保证断电原子性，建议在大批量编辑前提交一次 Git。保存所用的临时备份需要文件系统支持硬链接。

| 编辑目标 | 位置 |
| --- | --- |
| 文稿 ID 和入口 | 入口的 `manifest.documentId` 与 `document.entryPoint` |
| 调整页序 | 入口的 `document.header.sections[].slideIds` |
| 页与数据 | `project.files/slides/<id>.json`、`project.files/datasets/<id>.json` |
| 场景初态和步骤顺序 | `project.files/scenes/main/scene.json` |
| 第一个步骤的时间线 | `project.files/scenes/main/steps/step_01.json` |
| 原始媒体 | `project.files/assets/sha256/<前两位>/<摘要>` |

文件路径由 ID 生成。含大写、非 ASCII、特殊字符或设备名的 ID 带摘要后缀，以避免跨平台路径冲突。入口中的 `storage` 保留容器内部编号。重排时只改顺序，保留 ID 与路径。图元和操作需按场景定位，`locate` 不会默认取第一个结果。在 `--asset ID` 查询中，`references` 统计资源字段的直接引用，`blob` 是文件路径。替换原始文件时，打包器重新计算内容摘要并保留逻辑 ID，共享该文件的所有记录同时更新。

常见富文本会拆为 `content.$richText`。例如下方的字号和颜色都可单独修改。样式数组保留 CSS 声明顺序，同名属性也能保留。不能精确还原的标记保留原字符串。

```json
{
  "content": {
    "$richText": [
      {"tag": "span", "style": [{"font-size": "24px"}, {"color": "#334455"}]},
      "示例",
      "</span>"
    ]
  }
}
```

源树不包含预览缓存。正式交付用默认打包命令重新生成封面和缩略图。`--no-previews` 会同时省略两者。禁止在源树内放置符号链接、硬链接和无关文件。建议在仓库级 `.gitattributes` 中将 `**/*.files/assets/**` 和 `**/*.files/extensions/**` 标为 `binary`。

### 单文件往返

```sh
dzs convert talk.dzs talk.deziro.json
dzs convert talk.deziro.json rebuilt.dzs
dzs validate rebuilt.dzs --full --json
```

将 `talk.deziro.json` 提交到 Git 即可。幻灯片、场景、数据、备注、动画和媒体仍在原来的 JSON 字段中。已存在的容器会在根级 `x-deziro-package` 中保存文稿 ID、入口、存储路径、可选扩展和预览。不会把整份 ZIP 或第二份正文塞进 JSON。来自模板或场景的 JSON 要转回原后缀 `.dzst` 或 `.dzss`。

- 直接编辑正文即可，不要修改 `documentHash`。转换时会重新计算正文摘要，发生变动后旧预览失效。结构、媒体和扩展按容器规则重新校验。整个文件通过校验后才替换目标。
- 只想追踪创作内容时，在两个方向都加 `--no-previews`，省去可再生的预览缓存。媒体和扩展字节仍在。若要保留预览，请省略该选项。
- 纯 JSON 经 `convert` 构建为 `.dzs` 后，未修改时转回原来的 JSON 模型，含 v1 单画布。同一份纯 JSON 的 CLI 构建使用内容确定的 ID。已有容器的 ID 随元数据保留。编辑器的「另存副本」仍会创建新身份。
- 往返按数据内容比较。JSON 的缩进、键顺序和数字写法可能规范化。第三方 ZIP 的压缩参数、注释、时间戳和无效预览不在保留范围。未知必需能力会报错。独立 JSON 文件最大 512 MiB，图片和扩展的 Base64 数据也计入。较大的项目建议按目录管理。

### 目录往返

使用空目录作为解包目标。下面的命令在存放样稿的目录中执行。Windows 和 Ubuntu 均使用独立命令行程序 `dzs`。

```sh
dzs inspect geometry.dzs --json
dzs unpack geometry.dzs report-src
dzs pack report-src rebuilt.dzs
dzs validate rebuilt.dzs --full --json
```

1. 将 `report-src` 加入 Git。`manifest.json` 和 `document.json` 保存清单、索引与入口，`slides`、`scenes`、`datasets` 内每项为独立 JSON。`assets` 与 `extensions` 保留原始字节。默认省略可再生预览。
2. 修改单页标题时，先在 `document.json` 中按 ID 找到它的文件。改变阅读顺序请编辑 `header.sections[].slideIds`。替换媒体可直接更新资产路径下的文件内容。同一路径的全部逻辑记录都会绑定新字节。
3. `pack` 保留类型、入口和文档身份，重算媒体摘要、路径及清单。输出文件放在源目录之外。无图形会话的测试可加 `--no-previews`。不要把 Git 元数据或链接放进解包目录。
4. 核对逻辑模型、各正文摘要和资源字节。ZIP 的压缩方式、时间戳和再生封面可能变化。使用 [Python 互操作测试](../scripts/dzs-interop.py) 独立验证编码。它也能在新目录生成异常样本。

```sh
python -m pip install msgpack==1.1.2
python scripts/dzs-interop.py ./build/dev --fixtures .tmp/diagnostic-examples
```

## 创建和抢救

```sh
dzs template geometry.dzs lab.dzst --preflight
dzs template geometry.dzs lab.dzst
dzs new --template lab.dzst talk.dzs
dzs extract minimal.dzs --scene ruler --preflight
dzs extract minimal.dzs --scene ruler detail.dzss
dzs extract minimal.dzs --scene ruler --elements marker --step 0 point.dzss
dzs salvage broken.dzs --preflight --json
dzs salvage broken.dzs recovered.dzs --json
```

模板默认只携带设计与占位符。加 `--examples` 才包含公开示例。选区可以使用 `--resolve expand` 扩展依赖、`--rebind '{"old":"new"}'` 重绑定或 `--resolve detach` 显式解除。先看预检结果，再决定是否继续。抢救时用 `--replace '{"asset-id":"replacement.png"}'` 指定替代媒体，文件名由本机操作者提供。抢救仅输出通过校验的页面，保留原件。

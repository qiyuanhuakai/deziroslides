# 用 dzs 做批量编辑和版式检查

先按[离线资源说明](library.md)安装相应示例包。使用 `dzs new blank.dzs` 创建空白文稿无需组件包。

## 用脚本创建可编辑对象

使用 `dzs run figure.lua --dry-run --visual --json` 预检，`dzs run figure.lua -o talk.dzs` 生成新文件。修改已有绑定前，先用 `dzs inspect talk.dzs --generators --json` 确认场景、绑定和源码摘要。参见 [Lua 创作](lua.md)、[包管理](packages.md)和 [MCP](mcp.md)。

运行 `dzs --help` 查看命令列表，`dzs apply --help` 和 `dzs mcp --help` 分别显示批处理参数与 MCP 配置。安装后请重新打开终端。

## 从可编辑示例开始

```sh
dzs new talk.dzs --example flow --language zh
dzs inspect talk.dzs --json
dzs validate talk.dzs --visual --width 1920 --height 1080 --json
dzs export talk.dzs show.html --reading --verify --json
```

`--example` 可选 `flow`、`comparison`、`curve`、`matrix`、`camera`、`summary`，也可使用[交互式讲解示例](interactive.md)中的 `sine`、`waves`、`sort`、`sortCompare`、`linear`、`tangent`、`rearrange`、`contours`、`gridRule`、`spring`、`vortex`、`layers`。`--language en` 创建英文内容。示例数据仅用于教学。运行 `dzs --skill-path` 找到配套指南与中英文示例。

## 本地组件包

运行 `dzs package --help` 查看打包、校验、安装、搜索和移除命令。可用 `dzs package search 标签 --json` 查找已安装的组件，`dzs package inspect 包名/导出名 --json` 读取输入定义。生成器需要单独授权。详见[组件包指南](packages.md)。

## 修改组件参数

在空目录执行 `dzs new demo.dzs --example sine --language zh`，再运行 `dzs inspect demo.dzs --parameters --json`。从 `components` 中读取场景、实例、当前值、来源和范围。把下列数组保存为 `set.json`。

```json
[{"type":"set_parameter","scene_id":"scene","instance_id":"model","parameter_id":"amplitude","value":1.6}]
```

```sh
dzs apply demo.dzs changed.dzs --commands set.json --json
dzs inspect changed.dzs --parameters --json
dzs export changed.dzs demo.html --preflight --json
```

这个改动覆盖当前实例的振幅。插入现有文稿的示例可能使用不同的 ID，请用实际查询结果填充命令。

## 预览和重建排序步骤

把下列请求保存为 `insert.json`。当有重复值时，显式的记录 ID 能让颜色和标注跟着原记录移动。

```json
{"scene_id":"scene","input":[0,3,1,3,2],"route":"brief"}
```

```sh
dzs new items.dzs --example sort --language en
dzs inspect items.dzs --algorithms --json
dzs algorithm items.dzs --request insert.json --dry-run --json --allow-generator
dzs algorithm items.dzs next.dzs --request insert.json --json --allow-generator
```

`brief` 按轮次停顿，`full` 按事件停顿。可以把第二个 3 写成 `{"id":"C","value":3}`，其中 `C` 来自原记录。`algorithm` 只写新文件。若 `requires_review` 为真，保留原稿，请作者在编辑器中比较候选。外部事件序列使用 `kind: "trace"` 和与输入匹配的 `events`。

## 从规则生成图形

下例把稳定分组示例中的 12 个数字固化为独立图形，保留动作。把请求保存为 `detach.json`。

```json
{"generator_id":"samples","freeze":true}
```

```sh
dzs new grid.dzs --example gridRule --language zh
dzs inspect grid.dzs --generators --json
dzs generate grid.dzs --request detach.json --dry-run --json
dzs generate grid.dzs editable.dzs --request detach.json --json
```

要从头生成一排五个数字，可把 `detach.json` 换成保存了下列请求的 `row.json`，并指定一个新的输出文件名。多页文稿要加上 `scene_id`。

```json
{
  "generator_id": "points",
  "rule": {
    "kind": "repeat",
    "series": {"count": 5, "start": 1, "step": 1},
    "frame": {"x": 80, "y": 82, "w": 480, "h": 90},
    "template": {"size": 52, "text": "{{value}}"}
  },
  "animate": false
}
```

`kind` 支持 `grid`、`repeat`、`bars`、`graph`、`curve` 和 `field`。更新既有规则时先读 `generators`，按原标识修改 `rule`。`--dry-run` 返回成员值与位置（`ports`）、动作（`events`）、待解除的绑定数量（`releases`，固化时）和审阅状态。若 `requires_review` 为真，交由作者在编辑器中核对。`generate` 不覆盖原稿。

## 用 Git 管理可编辑源文件

图片较多或动画较长时，建议用 `--git`。以下命令从一个容器创建新的编辑目录，查找操作和图元，再从目录生成交付文件。

```sh
dzs unpack talk.dzs src --git
dzs locate src/project.deziro.json --op p01_001
dzs locate src/project.deziro.json --scene main --element el2
dzs validate src/project.deziro.json --full
dzs pack src rebuilt.dzs --json
```

- 在编辑器打开 `src/project.deziro.json`，按 Ctrl+S 增量回写。若外部修改引发冲突，先另存副本，再重新打开入口。
- 一起提交 `src/project.deziro.json` 和 `src/project.files/`。页面、场景和数据按 ID 命名，每个步骤单独一个 JSON 文件。图片保存在 `assets/sha256/` 下。富文本的 `content.$richText` 保留标签及文本顺序，`style` 数组中每项是一条 CSS 声明。
- `locate` 返回全部匹配的文件、场景、步骤及 JSON Pointer。使用 `--asset ID` 可查资源记录、原始文件和 `assetId` / `logoId` 引用。场景内的图元和操作 ID 可以在别的场景重复。
- 同一目录内也可执行 `dzs convert talk.dzs talk.deziro.json --git`，同时生成 `talk.files/`。还原用 `dzs convert talk.deziro.json rebuilt.dzs`。导出只创建新文件集，避免覆盖本地修改。
- 源树省略预览。正式打包时保留默认渲染，检查 `previews` 与 `hasCover`。加 `--no-previews` 会跳过封面和缩略图，适合只做结构检查。

### 自包含单文件

```sh
dzs convert talk.dzs talk.deziro.json
dzs convert talk.deziro.json rebuilt.dzs
dzs validate rebuilt.dzs --full
```

同样适用于 `.dzst` 和 `.dzss`，转回时请用原后缀。保留根级 `x-deziro-package`，直接修改正文。原有文稿 ID、入口、媒体和可选扩展会保留。若不想提交预览，在两个方向都加 `--no-previews`。独立 JSON 超过 512 MiB 时用 `dzs unpack` 和 `dzs pack` 按目录管理。JSON 的格式与 ZIP 的压缩字节可能变化。

## 在交付前拦截版式问题

```sh
dzs validate talk.dzs --full --json
dzs validate talk.dzs --layout --min-font-size 12pt --json
dzs validate talk.dzs --layout --pages 1,3-5 --states final --json
dzs export talk.dzs review.png --pages 3 --states final --headless
```

- `--full` 检查结构、引用与媒体。只做结构校验时不启动浏览器。
- `--layout` 对当前内容重新求值与排版。默认检查当前公开路线上的各个演示停顿，包括每次点击后的稳定画面。可指定 `--route`、`--pages`、`--states`、`--include-hidden` 或 `--supplements`。按停顿检查无法覆盖动画途中的每一帧。可用 `export --position-ms` 另取关键帧。
- `--min-font-size` 自动启用版式检查。默认单位为 CSS px，12pt 等于 16px。阈值取富文本和自动缩字后的文本字号，不含视口缩放、相机远近或对象变换。未设置阈值时不作最小字号限制。
- 缺失字体、内容溢出、图元越界、文本相交、字号过小等问题会使退出码为 1。标准输出中的 `layout.issues` 标出页码、步骤、场景和相关对象。文本相交依据后端实测的文字区域估算，可能包含有意叠印。字体检查不能证明每个字符都有字形。
- 解析失败、无可用浏览器等执行错误同样返回非零退出码。`--json` 将这些错误写到标准错误流。不要只检查 stdout 是否非空。
- 原生版式检查与导出会先试画文字。遇到 `TEXT_RENDERER_UNAVAILABLE`，请检查系统字体。Linux 还需要 Pango 和 Cairo。单独运行 `validate --full` 仍可检查文件结构。
- `--target auto`（默认）与 `--target native` 都使用 MyGo 离屏绘制，无需图形会话。用 `--target html` 单独检查网页。网页路径需要 Chromium、Chrome 或 Edge，`DZS_BROWSER` 可指定可执行文件的绝对路径。无法启动时明确报错。CI 建议固定字体与浏览器版本。
- `--visual` 增加过渡的 25%、50%、75%、关键帧、极值和可能碰撞时刻，并抽查全景、聚焦和配对。`--min-projected-size 16` 衡量视口中实际投影后的字号。可用 `--pages 1 --elements title,footer` 限定对象。`--progress-json` 将进度写到标准错误，Ctrl+C 取消。
- `layout.renderer`、`fallback` 与 `viewport` 标明本次检查条件。`block` 会拦截提交，`review` 需人工判断，`advice` 给出建议。`ignored` 记录作者确认的例外。关注 `samplingLimited`、`manual` 和 `unavailable`，采样通过只覆盖本次检查的画面。

## 任务范围与审阅

```sh
dzs apply talk.dzs --commands changes.json --mode suggest --visual --json
dzs apply talk.dzs --commands changes.json --mode proposal --task task.json --json
dzs apply talk.dzs revised.dzs --commands changes.json --mode direct --task task.json --visual --json
```

三行是独立示例。`changes.json` 和 `task.json` 可以分别采用以下内容。

```json
[{"type":"update_base_element","scene_id":"scene","element_id":"footer","patch":{"content":"每次交接都需要确认。"}}]
```

```json
{"scope":{"scene_ids":["scene"],"element_ids":["footer"],"properties":["text"]},"task_constraints":{"preserve_layout":true},"reason":"说明交接要求"}
```

`suggest` 只分析。`proposal` 创建可在同一用户环境的桌面应用中续审的本地提案。两者都省略输出路径。`direct` 写入新的文稿。无任务的旧式批处理默认直接编辑。绑定任务而未指定模式时，跨范围重构可能转为待审。以 `mode`、`written` 和 `proposal_id` 判断结果。`--dry-run` 不创建文件或持久提案。

人工编辑记录来源，只有作者明确设置的保护才会限制后续修改。`preferred` 集中说明调整过的优先保留项。检查 `applied` 和 `skipped`，跳过项含字段路径和影响链。命令可以用 `required:true` 标记必需，或用 `depends_on:[0]` 指定依赖的前置命令。前置项失败时整批回滚。输入快照或 Git 源树被其他写入改变后，请合并差异再重试。

## 只修改目标范围

运行 `dzs commands` 查看当前安装版支持的命令。`dzs commands edit_text_range --json` 返回机器可读的字段约定。它们可以离线使用，无需先启动 MCP。

以下示例将标题的第一个单词换为 `Equal`，再把下方标记的终点从 1146 调整到 1050。将数组保存为 `edits.json`，从仓库根目录运行下方命令。任一预期值已过期时，整批修改失败。

```json
[
  {
    "type": "edit_text_range",
    "scene_id": "pace",
    "element_id": "headline",
    "start": 0,
    "end": 4,
    "expected": "Same",
    "replacement": "Equal"
  },
  {
    "type": "edit_timeline",
    "scene_id": "pace",
    "step_id": "run",
    "action_id": "smoothMotion",
    "operation": "patch_key",
    "key_time": 1,
    "expected": 1146,
    "patch": {
      "value": 1050
    }
  }
]
```

```sh
dzs apply examples/keyframes.deziro.json review.deziro.json --commands edits.json --json
dzs validate review.deziro.json --layout --json
```

文字范围以可见文本的 Unicode 码点计数，从 0 开始，包含起点且不含终点。`expected` 填写原文。关键帧的 `key_time` 使用 0 到 1 的动作内进度，`expected` 可校验该时刻的原属性值。整稿文本或字体替换使用 `replace_text` 与 `replace_font`。更多对象见 [MCP](mcp.md)。

## 用脚本生成命令

`apply` 接受 UTF-8 JSON 数组、仅含 `commands` 字段的对象或逐行 JSON 命令。可从 `--commands edits.json` 或 `--commands -` 读取。命令使用 MCP 的对象字段，逐条指定 `slide_id` 或 `scene_id`，不依赖当前选择。输入总量上限为 128 MiB，整批在内存中执行。循环、条件和数据读取由调用方处理。

下面的 Python 示例从仓库根目录运行。每条命令修改一页的导航标题。所有命令组成一次事务，整批修改完成后再检查排版。

```python
import json
import subprocess

ids = ["start", "measure", "density", "threshold", "scale"]
commands = [
    {"type": "update_slide", "slide_id": slide_id,
     "patch": {"title": f"Section {number}"}}
    for number, slide_id in enumerate(ids, start=1)
]
result = subprocess.run(
    ["dzs", "apply", "examples/dzs/geometry.dzs", "report.dzs",
     "--commands", "-", "--min-font-size", "12pt", "--json"],
    input=json.dumps(commands), capture_output=True, encoding="utf-8"
)
if result.returncode:
    raise RuntimeError(result.stdout or result.stderr)
report = json.loads(result.stdout)
print(report["applied"], report["skipped"])
```

默认保留作者的布局锁，检查报告中的 `skipped` 可了解跳过的字段。使用 `--dry-run` 可只检查候选文稿，此时可以省略输出路径。失败命令的 `command_index` 从 0 开始。整批成功才写新文件，已有输出需显式传入 `--overwrite`，不能覆盖输入。输出可为 `.dzs` 或 `.deziro.json`，不复制旧预览。

## 选择 MCP 会话

需要持续读取、校验修订或撤销时，使用 [dzs mcp](mcp.md)。默认会话在内存中编辑。先查 `get_capabilities` 和 `get_authoring_context`，再用 `preflight_changes`、`inspect_visuals`、`apply_changes` 或 `create_proposal`。已有 `validate_commands`、`mutate_scene` 与 `validate_layout` 客户端可以继续工作。需要共享窗口时显式指定 `--gui`。

## 导出与录制

```sh
dzs export talk.dzs site --folder --reading --verify --json
dzs export talk.dzs review.pptx --pptx-mode editable --preflight --detailed --json
dzs export talk.dzs review.pptx --pptx-mode editable --headless --json
dzs export talk.dzs steps.pptx --pptx-mode motion --pptx-morph off --json
dzs export talk.dzs board.pptx --pptx-mode editable --pptx-views layout --json
dzs export talk.dzs focus.pptx --pptx-mode motion --pptx-views sequential --json
dzs export talk.dzs clip.mp4 --resolution 1080p --fps 30 --hold-ms 1500
dzs export talk.dzs frames --sequence --transparent --fps 60
dzs inspect talk.dzs --recordings --json
```

导出 PPTX 时，普通页的多次单击会保留在同一页，`--pptx-mode motion` 会把分步场景展开。命令行对含普通页动画的文稿默认使用 `editable`，其他情况使用 `image`。若只需画面，指定 `--pptx-mode image`。HTML 和 PPTX 默认省略演讲备注，加 `--notes` 才会包含。

多视图页在 `editable` 和 `motion` 下默认保留原布局和步骤。`--pptx-views sequential` 按栏依次导出各自的完整步骤。配合 `--states final` 可只导出每栏末态。显式指定 `--pptx-views` 时，未指定的模式默认为 `editable`。在 MCP 中使用 `pptx_views`，可取 `layout` 或 `sequential`。

单独指定 `--hold-ms` 会使用固定停留，配合 `--timing rehearsal` 时只填补缺失的排练用时。

`--preflight` 预估内容、限制和时长。`--detailed` 对可编辑 PPTX 执行对象测量。`--renderer auto`（默认）和 `--renderer mygo` 使用 MyGo。PDF 页面以位图保留外观，另附搜索文本层。用 `--renderer web` 可显式选用外部浏览器渲染。导出 HTML 时会尝试用已安装的浏览器试播，缺少浏览器时报告未验证。加 `--verify` 后试播必须成功。目录输出需使用新目录。MP4 和 PPTX 内嵌视频需要可用的 FFmpeg，PNG 序列无需视频编码器。旁白、激光和批注均需单独选择。`dzs export --help` 列出时间范围、录制片段与后端参数。

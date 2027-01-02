# Lua 创作与复验

`dzs run` 把 UTF-8 的 Lua 文本编译成可编辑的页面、对象和动作。主机只在明确的创作请求中启动独立工作进程。打开稿件、预览已生成的步骤和导出普通放映不执行作者源码。旧脚本生成的文稿可以继续编辑。遇到 `unsupported_script_language` 时使用旧稿作为输入，或者把创作逻辑改写成 Lua。

## 画一条曲线

将下面的 UTF-8 文本保存为 `figure.lua`。空白创建与普通曲线不依赖组件包。

```lua
local scene = dzs.scene("harmonics")
local a = scene:parameter {
    id = "amplitude", label = "振幅", kind = "number",
    default = 0.30, min = 0, max = 1, mode = "rebuild"
}

local path = scene:curve {
    id = "orbit", samples = 512, closed = true,
    range = {0, 2 * math.pi}, stroke = "#61DAFB", width = 3,
    point = function(t)
        return math.cos(t) + a * math.cos(6 * t),
               math.sin(t) + a * math.sin(6 * t)
    end
}
path:draw { id = "trace", duration_ms = 2400 }
```

```sh
dzs run figure.lua --dry-run --visual --json
dzs run figure.lua -o figure.dzs
dzs inspect figure.dzs --generators --json
dzs export figure.dzs figure.html
```

`dzs.scene("harmonics")` 选择场景。`scene:parameter` 的 `amplitude` 是重建参数。`scene:curve` 在半开区间采 512 个点，闭合一条路径。`path:draw` 创建一条 2,400 毫秒的入场动作。若要手动调色或改时长，可以直接编辑这两个对象。

修改振幅时，在 `params.json` 写入 `{"amplitude":0.45}`，从 `inspect` 的 `authoring` 中取出同一场景、同一绑定的 `source_digest`，替换下方的 `HASH`。

```sh
dzs run figure.lua --input figure.dzs --scene harmonics --binding-id script --source-digest HASH --params params.json --dry-run --visual --json
dzs run figure.lua --input figure.dzs --scene harmonics --binding-id script --source-digest HASH --params params.json -o amended.dzs
```

两条命令各自执行一次。`-o` 校验后原子写入新文件。`--dry-run` 不写稿。`preserved` 列出保留的人工字段。源码和手调都改变同一字段、成员消失或身份含义变化时，先检查 `requires_review` 和 `conflicts`。原稿仍可继续使用。

## 数据与组件

```sh
dzs run examples/lua/groups.lua --data examples/lua/results.json -o groups.dzs
```

[分组示例](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/lua/groups.lua)只通过数据集 ID 选择[这份示意表](https://github.com/qiyuanhuakai/deziroslides/blob/main/examples/lua/results.json)。`key` 指向唯一行键列。`scene:batch` 把图元映射到列，`:bind` 接受有类型约束的列表达式，`:select` 按角色、分组和命中数修改样式。`step_id` 默认选出在该步首次引入的对象（`when="introduced"`）。要选出该步还能看见的对象，写 `when="visible"`。下面的例子用播放核心在 `travel` 步的 500 ms 处取样，选取中心落在给定矩形里的点并改色。

```lua
s:select{
  role="data-point", step_id="travel", when="visible",
  region={space="local", ms=500, x=120, y=60, w=200, h=100},
  min=1, max=20
}:style{fill="#2376e5"}
```

- `local` 使用页面坐标，单位为像素。普通对象取投影后的中心，批量图元取经过图层变换的锚点。矩形包含边界。不指定步骤时只允许 `ms=0`，按初始坐标选择。
- `visible` 检查该时刻的对象存在性与透明度，包含前几步留下的对象，不做遮挡检测。无矩形时用 `at_ms` 指定时刻，省略则取步末。指定矩形时 `ms` 必填，两个时间必须一致。时间从本步开始算，超出步长会报错。
- 只读取当前绑定在这条命令之前生成的内容。预检冻结命中键，报告数量和样例。取样决定改哪些成员，改色或移动仍然作用于成员定义。若只在某一时刻改动，使用时刻编辑命令。
- 每次生成最多取样 24 帧，累计检查的记录和批量成员数上限为 1,048,576。默认至少命中一个，允许空集时写 `min=0`。

`--data FILE` 只为这次构建提供一张外部表，生成结果保留绘制需要的列。继续重建时还要提供该表。`--datasets ID,...` 允许使用输入文稿中已存在的指定数据集。`inspect_dataset` 默认只返回列定义和统计。只有在确实需要时再加 `sample`，最多五行。

`scene:component` 可以引用[本地组件包](packages.md)。CLI 的 `--allow-package org.example/export` 允许读取特定组件。需要执行生成器时另加 `--allow-generator`。脚本不能自行扩大权限、读取文件或安装包。`dzs.compute` 可以命名纯计算节点。闭包会在新的隔离状态中重新计算。宿主只在同一授权任务中复用输入版本和运算内容完全相符的列管道与映射。

## 通过 MCP 预览和提交

在已有的可写输出目录旁启动 `dzs mcp --allow-lua --lua-source figure=figure.lua --output-dir out`。实际路径由启动者提供。以下是工具参数。先用 `get_capabilities({"detail":"summary"})` 取得文稿 ID 和修订。示例中的占位符与修订号需替换。

**preview_lua**

```json
{
  "document_id": "DOCUMENT",
  "expected_revision": 1,
  "new_document": true,
  "language": "lua",
  "source_ref": "figure",
  "mode": "direct",
  "checks": ["layout", "visibility", "animation", "data_binding"],
  "repair": "safe"
}
```

只能在未保存、未编辑的初始空白会话使用 `new_document`。改已有稿时指定 `scene_id`，重建时同时带 `binding_id` 和 `source_digest`。源码三选一，可以传 `source` 文本、传预先授权的 `source_ref`，也可以传 `replace_lines`（含首尾、从 1 起的 `first` 和 `last` 以及 `text`）。读取和行替换需要单独授权 `--read-lua harmonics/script`，再用 `get_lua_source` 指定文稿、修订、场景和绑定。一般发现接口省略作者源码。`--allow-package REF` 与 `--allow-generator REF` 按组件分别授予，后者授权该组件运行生成器。

**inspect_visuals**

```json
{
  "preflight_id": "TICKET",
  "scene_id": "harmonics",
  "frames": [
    {"step_index": 1, "position_ms": 0},
    {"step_index": 1, "position_ms": 1200},
    {"step_index": 1, "position_ms": 2400}
  ]
}
```

一批最多 24 帧。`step_index` 为 0 时取基础状态。可用 `step_id` 代替序号。检查 `capture_target` 和 `diff`，每张图核对后都用 `release_preview` 释放 `preview_id`。`image_changed` 反映画面文件是否不同，`bounds_changed` 反映投影边界变化。自动检查最多采样 18 个时刻。`repair=safe` 只尝试移动显式标记 `movable=true`、位置固定、无人工覆盖的独立标签，最多三次，每次都复查邻近采样。未采样的区间、连线语义和结论仍需人工判断。

**apply_changes**

```json
{
  "document_id": "DOCUMENT",
  "expected_revision": 1,
  "preflight_id": "TICKET",
  "request_id": "curve-write-1"
}
```

先核对 `ready`、`requires_review` 和检查结果。提交复用候选。`suggest` 只给出建议，`proposal` 使用相同参数调用 `create_proposal`，等待本地作者决定。连接中断时通过 `get_change_status` 查原请求。修订或授权变化时，按 `get_authoring_context` 的 `since_revision` 重读变化范围，结束失效任务并重新预览。确认当前文稿后用 `save_as` 保存新文件。参见 [MCP 会话](mcp.md)。

## 版本控制与限制

- Git 源稿将作者脚本分离到 `scenes/<scene>/sources/<binding>.lua`。只编辑文本会标记 `pending_rebuild`。重新打开时仍展示上一次生成的对象。包内生成器保留来源引用。
- 单份源码上限 256 KiB。单条曲线最多 32,768 个采样点，一次请求总计 100,000 个点、8,192 项创作操作。解释器还限制指令数、内存与时间。用 `get_capabilities` 查看本机有效预算。`--seed` 接受无符号 32 位整数。禁止动态装载和系统库。
- `DZS_DISABLE_LUA=1` 禁用 Lua。`DZS_DISABLE_GENERATORS=1` 单独禁用包内生成器。`DZS_DISABLE_AUTHORING=1` 单独禁用创作。`DZS_DISABLE_PLAYBACK_LUA=1` 单独禁用[放映时按输入重新计算](playback-controls.md)。普通编辑与已存结果继续可用。

# 用 dzs 做批量编辑和版式检查

运行 `dzs --help` 查看命令列表，`dzs apply --help` 和 `dzs mcp --help` 分别显示批处理参数与 MCP 配置。安装后请重新打开终端。

## 在交付前拦截版式问题

```sh
dzs validate talk.dzs --full --json
dzs validate talk.dzs --layout --min-font-size 12pt --json
dzs validate talk.dzs --layout --pages 1,3-5 --states final --json
dzs export talk.dzs review.png --pages 3 --states final --headless
```

- `--full` 检查结构、引用与媒体。只做结构校验时不启动浏览器。
- `--layout` 在独立的无头浏览器里重新排版。默认检查当前公开路线上的各个演示停顿，包括每次点击后的稳定画面。可指定 `--route`、`--pages`、`--states`、`--include-hidden` 或 `--supplements`。按停顿检查无法覆盖动画途中的每一帧。可用 `export --position-ms` 另取关键帧。
- `--min-font-size` 自动启用版式检查。默认单位为 CSS px，12pt 等于 16px。阈值取富文本和自动缩字后的文本字号，不含视口缩放、相机远近或对象变换。未设置阈值时不作最小字号限制。
- 缺失字体、内容溢出、图元越界、文本相交、字号过小等问题会使退出码为 1。标准输出中的 `layout.issues` 标出页码、步骤、场景和相关对象。文本相交依据浏览器文字矩形估算，可能包含有意叠印。字体检查不能证明每个字符都有字形。
- 解析失败、无可用浏览器等执行错误同样返回非零退出码。`--json` 将这些错误写到标准错误流。不要只检查 stdout 是否非空。
- `--layout` 与 `export --headless` 使用 Chromium、Chrome 或 Edge。可通过环境变量 `DZS_BROWSER` 指定可执行文件的绝对路径。无需启动桌面、Xvfb、Node 或编辑器。浏览器需要能正常启动并访问本机回环地址。没有浏览器时校验会失败，不会改用旧缩略图。CI 应固定浏览器版本和字体。相同文字在不同系统上可能有不同的宽度。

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

需要持续读取、校验修订或撤销时，使用 [dzs mcp](mcp.md)。默认会话只在内存中编辑。调用 `validate_commands` 预检，再用相同修订号一次 `mutate_scene` 提交一批相关修改。调用 `validate_layout` 检查当前修订，核对 `ok` 和 `layout.issues` 后再保存。需要共享窗口时显式指定 `--gui`。

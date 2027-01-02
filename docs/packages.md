# 本地组件包与独立动画库

## 选择接口

| 入口 | 用途 | 运行时依赖 |
| --- | --- | --- |
| `core` | 构建场景、检查输入、按事件或时间采样 | 无 UI、ZIP 和 Lua |
| `core/batch` | 按列构造图元，按稳定行键选择、命中与更新 | 纯数据 |
| `dzsp` | 从内存、文件或 `fs.FS` 校验与加载包 | ZIP，无 Lua |
| `luaext` | 在宿主授权范围内执行一次生成任务 | `luahost` 和 MoeLua 0.1.6 |
| `player` | 打开完整 DZS 文稿，遍历页面与路线 | 文稿容器及放映引擎 |

`scene.v1` 是独立动画的 JSON 数据。`.dzsp` 是不可变组件包。`.dzs` 还保存页面、演讲步骤、备注和文稿级资源。生成结果可以脱离扩展包播放。更换输入并重新运行专用算法需要原始授权和对应版本的包。

## 使用组件

以下命令在源码仓库根目录运行。示例源在 `examples/extensions/leaf`。当前目录中的输出文件必须尚未存在。

```sh
dzs package pack examples/extensions/leaf --out leaves.dzsp
dzs package verify leaves.dzsp
dzs package install leaves.dzsp
dzs package search 标签
dzs package inspect org.deziro.leaves/leaf-reveal --guide
dzs package build org.deziro.leaves/leaf-reveal --input examples/extensions/leaf-input.json --out scene.json --allow-generator
dzs package remove org.deziro.leaves
```

`list` 仅使用规则，接受 `leaves` 与 `gap`。`leaf-reveal` 额外接受 `group_size`，按输入顺序成组显示标签。在示例中第一步出现 A 和 B，第二步出现 C。回到第一步时 C 消失。ID 重复、未知字段、空标签 ID 或无效组大小会在运行 Lua 之前被拒绝。

安装目录默认为用户配置目录的 `DeziroSlides/packages`。设置 `DZS_PACKAGE_DIR` 为绝对路径可隔离另一份目录。`list` 列出所有版本，`search --versions` 可区分已安装的不同版本。默认优先选择最高稳定版本，已知确切版本时用 `包名@版本/导出名`。`remove` 每次只删除一个版本，会保护仍有其他包依赖的版本。`clean` 仅清理目录中未被索引引用、文件名和摘要一致的安装载荷。

## 在独立的 Go 项目中使用

可以在根目录运行 `go run scripts/check-client.go`。该检查把当前接口打包到临时文件源，在仓库外使用单独的模块缓存编译 `examples/go-client`。它检查实际依赖，比较文件与 `go:embed` 的输出，移除组件包后启动另一个进程回放。执行前应通过 Go 模块缓存提供根模块锁定的 `golang.org/x/mod` 和 `github.com/yuchanns/moelua`。示例模块的 `v0.5.0` 是接口目标，本地检查不需要发布对应标签。

```go
func render(ctx context.Context, raw []byte, input core.Object) (core.Snapshot, error) {
    e := core.New()
    defer e.Close()
    p, err := dzsp.Open(bytes.NewReader(raw), int64(len(raw)), dzsp.DataOnly())
    if err != nil { return core.Snapshot{}, err }
    defer p.Close()
    h, err := dzsp.Mount(ctx, e, p, dzsp.Options{})
    if err != nil { return core.Snapshot{}, err }
    defer h.Close()
    scene, err := e.Build(ctx, "org.deziro.leaves/list", input)
    if err != nil { return core.Snapshot{}, err }
    defer scene.Close()
    return scene.Bake(ctx, core.Portable)
}
```

`Open` 读取受限的完整副本，返回后调用者可关闭源文件。`Mount` 只使用参数中的依赖。重复挂载相同内容和授权会共享注册，关闭最后一个句柄后不再接受新建。`Mount.Wait(ctx)` 等待构建和场景释放。`Engine.Close` 取消任务并等待完成，随后关闭仍然活跃的场景。可信的 `core.Generator` 在调用者进程中运行，必须遵守取消信号。包文件不能动态装载 Go 代码。

`Snapshot.Bytes` 生成可独立存放的数据。`core.Decode` 重新校验并打开。`Scene.Step(0)` 为初始画面。`Sample(ctx, step, t, inputs)` 的时间范围为 0 到 1。`Seek` 精确定位到指定事件，即使多个事件在同一时刻发生也能区分。`Frame.Pose` 读取已应用变化的图元，`Cell` 返回的存在标志可区分未计算、缺失值和零，`Mark` 按行键取批量图元。资源通过 `Scene.Resource` 按内容摘要读取。

`Inspect` 列出目标能力、资源、降级和阻塞项。`Portable` 保留可移植行为。`Standard` 使用已存的交互结果并去掉处理器源码。`Interactive` 要求每个处理器均可独立公开。未声明资源、禁止分发的资源和仅限宿主实现的行为会阻止可移植交付。

## 编写 DZSP v1

包是 ZIP，根目录必须有 UTF-8 的 `manifest.json`、许可证和覆盖清单及全部载荷的 `checksums.json`。打包器可自动生成校验和文件。路径以 `/` 分隔，段名使用英文字母、数字、下划线、点和连字符，不能使用符号链接、设备名和大小写冲突的路径。可本地化的内容放在显示名和说明中。

- `id` 为命名空间，`version` 为三段语义版本。依赖可以是精确版本或 `[1.0.0,2.0.0)`。锁定记录包含所有传递版本和摘要，缺失时不自动切换版本。
- 包级 `requires.capabilities` 缺失会阻止挂载。导出级缺失只禁用对应操作。已保留的结果不要求重新挂载。
- 每个导出声明稳定 ID、类别、输入 Schema、输出类型或 Schema、可移植策略和文件。`uses` 按 `path`、`kind` 声明额外素材、说明、测试、数据或样式。图片可附 `credit`、`license` 与 `no_redistribution`。交付时只保留实际引用的图片。
- Schema 使用封闭记录、数组和标量。支持 `required`、`default`、`enum`、`minimum`、`maximum`、`minItems`、`maxItems`、`minLength`、`maxLength`，数组可用 `uniqueBy` 限定稳定键，字符串可用 `key` 要求合法键。`title`、`description`、`unit` 和 `live` 是宿主提示。
- 静态组件可直接使用 `scene.v1` 数据。`rules.v1` 的 `result` 为输出模板。`$field` 读取声明的标量，列表内的 `$each` 对输入数组逐项应用 `template`，`as` 为局部记录名，`index` 从零开始。`$op` 和 `args` 只接受已登记的标量操作。解析阶段检查每条分支的输入类型，运行时另限工作量与输出体积。

## 授权、隔离与故障

包摘要说明内容是否相同。用 `install --catalog FILE` 时另验证应用信任密钥对目录的签名、时效和载荷记录。直接导入的包标记为本地来源。手册、示例和预览都属于非可信数据。

默认数据模式不执行 Lua。生成任务须显式选择 `AllowExtensions`，注入 `luaext.Session`，并由宿主为包、导出、源码、参数和任务范围创建 `GrantFor`。CLI 的 `--allow-generator` 仅授权这一次构建。子进程接收参数副本，返回局部场景。生成器不能访问文稿、文件系统或其他实例。应用不会从包中启动外部程序。独立程序若使用 `luahost.Process`，应在 `main` 开头调用 `luahost.ServeWorker`，如 `examples/go-client/generate` 所示。

单次限制包括 256 KiB 源码、各 6 MiB 的输入输出、800 万条指令、48 MiB VM 计数和 2.5 秒解释时间。外层任务另有总时间、输出、调用和次数限制。VM 计数只覆盖 VM 自己统计的分配。`DZS_DISABLE_GENERATORS=1` 关闭包生成器，`DZS_DISABLE_LUA=1` 关闭所有 Lua 执行入口。旧场景仍可回放。

`invalid_package` 表示包结构或内容有误。`missing_dependency`、`unsupported_capability` 和 `export_conflict` 分别指依赖不可用、宿主能力缺失和绑定冲突。`permission_denied`、`source_changed` 需要宿主重新核对授权。`budget_exceeded`、`invalid_output` 和 `not_portable` 都不会产生部分交付。

## 随稿交付控件

`org.deziro.data-visualization/threshold` 提供可选的阈值处理器。生成内容与交付脚本需要分别审阅。参见[放映时按输入重新计算](playback-controls.md)，其中包括 CLI、授权、降级及隔离限制。

## 直接生成可编辑文稿

`dzs package build` 的 `--out` 同时支持纯场景 `.json` 和新演示文稿 `.dzs`。后者默认带预览，可加 `--no-previews` 跳过。参见[字符卡片与矩阵回放](recorded-events.md)。

带有记录数组的输入还支持 [CSV、TSV 和 JSONL](visual-stories.md)。使用 `--table FIELD=FILE` 并从参数 JSON 中省略该字段。

## 文件校验

[清单 Schema](https://github.com/qiyuanhuakai/deziroslides/blob/main/schema/dzsp.schema.json) 和[参数 Schema](https://github.com/qiyuanhuakai/deziroslides/blob/main/schema/dzsp-input.schema.json) 用于编辑器的结构检查。导出项的 `sample` 可指向独立输入示例，安装前会检查它是否符合该条目的参数声明。路径安全、解压限额、摘要、依赖、角色与能力仍须用 `dzs package verify` 检查。参见[资源包、模板与组件提取](library.md)。

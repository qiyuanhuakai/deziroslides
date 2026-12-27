# 内存和绘制诊断

[English](#english) · [画布操作](workspaces.md) · [返回首页](../README.md)

在「设置 → 性能诊断」中单击「记录操作」，完成切页、编辑、试播或保存。再次打开诊断，停止记录，选择「复制诊断数据」。记录只在本机进行，保留最近 90 个采样点（每 2 秒一次）和 240 帧绘制记录。报告包含画布尺寸、显示比例、工作区、文稿规模和计数，不含文稿正文、素材名、路径或截图。记录停止后不逐帧采集。

## 怎么读这些数

- **进程**　Windows 任务管理器中的私有工作集反映进程独占的驻留页。总工作集还包含共享页。私有提交量包括已提交但当前没有驻留的页。Linux 可读取 RSS、PSS 和私有驻留量时分列显示。没有可靠读数的项留空。
- **Go 运行时**　最近一次垃圾回收后的存活量、当前分配量、仍由运行时保留的内存口径不同。释放引用后，可复用的页可能稍后才会退还给系统。判断持续增长时要比较多次相同操作后、相同空闲时长的读数。
- **图片和缓存**　按内容和所需尺寸共享解码结果。使用中的、可淘汰的和正在分配的资源分开计数。当前绘制仍引用的资源会保留。后台按使用时间回收冷项，同一轮切页里复用过的内容保留得较久。超出预算时优先减少预取并逐出冷项。高分辨率原图仍可用于裁切和导出。
- **边界**　缓存字节含估算值，部分已计入 Go 和进程内存。GPU 驱动、系统绘制表面、原生字体、JS 运行时及硬件编解码器无法逐项精确归属。这些数字会重叠，不能相加。计时描述编辑器处理一次绘制所花的时间，无法代表显示器实际点亮的时间。

## 对照测试

Windows x64，Core Ultra 9 275HX，64 GB，Intel 核显与 GeForce RTX 5080 Laptop GPU。显示缩放 150%，窗口内容区 1706 × 969 逻辑像素。两版均用 Go 1.27.5 构建，在独立配置目录中运行隐藏的 MyGo 窗口并请求真实绘制。脚本没有记录最终由哪块显卡执行绘制。

下表为 Windows 私有工作集，每组 3 次新进程的中位数，单位 MiB。第一组使用 36 页合成样稿，12 张 3072 × 1728 PNG，每页复用两张。第二组使用 39 页混合内容文稿，仅公布汇总。v0.3.7 使用同一测试入口和系统内存采样，省去该版没有的缓存计数。每次依次切完所有页面两遍，交替使用 100%、125%、150% 缩放，随后改字、在有动画时试播、打开观众与讲者窗口、关闭放映、另存临时副本并换回空白文稿。未强制垃圾回收或清空工作集。表中每行是该阶段结束时的瞬时读数。

| 阶段 / Stage | 图片 Images 0.3.7 | 图片 Images 0.4.0 | 混合 Mixed 0.3.7 | 混合 Mixed 0.4.0 |
| --- | ---: | ---: | ---: | ---: |
| 空白 / Blank | 83 | 88 | 85 | 88 |
| 首屏 / First visible slide | 237 | 147 | 121 | 127 |
| 索引完成 / Indexed | 270 | 147 | 135 | 147 |
| 第一遍 / First pass | 313 | 224 | 227 | 224 |
| 第二遍 / Second pass | 244 | 225 | 255 | 235 |
| 输入文字 / Typing | 246 | 234 | 257 | 236 |
| 动画中点 / Motion sample | 251 | 236 | — | — |
| 放映与讲者 / Presenting | 281 | 240 | 274 | 240 |
| 结束放映 / End show | 285 | 240 | 274 | 242 |
| 存副本 / Save copy | 407 | 243 | 260 | 241 |
| 关闭文稿 / Close deck | 406 | 242 | 274 | 239 |
| 空闲 15 秒 / Idle 15 s | 405 | 181 | 251 | 119 |

同一阶段的驻留量会随回收时机波动。空闲 15 秒后，三次读数的范围在图片稿中由 403–406 变为 93–242 MiB，混合稿中由 250–274 变为 118–202 MiB。

图片稿第二遍翻页的用时中位数由 4.95 秒降至 3.55 秒，混合稿由 6.22 秒变为 5.50 秒。新版在这三轮中，图片稿第二遍的 72 次、混合稿的 27 次像素缓存请求都命中。空白启动和首次读取并非每项都改善。混合稿首屏无动画，因此跳过试播采样。

存副本耗时中位数分别从 235、674 毫秒降至 48、275 毫秒。这一步直接调用存储层，包含新文件的回读验证，不包括界面生成新缩略图的时间。保存时复用已编译的快照。只有实际字节已经完整解码成功且缓存记录仍在的图片，才能省去再次解码。格式、尺寸、摘要和落盘文件仍会检查。

以上是两个固定场景的本机结果。首屏、翻页和保存的耗时还受文件系统缓存和后台任务影响。第二组文稿不随仓库分发。

## 复测图片样稿

在 Windows 的仓库根目录，先安装 Go、Node.js 和 Python 3。以下 PowerShell 命令在新的临时目录中生成样稿，以免覆盖文稿。请在单独的 PowerShell 会话运行，测试结束后关闭该会话即可恢复环境变量。需要可用的图形桌面。

```powershell
$ErrorActionPreference = 'Stop'
$bench = New-Item -ItemType Directory -Path (Join-Path $env:TEMP ([guid]::NewGuid()))
npm ci --prefix frontend
npm run build --prefix frontend
go build -tags mygo_nowebview,mygo_noinspector,dzscli -o "$bench\dzs.exe" .
go build -tags mygo_nowebview,mygo_noinspector,e2e -o "$bench\memory.exe" .
python scripts/memory-fixture.py "$bench\images.deziro.json"
& "$bench\dzs.exe" convert "$bench\images.deziro.json" "$bench\images.dzs"
$env:SLIDES_ISOLATED = '1'
$env:SLIDES_MEMORY_FIXTURE = "$bench\images.dzs"
$env:SLIDES_MEMORY_LONG = '1'
$env:SLIDES_MEMORY_LARGE = '1'
1..3 | ForEach-Object {
    $env:APPDATA = "$bench\config-$_"
    $env:LOCALAPPDATA = "$bench\config-$_\local"
    New-Item -ItemType Directory -Path $env:LOCALAPPDATA | Out-Null
    & "$bench\memory.exe" > "$bench\run-$_.jsonl"
    if ($LASTEXITCODE) { throw "Benchmark failed" }
}
$bench.FullName
```

## English

In **Settings → Performance**, start a trace, reproduce the behavior and reopen the dialog. Stop the trace and copy diagnostics. The last 90 samples at two-second intervals and 240 paint records stay local. The report omits text, asset names, paths and screenshots. Frame timing ends at application paint, before display scanout.

The table above reports **private working set in MiB** at the end of each phase. Each cell is the median of three fresh processes on Windows x64, a Core Ultra 9 275HX with 64 GB of RAM, a 1706 × 969 logical client area at 150% scale and Go 1.27.5. The machine has Intel integrated graphics and a GeForce RTX 5080 Laptop GPU. The active device was not measured. Both versions ran the same hidden-window rendering scenario, without forced garbage collection or working-set trimming. The v0.3.7 harness omits newer cache counters.

The PowerShell example reproduces the 36-slide synthetic deck in a separate shell with Go, Node.js, Python 3 and an interactive desktop. Twelve 3072 × 1728 PNGs are reused in pairs. The 39-slide mixed deck is private. Its first slide has no animation to sample. Each run visits all slides twice at varying zoom levels, edits text, samples motion where available, opens and closes a show with a speaker window, saves a temporary copy, switches to a blank deck and waits 15 seconds. The save interval includes archive verification and excludes new preview generation.

Resident pages, private commit, the last live Go heap, reserved memory and cache estimates overlap. Do not add these values. The cache distinguishes active, evictable and in-flight resources. The editor shares decoded pixels across windows, protects pending draws and ages out cold entries faster during idle periods. Driver, system surface, native font, JS and codec allocations cannot be fully attributed. Compare repeated runs at the same point in the workflow.

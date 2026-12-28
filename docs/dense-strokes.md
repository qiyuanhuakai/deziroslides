# Dense motion strokes

A trace still belongs to its original element. The native renderer changes how it paints consecutive, transparent path carriers. The document, interaction targets and exports keep the original editable paths.

## Rendering

- Retain points and cumulative lengths in device coordinates. Seek by distance and recalculate the tip from the requested fraction in either direction. A path revision, stroke width or pixel density change invalidates its coverage. Changes in paint, transform, camera and order invalidate the affected composite.
- Rasterize one non-zero-winding outline per path. Store coverage only around touched tiles. Each tile owns a half-open core and reads a one-pixel apron. Self-intersections therefore receive the stroke opacity once. Independent strokes still blend in their original order.
- On accelerated windows, use RGB as three independent mask planes and submit cropped instances. The shader maps projected pixel centers back to the same local grid for every tile. On software targets, disjoint scanline bands composite the same coverage. Unsupported outlines and perspective transforms keep the general path renderer.
- Reuse an unchanged run of completed paths after observing consecutive identical projected signatures. A face, clipping operation or highlight ends the run. A transparent particle carrier can be skipped in this pass because particle motion has a separate drawing pass. The renderer keeps camera clips and the pointer outside the cached layer.
- The live audience can prepare pending paths before they appear. Cancel when the scene, step, scale, backend, plan or renderer changes. Limit scratch, candidate count and tiles per path. A layer owns its retained device masks for replay. Their combined host and estimated device cost is included in the shared budget under `traceMasks`.

## v0.4.21 · Loading, editing and playing a dense deck

The desktop loader decodes eligible motion paths directly into immutable numeric arrays. A document edit can share those arrays across revisions. The editor only materializes a mutable path when a caller needs to edit it. The document format is unchanged. General-purpose decoding still handles mixed fields, and reads through the CLI keep the usual arrays of objects.

The editor checks shared document dependencies before reusing a compiled scene. A property change can redraw a subset of the page. Changing the page structure or a shared dependency can still require a full rebuild. During playback the evaluator reads ordered trajectories from a flat numeric buffer. The renderer groups compatible traces and reuses point coverage while compositing each color in layer order. Retired Windows graphics resources are reclaimed sooner. Active cache lifetimes are unchanged.

### Local comparison

The same private 21-page deck with 218,613 trajectory samples ran on Windows with an Intel Core Ultra 9 275HX, 64 GB of RAM and Intel Graphics using Direct3D 11. Both builds used isolated copies. Each row compares the same operation in a single paired run. These measurements are workload-specific.

| Operation | v0.4.20 | v0.4.21 |
| --- | ---: | ---: |
| Background indexing after the first page opened | 5.75 s | 0.44 s |
| Mean process CPU during indexing | 37.4% | 10.6% |
| Private working set after seven seconds idle | 321 MiB | 189 MiB |
| Entering presentation with presenter view | 3.05 s | 0.32 s |
| Peak process working set, including shared pages, over the presentation run | 3,600 MiB | 959 MiB |
| Private working set three seconds after closing the show | 2,292 MiB | 353 MiB |
| Mean CPU for forward and reverse playback, passage A / B | 15.5% / 11.2% | 5.9% / 5.1% |
| 95th percentile frame interval, passage A / B | 63.8 / 44.6 ms | 30.3 / 34.3 ms |
| Select and redraw 30 pages in sequence | 6.87 s | 0.80 s |
| Save an edited copy | 7.96 s | 0.82 s |

CPU is process CPU time divided by elapsed time and 24 logical processors. In both builds CPU use settled near zero when idle. The playback run used hidden native audience and presenter windows, paced redraw requests, and the same two passages in both directions. Frame intervals come from the rolling diagnostic sample. They include scheduling and cannot establish the refresh rate of a visible display. Separate editor runs measured page selection with a forced repaint and saving a changed copy.

### Reproduce the synthetic benchmarks

From the repository root, build the bundled engine once and run the two Go benchmarks. Neither benchmark needs a user document.

```sh
npm ci --prefix frontend
npm run build --prefix frontend
go test -tags mygo_nowebview -run '^$' -bench Dense -benchmem ./internal/dzs ./internal/stage
```

`BenchmarkDenseCurveDecode` compares the editable and packed paths for 256 tracks with 256 points each. `BenchmarkDenseTrajectories` measures evaluator creation and delta sampling independently on a scene of the same size. Compare allocations per operation as well as elapsed time.

## v0.4.20 local benchmark results

Windows, Intel Core Ultra 9 275HX, Intel Graphics, Direct3D 11, MyGo v1.0.0-beta.16, 1920 × 1080, pixel ratio 1 and six Go workers. Two private fixtures were sampled at 60 Hz intervals, with two warm-up frames and nine measured frames. Samples were evaluated in advance. The table reports median milliseconds from requesting a repaint to the return of `ui.Tester.Frame`. This excludes image readback, evaluation and screen presentation.

| Workload | Previous | Tiled coverage |
| --- | ---: | ---: |
| 54 traces, 16 still expanding | 157.15 | 32.51 |
| 105 stable traces with live particles | 490.95 | 5.50 |

A separate offscreen Direct3D 11 run recorded median drawing callback durations of 7.50 and 6.00 ms respectively. The harness selected the instance path explicitly because the offscreen host does not advertise window acceleration. The callbacks omit renderer finalization, device execution and presentation. These measurements cannot establish audience frame rates.

In fixed-time repeats of both fixtures, the first, second, third and eleventh images matched byte for byte on each backend. The old atlas can darken the join between its 511-pixel tiles. A separate comparison against single uncut masks across two timestamps of both fixtures found a maximum channel difference of 5/255 on software. GPU images reached 24/255 at a particle that also differed between the two original reference render paths. The new GPU pixel at this location matched the previous GPU result. Light accumulation can differ by a few channel values.

Run `go test -tags mygo_nowebview ./internal/stage -run TestTrace` for public synthetic fixtures covering both painting paths, layer replay, fractional scale, occlusion, seeking, cancellation and memory ownership.

## 分步动画中的空载体与半透明圆点

粒子动作开始前和结束后，透明载体仍可以出现在绘制顺序里。相邻曲线可跨过没有可见内容的空载体共用图层。图形本身的叠放顺序、命中区域和动画时间保持不变。可见填充、描边、文字、渐变或高亮仍会分隔图层。

小型半透明圆点按局部尺寸、像素比和绘制后端共用覆盖蒙版。颜色、透明度和变换逐个应用。蒙版计入当前渲染器的表面预算，连续几帧没有使用的尺寸会释放。诊断中的 `PointHits` 和 `PointBuilds` 分别记录复用和新建次数。

## Measuring a full passage

The earlier benchmark samples a time when all particle actions are active. A run from the beginning exposed a different workload. Between actions, a completely transparent carrier can have an empty motion list. Treating it as a visible face broke the adjacent paths into small runs. Independently, hundreds of translucent dots were drawing to separate canvases. The renderer now shares their local coverage across poses and colors. It still composites them in order. Labels, borders, masks and gradients keep their original drawing path.

A separate Windows test used the same 105-path passage at 1775 × 1021 physical pixels on a Core Ultra 9 275HX with Direct3D 11 and a GeForce RTX 5080 Laptop GPU. The hidden test window received explicit frame requests. It used the real audience paint and submission code without per-frame screenshots. The run included entry, playback, a pause, resume and reverse. The diagnostic snapshots below count each frame sequence once. The presenter preview was not drawn.

| Captured audience samples | Previous | With both changes |
| --- | ---: | ---: |
| Samples with local path overflow | 35 / 106 | 0 / 604 |
| Median paint callback | 4.7 ms | 3.1 ms |
| P95 paint callback | 80.1 ms | 6.3 ms |
| Median backend submission | 65.3 ms | 4.7 ms |
| P95 backend submission | 415.8 ms | 20.1 ms |

Playback follows wall time, so the two runs sampled different numbers of frames. Hidden windows lack matched refresh observations. These timings include neither a direct GPU execution measurement nor a display latency measurement. A severe stall can still occur on entry, and driver scheduling affects the tails. See [graphics diagnostics](graphics.md).

To compare visible coverage, run the following Windows test with a hardware renderer. It draws 530 overlapping dots in two ways at 100%, 125% and 200% scaling. The largest measured channel difference was 3/255.

```powershell
$env:DZS_GPU_TEST = "1"
go test -tags "mygo_nowebview,e2e" -count=1 -v ./internal/stage -run TestTracePointGPU
```

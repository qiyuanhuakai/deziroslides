# Dense motion strokes

A trace still belongs to its original element. The native renderer changes how it paints consecutive, transparent path carriers. The document, interaction targets and exports keep the original editable paths.

## Rendering

- Retain points and cumulative lengths in device coordinates. Seek by distance and recalculate the tip from the requested fraction in either direction. A path revision, stroke width or pixel density change invalidates its coverage. Changes in paint, transform, camera and order invalidate the affected composite.
- Rasterize one non-zero-winding outline per path. Store coverage only around touched tiles. Each tile owns a half-open core and reads a one-pixel apron. Self-intersections therefore receive the stroke opacity once. Independent strokes still blend in their original order.
- On accelerated windows, use RGB as three independent mask planes and submit cropped instances. The shader maps projected pixel centers back to the same local grid for every tile. On software targets, disjoint scanline bands composite the same coverage. Unsupported outlines and perspective transforms keep the general path renderer.
- Reuse an unchanged run of completed paths after observing consecutive identical projected signatures. A face, clipping operation or highlight ends the run. A transparent particle carrier can be skipped in this pass because particle motion has a separate drawing pass. The renderer keeps camera clips and the pointer outside the cached layer.
- The live audience can prepare pending paths before they appear. Cancel when the scene, step, scale, backend, plan or renderer changes. Limit scratch, candidate count and tiles per path. A layer owns its retained device masks for replay. Their combined host and estimated device cost is included in the shared budget under `traceMasks`.

## Local benchmark results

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

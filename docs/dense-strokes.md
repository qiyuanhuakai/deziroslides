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

## 分步动画中的空载体与半透明圆点

粒子动作开始前和结束后，透明载体仍可以出现在绘制顺序里。相邻曲线可跨过没有可见内容的空载体共用图层。图形本身的叠放顺序、命中区域和动画时间保持不变。可见填充、描边、文字、渐变或高亮仍会分隔图层。

小型半透明圆点按局部尺寸、像素比和绘制后端共用覆盖蒙版。颜色、透明度和变换逐个应用。蒙版计入当前渲染器的表面预算，连续几帧没有使用的尺寸会释放。诊断中的 `PointHits` 和 `PointBuilds` 分别记录复用和新建次数。

## Animated paths

A static path can reuse its coverage as a stroke appears. A changing contour can generate a different mask on every sample. A thin moving stroke can span the whole viewport, so a mask can cost millions of pixels even if very little ink is visible. On a hardware backend an exhausted mask atlas may send individual paths through software rasterization, followed by a texture upload. An isolated opacity group can add an object-sized color surface as well.

For shape keys with plain normalized XY vertices the editor stores immutable coordinate arrays. Compatible keyframes bind to the element's pose slot once. Fixed vertex correspondence allows direct interpolation at the requested time in either direction. Handles, trimming, subpaths and automatic matching keep their original contour rules. The serialized points, object identities and edit operations remain unchanged.

The renderer projects eligible open strokes, closed outlines and solid contours into device space. It adaptively subdivides quadratic and cubic curves at the current device scale. A change in camera or display density therefore preserves the same pixel tolerance. The renderer clips to the visible viewport and emits non-overlapping spans in layer order. For solid contours, it estimates the long axis from the projected edges and tries strips perpendicular to that axis. Before drawing, it totals the number of pixels in each strip multiplied by its edge count. If the sum exceeds the work limit, a finer partition separates the solid interior from the edges. This keeps holes, subpixel boundaries and the original layer order intact. Strokes use distance to the nearest segment so a translucent line crossing itself receives its opacity once. The software compositor consumes the same spans and makes one clipped image per batch. Dashes, non-uniform stroke transforms, highlights and complex styles use the general painter. A path that would generate excessive work switches to the general painter before any spans are emitted.

On D3D11 each submitted tile includes a full transparent device pixel around the painted area. This lets the hardware blend the coverage directly. The device keeps a separate compiled program for each of the two coverage shaders. Alternating traces and contours no longer invalidates the previous program.

The live audience window shares a software compositor across path and trace batches. Each batch owns a pair of pixel buffers. The display keeps the front buffer while the next frame writes the back buffer. The compositor limits reusable space to the physical viewport, crops to the exact painted region and releases unused pairs at the end of a draw. Pausing or switching to a graphics device releases all pairs on the next draw. A speaker preview or an exported snapshot owns separate pixels.

In graphics diagnostics, `StreamPaths`, `StreamSegments`, `StreamSpans` and `StreamDraws` describe the geometry processed by this route. `StreamOverBudget` counts paths rejected by the work bound. `SpillFrames` counts observed frames with a mask spill. A rejected path can still render on hardware. Apply the [frame budget](graphics.md#frame-work-at-120-hz) to the whole frame, including other elements.

## Rendering checks

Adjacent curves can share a layer across a fully transparent carrier when it has no visible content. A visible fill, stroke, text, mask or gradient still separates the curves. The renderer reuses local coverage for translucent dots of the same size and pixel ratio on a given backend, then composites the dots in layer order. See [graphics diagnostics](graphics.md) for backend details.

Run `go test -tags mygo_nowebview ./internal/stage -run 'TestTrace|TestPathStream|TestPreparedVertex'` to check both painting paths, layer replay, fractional scale, occlusion, seeking, cancellation and memory ownership.

On Windows with a hardware renderer, these tests compare overlapping dots and streamed contours at multiple display scales against reference results.

```powershell
$mod = node scripts/native-gpu.mjs
if ($LASTEXITCODE) { throw "Cannot prepare the native graphics SDK" }
$env:DZS_GPU_TEST = "1"
go test "-modfile=$mod" -tags "mygo_nowebview,dzs_graphics,e2e" -count=1 -v ./internal/stage -run 'TestTracePointGPU|TestPathStreamGPU'
```

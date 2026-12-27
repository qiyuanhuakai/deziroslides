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

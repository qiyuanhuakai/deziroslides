# Native graphics preferences and timing

Open the performance panel to choose **Automatic**, **Prefer high performance** or **Follow system**. A window shares its renderer with other windows. Restart the application after changing the choice. The preference is local to this application. Opening a document, switching presenters or exporting a deck never changes it.

## What the choice controls

- Windows keeps an explicit per-app selection. Otherwise Automatic starts with the [OS performance order](https://learn.microsoft.com/en-us/windows/win32/api/dxgi1_6/nf-dxgi1_6-idxgifactory6-enumadapterbygpupreference) and considers the active desktop, outputs and [local memory budget](https://learn.microsoft.com/en-us/windows/win32/api/dxgi1_4/nf-dxgi1_4-idxgiadapter3-queryvideomemoryinfo). For devices with comparable observations it also compares recent submission P95. High performance requests the OS order. Follow system retains the platform's startup behavior.
- On Linux, explicit Vulkan or Mesa selection has priority. Automatic follows the compositor's enumeration order. The high-performance option can prefer a usable discrete adapter when compatible with the compositor. Drivers without a compatible DMA-BUF path may limit this choice.
- Initialization tries other compatible hardware if the first choice fails. Device recovery uses backoff. The editor shows its current backend. Start a capture and present to see the audience backend as well. Software rasterizers such as WARP count as software. Local mask overflow on a hardware window has its own counts, pixel area and CPU times. Finalization can include part of those times.
- The setting takes effect before device prewarming. A performance capture can retain up to four local aggregates of at least 30 moving samples, identified by adapter name and desktop pixel count. Deleting the optional `graphicsCosts` property from the local settings while the application is closed clears those aggregates. The document stores none of these settings.

## Comparing a passage

1. Set the preference, restart and confirm the actual adapter. Use the same screen, window size, presenter state and playback direction for each run. Warm the passage before recording.
2. Start a performance capture, play the passage and stop the capture. Copy the diagnostic JSON. Compare `playback.clips` by step, direction, physical size and overlapping local millisecond ranges. Run and epoch separate visits. Use the detailed rows under `playback.frames` for closer matching.
3. Draw intervals end at the application paint callback. Backend submission includes waiting and CPU work after the scene is built. The Windows Present distributions distinguish calls on the local and cross-adapter paths when output ownership is available. Their difference includes waiting, pacing and driver work. Implicit driver copy time and GPU execution time remain unknown. Texture uploads count the measured renderer transfers and CPU submission time.
4. [DXGI frame statistics](https://learn.microsoft.com/en-us/windows/win32/api/dxgi/ns-dxgi-dxgi_frame_statistics) can refer to a previous frame. Refresh intervals require known submitted IDs, matching refresh counters and a consistent clock within one run. Missing, deferred or unmatchable data contributes no interval. Hidden windows need not produce display samples.

## Frame work at 120 Hz

A frame has a work budget of 1/120 second (8.33 ms). The budget sets the threshold for deferring secondary previews while the audience is moving. The presentation clock and the display's refresh policy remain independent of it.

For each matched, submitted, non-deferred audience frame, the performance panel adds sampling, the audience paint callback, mask finalization and backend submission. The result includes the measured duration of Present exactly once. The diagnostics report P95, P99 and the number above budget. The second reading subtracts the measured Present call so that a long driver wait is easier to distinguish from expensive sampling or painting. Queuing before a worker runs, waiting for the next screen refresh and GPU completion are separate. Use the display interval measurements for actual cadence.

For a window paced by the display, MyGo can wait for the renderer's `Ready` callback while the main thread handles other events. Record request-to-return time separately to capture that delay. Forcing an immediate draw can move the wait for a free swap-chain slot into submission, before `Present` begins. Subtracting `Present` then leaves that wait in the measurement. The timers use elapsed time, so a thread that loses its CPU time slice also shows a longer call.

Check the number of submitted frames alongside these percentiles. An unchanged frame may require no submission. Keep the first visit and repeat visits separate when measuring startup and resource reuse. A long first draw may involve pipeline creation. During a moving passage, examine the [dynamic path counters](dense-strokes.md#animated-paths) together with mask spill area and texture uploads.

## First hardware draw

On Windows a driver can defer compiling a pipeline until its first draw. When the editor is indexing a document with motion on the first page, D3D11 can prepare transformed image drawing in parallel. It skips this work on software devices, under memory pressure or when the graphics budget reports less than 128 MiB free. The request runs at most once per process. A tiny offscreen target uses its own immediate context, with no document references or window textures. The first real use also retires the request.

Opening a window can still incur driver startup work, particularly when going straight to playback. Record the time until the first visible frame separately from the distribution of submitted animation frames.

## Reproducible build

Run `npm ci --prefix frontend`, `npm run build --prefix frontend` and `node scripts/build.mjs` from the repository. The build uses a checked copy of the pinned MyGo module under `.tmp/native-graphics`. The extension adds the window APIs `ui.ConfigureGraphics`, `Painter.GraphicsDevice` and `Painter.ObserveGraphics`. The script verifies the dependency version, checksum and insertion points. It adds a private module file and build tag to both executables. There is no modification to the Go module cache or upstream repository.

For focused developer tests on a POSIX shell, run

```sh
M=$(node scripts/native-gpu.mjs)
go test -modfile="$M" -tags mygo_nowebview,dzs_graphics ./internal/graphics ./internal/app
```

An ordinary `go test -tags mygo_nowebview ./...` uses upstream MyGo without those hooks. Such builds label the missing diagnostics and disable the preference control. See [dense strokes](dense-strokes.md) and [frame transport](frame-stream.md) for stage-level behavior.

## MyGo build changes in v0.4.22

[The build script](../scripts/native-gpu.mjs) verifies MyGo [v1.0.0-beta.17](https://github.com/egoist/mygo/releases/tag/v1.0.0-beta.17) against `go.sum`, copies the module and checks every replacement site for a single match. The private copy changes 15 source files and adds 13 implementation files plus four tests. The [templates](../scripts/mygo) and two files from [internal/graphics](../internal/graphics) describe the additions. A plain build omits these extensions.

| Area | What DeziroSlides adds | Upstream context |
| --- | --- | --- |
| Adapter selection and recovery | Rank Windows adapters, respect explicit choices and try compatible devices after initialization failure. On Linux, prefer the compositor's default and constrain Vulkan alternatives. | Selection and retry are application policies. [MyGo #2981](https://github.com/egoist/mygo/issues/2981) describes the historical cross-adapter risk. |
| Diagnostics | Attribute time to drawing, masks, texture transfers and presentation. Record the actual backend for each window. | These counters support app diagnostics. They do not measure monitor scanout. |
| Image and glyph reuse | On D3D11, share eligible textures across presentation windows, detach updated bitmaps and retire temporary masks early. Rebuild released stroke pixels from the source on demand. | Upstream already shares [devices](https://github.com/egoist/mygo/issues/1517) and trims [idle resources](https://github.com/egoist/mygo/issues/3329). These extensions use knowledge of the slide lifetime. |
| Dense effects | Batch ordered discs, reuse instance buffers and select a specialized shader for padded coverage tiles. | These are renderer optimizations. [MyGo #4143](https://github.com/egoist/mygo/issues/4143) discusses general batch coalescing. Its scope differs from drawing a sequence of overlapping translucent dots. |
| Text | Settle glyphs at a known slide scale and warm a limited number of upcoming labels between draws. | These hooks depend on the slide viewport and the next transition. The concurrency fix below works with stock MyGo. |

### Concurrent preview text

`ui.RenderDraw` supplies a private text system. Use `p.ShapeText` and `p.ShapeRichText` on that painter, including for equation glyphs. A layout created by the package-level functions can refer to a shared font. Two offscreen jobs drawing it under different text-system locks can race on DirectWrite's lazy `Font.usesIntegerPPEM` flags. A Windows race test reproduced this with stock beta.16 and beta.17. [MyGo #4382](https://github.com/egoist/mygo/issues/4382) discusses related API coverage. The preview renderer confines its layouts to one callback and drops them before returning the text system to the pool.

The Windows release check covers concurrent previews, rich text, formulas and editor thumbnails with the same MyGo source as the release binaries. The application also tests `ui.RenderDraw` without the graphics extension.

### Fixes taken from upstream

A Windows stress run on beta.16 completed the slide changes but reported a race at shutdown. A final `RunOnMain` called `Backend.Signal` while `Backend.Exiting` cleared the hidden window handle. [MyGo #4663](https://github.com/egoist/mygo/pull/4663) synchronizes those posts with teardown in beta.17. The graphics extension preserves upstream activity tracking and shutdown code.

The [rich-text context menu](https://github.com/egoist/mygo/issues/4690) and [Windows automation socket discovery](https://github.com/egoist/mygo/issues/4691) fixes also ship in beta.17. Our editor uses localized edit items. The automation test still specifies its own endpoint to isolate test runs. The production MCP server communicates over standard input and output.

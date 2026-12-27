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

## Reproducible build

Run `npm ci --prefix frontend`, `npm run build --prefix frontend` and `node scripts/build.mjs` from the repository. The build uses a checked copy of the pinned MyGo module under `.tmp/native-graphics`. The extension adds the window APIs `ui.ConfigureGraphics`, `Painter.GraphicsDevice` and `Painter.ObserveGraphics`. The script verifies the dependency version, checksum and insertion points. It adds a private module file and build tag to both executables. There is no modification to the Go module cache or upstream repository.

For focused developer tests on a POSIX shell, run

```sh
M=$(node scripts/native-gpu.mjs)
go test -modfile="$M" -tags mygo_nowebview,dzs_graphics ./internal/graphics .
```

An ordinary `go test -tags mygo_nowebview ./...` uses upstream MyGo without those hooks. Such builds label the missing diagnostics and disable the preference control. See [dense strokes](dense-strokes.md) and [frame transport](frame-stream.md) for stage-level behavior.

# Sampling native frames

`stage.Evaluator` binds a private, immutable plan to one script instance.
It is owned by a single goroutine. Bind again after changing the plan or
its resource version. There is no change to DZS, the saved project or HTML.

## Random access and live playback

Use `Sample` for an independent result. Use `SampleDelta` for live playback
and pass the last **accepted** result. The return value always contains a
complete ordered frame. Treat its nodes and nested frames as immutable.
A presenter may make a shallow copy to change `View`. Do not acknowledge
a job merely because evaluation finished.

The script keeps a confirmed snapshot and at most two candidate snapshots.
A request explicitly identifies the base. A missing or evicted base, a
different binding, a broken acknowledgement, a scene change or an older
acknowledgement triggers a fresh snapshot. Seeking backwards in **time**
with a current sequence is valid. A preview sampled independently cannot
advance the live sequence.

- A catalog address names a nested plan, step (including spans) and action.
  Static paths carry a local reference, progress and timing. The XY arrays
  are shared after an exact comparison. All original fields and precision
  remain available through `store.List` and JSON. Drafts that replace the
  action object send fresh geometry.
- Projection reuse requires the same object, camera, layers and settings.
  Dependencies like parent transforms, labels attached to targets, connectors
  and animated appearances bypass this cache. It is never the transport base.
- A pose patch uses absolute projected corners. The short axis-aligned form
  is used only when it reconstructs the same transform and bounding box.
  Styles, geometry or visibility changes can replace the node or the order.
  A pane owns its own ordered list, keyed by both view and scene within its
  parent. A layout change can move a pane without aliasing its local IDs.

## Measurements

`LastSample()` reports sequence, accepted base, bytes, changed and reused
nodes, evaluation and decode durations. Set `Profile` on the owner goroutine
to split the script time into lookup, motion and constraints, projection,
node construction, comparison and encoding. The script clock has millisecond
precision. Check `Detailed` before reading it. The script timings are inside
the evaluation duration and should not be added to it. These figures do not
include rendering or display.

For a comparison, use the same plan and target times, warm up first and
advance the acknowledgement only after consuming a frame. Measure heap
allocation separately from retained memory. Serialize complete frames
outside the timed section to check random seeks against independent samples.
Run `go test -tags mygo_nowebview ./internal/stage -run 'TestStream|TestMotionRegistry'`
after building the frontend.

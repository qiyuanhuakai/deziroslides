# Sampling native frames

A `stage.Evaluator` binds one immutable plan. Its Go evaluator has one
owner goroutine. Bind again after the plan or its resources change. The
saved document and the public frame both retain editable object IDs.

## Random access and live playback

Use `Sample` for an independent result. Use `SampleDelta` for live playback
and pass the last **accepted** result. Each result contains the complete
ordered frame. Treat its nodes and nested frames as immutable. A presenter
may make a shallow copy to change `View`.

An acknowledgment identifies a revision, sequence, scene, order and list
of nodes. A stale acknowledgment, a changed list or a different revision
requires a fresh base. Seeking backwards with the current sequence is
valid. A speaker preview cannot advance the live sequence.

## Component updates

The document, hit testing and exports use stable scene and object IDs.
For a compatible step, the sampler maps those IDs to slots and binds
timed channels once. Local values, world transforms, screen projections,
style and geometry have distinct lifetimes. All objects use the same
schedule regardless of their content.

1. Start and end boundaries mark affected slots in either direction.
   Crossing an entire interval, including an instantaneous edit, marks
   the slot even if the final clock is outside the interval. The engine
   evaluates at the requested absolute time.
2. Resolve changed values in parent order. Propagate a changed group
   transform to descendants. A camera changes the projection of objects
   attached to the scene. A change in opacity alone leaves corners intact.
3. Bind style and geometry independently. Produce the complete display
   list in depth order, preserving authored ties. A slot with no work may
   still be visible and interactive.
4. Use the full evaluator for unsupported relationships and live overrides.
   A quiet period can prepare a page transition. Simulation inputs and
   shared variables invalidate the prepared transformation.

Each prepared numeric, position or color channel reads its original
ordered keys through an evaluator-owned cursor. While time remains in
one interval, its endpoints and outgoing curve stay bound. Crossing a
boundary in either direction tries the adjacent interval, then a binary
search. Each cursor has constant size. A seek does not allocate a new
track or interpolate from a previous frame. Numeric channels apply the
same catalog bounds as the general evaluator.

Generated plots, grids and simulation trails use contiguous normalized
coordinates with explicit move and close flags. Only the endpoints expose
ports. Independent snapshots and the web player retain the same JSON point
records. The adapter compares numeric drawing commands before metadata.
Arithmetic operators can pass numbers directly to their parent expression.
Evaluation budgets and lazy branches still apply.

For a compound face, retain its drawing in the existing budgeted surface
while only its pose and opacity change. The compiler gives the local drawing
a fresh identity at each bind. Changes to content, size, geometry, paint
or live fields take the ordinary drawing path. An unpaired chart or table
can keep its drawing while a page fades or moves. A chart morph, an active
selection override or a change to shared data requires fresh evaluation.
A canvas retry after glyph atlas repacking owns a copy of the drawing inputs.

The editor also invalidates the previous and current gesture targets when
the clock is paused. A temporary override expires at the next sample.

`SamplePlayback` can borrow a `PlaybackBuffer`. Keep its reservation until
all readers, including the audience and speaker, have released it. Its
transient output arrays belong to that reservation. Only independent
immutable results may survive on the evaluator. There is no growing list
of previous frames. The renderer handles changing geometry as [ordered
spans](dense-strokes.md#animated-paths).

## Idle preparation

After 35 ms at rest, the sampler can prepare the next page boundary
and collect text, image and chart hints. The main thread warms glyphs
in brief slices. One worker per audience renderer can prepare up to
four images with a combined limit of 4,194,304 pixels. For posters it
checks the file header and accepts up to 8 MiB of encoded data per
image. For static charts the limits are 64 KiB of generated SVG and
1,048,576 output pixels each. The worker skips work when the decoder
is busy or the memory pool lacks headroom.

The ordinary SVG cache identifies a raster by its parsed document,
pixel dimensions and ink. The renderer binds that document to the
resolved chart source. Data changes therefore cannot match stale
pixels by object ID. Only the UI thread chooses a bitmap level and
uploads it. A chart inside a fading layer uses the same mip level
as a unit-scale canvas. After preparing labels the UI can transfer
additions to the current mask texture on a separate idle turn.
Repacking or resizing the atlas invalidates that opportunity.

Navigation cancels pending work. A visible frame requesting the same
pixel key can join an in-progress decode. The worker releases its lease
on completion and signals the sampler so the UI can sleep between
slices. The worker never creates device objects, starts video playback,
or reports an error for a frame that the presenter has yet to visit.

The audience window can offer one still image per idle turn to D3D11.
The UI checks the current request again and borrows only resident
pixels. The first visible draw reuses the ordinary bitmap and texture.
A miss or rejection leaves the visible on-demand path intact. Driver
work for an individual upload can still take longer than a frame.
Moving directly to a page may leave no time for preparation.

## Measurements

`LastSample()` reports the sequence, accepted base, changed and reused
nodes, and evaluation time. `Components` counts the slots in the prepared
step and work performed for local values, world transforms, projection,
style and geometry. These counts can overlap. Entries are zero for the
general evaluator. Set `Profile` on the owner goroutine to measure the
general evaluation phases. Check `Detailed` before reading those timings.
Do not add the phases to their inclusive timers.

Use the [graphics diagnostics](graphics.md#frame-work-at-120-hz) for
combined frame work. Measure allocation separately from retained memory.
Compare serialized frames against independent samples outside the timed
section. Include direction changes and revisits to the same time.

```sh
go test -tags mygo_nowebview ./internal/engine ./internal/stage -run 'TestKeySampler|TestStream|TestComponent|TestDense|TestPreparedVertex|TestTransition|TestLayer|TestPlaybackLayer'
```

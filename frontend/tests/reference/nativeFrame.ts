import { simulationVars } from "./simulationInput";
import { transitionRecipe, type TransitionEnds } from "./nativeTransition";
import { buildShape } from "../../engine/shapeGeometry";
import { frameMatches, checkCamera } from "./preview";
import {
  poseFor,
  rootSelection,
  spatialOps,
  type SpaceOptions,
} from "./spatial";
import { subdeck, replay, cameraOverride } from "./replay";
import { Deck, emptyFrame, type Obj, type Frame } from "./plan";
import { stageFrame, makeFrame, SCENE_VERSION, type SceneIR } from "./frameIR";
import {
  eventsAt,
  localTimeline,
  sceneDef,
  type Exploration,
  type Location,
} from "./journey";
import { liveFrame, liveBoundary } from "./live";
import { atStageTime, rows, stages, type Column } from "./stages";
import { geometry, localDelta, type Point } from "./project";
import {
  constrain,
  constraintDrag,
  freezeLabel,
  placementOffset,
} from "./constraints";
import { detailLevel } from "../../engine/semantics";
import { countText } from "./motion/count";
import { chartSVG, chartDraft } from "./chart";
import { chartMotion } from "./motion/data";
import { layoutPanes } from "./nativePanes";
import {
  MotionCatalog,
  FrameStream,
  NativeMemo,
  SampleProbe,
  type CueAddress,
} from "./nativeWire";

// The editor asks for a logical snapshot of the same constrained sample
// used for geometry. Transmit replacements relative to immutable authored
// step state. Untouched point lists, image content and tables stay in Go.
// A removed property differs from a property whose value is null.
function editFrame(deck: Deck, step: number, frame: Frame) {
  const base = deck.states[step].S.elements;
  const fields: Record<string, Obj> = Object.create(null);
  const unset: Record<string, string[]> = Object.create(null);
  const { elements, order, camera } = frame.state;
  for (const id of order) {
    const row = elements[id];
    if (!row || row === base[id]) continue;
    const prior = base[id];
    if (!prior) {
      fields[id] = row;
      continue;
    }
    for (const key of Object.keys(row)) {
      if (row[key] !== prior[key])
        (fields[id] ??= Object.create(null))[key] = row[key];
    }
    for (const key of Object.keys(prior)) {
      if (!Object.hasOwn(row, key)) (unset[id] ??= []).push(key);
    }
  }
  return { fields, unset, order, camera };
}

// Only data crosses into the painter. All sampling uses the common motion,
// constraint, layout and interaction engines. Neither side needs a DOM.
const memos = new WeakMap<Deck, NativeMemo>();
function scene(
  deck: Deck,
  sample: Frame,
  i: number,
  issues: string[],
  opts: Obj,
  scale = 1,
  catalog?: MotionCatalog,
  streaming = false,
  probe?: SampleProbe,
  prepareTransition = false,
  past?: (lag: number) => Frame,
) {
  const { width: w, height: h, plan } = deck;
  if (!sample.constrained)
    sample = constrain(sample, plan.stops?.[i]?.stepIndex ?? i, w, h);
  const { frame, settings, quality } = stageFrame(plan, sample, i, !!opts.flat);
  probe?.mark(1);
  let memo: NativeMemo | undefined;
  if (streaming && !opts.preview) {
    memo = memos.get(deck);
    if (!memo) {
      memo = new NativeMemo();
      memos.set(deck, memo);
    }
  }
  const reuse = memo?.prepare(frame, i, settings, !!opts.flat);
  const ends: TransitionEnds | undefined = prepareTransition ? {} : undefined;
  const geo = geometry(
    frame,
    w,
    h,
    !!opts.flat,
    (id): Point => {
      const track = frame.fx.get(id)!.spawn!;
      const source = track.anim!.source;
      const initial = deck.sample(i, track.start, track);
      const g = geometry(initial, w, h, !!opts.flat).get(source.elementId);
      return g ? g.point(0.5, 0.5) : [0, 0];
    },
    reuse?.geo,
    false,
    ends,
  );
  probe?.mark(2);
  const out = makeFrame(plan, i, frame, w, h, geo, issues, reuse?.ready);
  // A relation editor samples the same world transforms and layout as the
  // visible frame, including constrained and screen-space labels.
  if (opts.placement) {
    const { target, source, params, kind } = opts.placement;
    const state = frame.state;
    const o = state.elements[target];
    const fields: Obj = {};
    if (o) {
      for (const key of [
        "x",
        "y",
        "visible",
        "to",
        "from",
        "opacity",
        "w",
        "h",
        "text",
        "content",
        "label",
        "style",
      ])
        if (o[key] !== undefined) fields[key] = o[key];
    }
    Object.assign(out, {
      placement: {
        fields,
        offset: placementOffset(
          state,
          target,
          source,
          kind === "anchor",
          w,
          h,
          params,
        ),
        freeze:
          o && kind === "anchor" ? freezeLabel(state, target, w, h) : undefined,
      },
    });
  }
  if (opts.editClock)
    Object.assign(out, { editFrame: editFrame(deck, i, sample) });
  if (opts.handles) {
    const dragSpace: Record<string, number[]> = Object.create(null);
    const groupPivots: Record<string, Point> = Object.create(null);
    const cam = frame.state.camera;
    for (const [id, g] of geo) {
      const o = frame.state.elements[id];
      if (!o) continue;
      const z = o["x-screenFixed"]
        ? 1
        : opts.flat
          ? cam.zoom
          : (cam.zoom * cam.perspective) /
            Math.max(100, cam.perspective - g.depth);
      if (o.type === "group") {
        // A group has no intrinsic box. Its local origin can be far outside
        // the selected children and may be nested in another transform.
        const x = o.pivotX ?? 0,
          y = o.pivotY ?? 0,
          m = g.mat;
        groupPivots[id] = [
          w / 2 + z * (m.m11 * x + m.m21 * y + m.m41) + g.offset[0],
          h / 2 + z * (m.m12 * x + m.m22 * y + m.m42) + g.offset[1],
        ];
      }
      dragSpace[id] = [
        ...localDelta(1, 0, o, geo, z || 1),
        ...localDelta(0, 1, o, geo, z || 1),
      ];
    }
    Object.assign(out, { dragSpace, groupPivots });
  }
  const def = sceneDef(plan, out.scene);
  const stop = plan.stops?.[i]?.stepId ?? plan.document.steps[i - 1]?.id ?? "";
  const events = eventsAt(def, stop).map((e) => e.on);
  for (const n of out.nodes) {
    if (reuse?.ready.get(n.id) === n) continue;
    const o = frame.state.elements[n.id],
      p = geo.get(n.id);
    const motion = frame.motion?.get(n.id);
    const motionCues = motion && catalog?.rows(motion);
    // These nodes were created for this frame. Avoid constructing and
    // enumerating an intermediate property map for every visible object.
    const native: Obj = n;
    if (opts.preview) {
      native.plane = o["x-planeId"];
      native.screenFixed = !!o["x-screenFixed"];
      native.continuityId = o["x-continuityId"];
    }
    native.master = !!o["x-master"] || undefined;
    native.timeFields = (o["x-timeFields"] === true && !p?.back) || undefined;
    native.role = o["x-role"];
    native.autoFit = o["x-autoFit"];
    native.type = o.type;
    native.appearance = o["x-appearance"];
    native.motionCues = motionCues;
    native.motion = motionCues
      ? undefined
      : motion?.map((m) => ({
          ...m.a,
          r: m.r,
          raw: m.raw,
          t: m.t,
          duration: m.duration,
          active: m.active,
          past: m.past,
          future: m.future,
        }));
    if (!p || n.kind === "edge") continue;
    const comparison = motion?.findLast(
      (m) => m.a.kind === "compare" && !m.future,
    );
    if (comparison) {
      const { a, r } = comparison;
      const key = Array.isArray(a.to) ? a.to[0] : a.to;
      const target = key && key !== n.id && out.nodes.find((v) => v.id === key);
      if (target)
        out.nodes[out.nodes.indexOf(target)] = Object.assign(
          { ...target },
          { comparisonOnly: true },
        );
      Object.assign(n, {
        comparison: {
          id: a.id,
          reference: target ? target.id : undefined,
          fraction: Math.min(1, Math.max(0, r * (a.pivot ?? 0.5))),
        },
      });
    }
    if (n.back) {
      n.kind = o.type;
    } else {
      if (o["x-kind"])
        Object.assign(n, {
          data: o["x-data"],
          dataset: o["x-dataset"],
          chartColors: o["x-chartColors"],
          sourceText: o["x-source"],
          caption: o["x-caption"],
          language: o["x-language"],
          codeLines: o["x-codeLines"],
          cropRect: o["x-crop"],
        });
      const plot = motion && o["x-dataset"] && chartMotion(o, motion);
      // Restore the actual table at a table endpoint. This preserves merged
      // cells, notes and columns that were not used as a numeric series.
      if (
        plot &&
        plot.items.length &&
        !(n.kind === "table" && plot.pos.table >= 1)
      ) {
        const { domain, pos, items, ink, highlight, title, metric } = plot;
        Object.assign(n, {
          plot: {
            domain,
            pos,
            items,
            ink,
            highlight,
            keyId: title?.id,
            valueId: metric?.id,
            title: title?.title,
            metric: metric?.title,
            maxLabel: plot.max?.a.label ?? "MAX",
          },
        });
      } else if (n.kind === "chart" && o["x-dataset"])
        Object.assign(n, {
          chart: chartSVG(o, o["x-dataset"], o["x-data"] ?? {}, motion),
        });
      const z = o["x-semanticZoom"];
      const level =
        z && !opts.flat && detailLevel(Math.max(n.box[2], n.box[3]) * scale, z);
      if (level && typeof z[level] === "string") n.text = z[level];
      const counter = motion?.findLast((m) => m.a.kind === "count");
      if (counter && n.text) n.text = countText(n.text, counter.r, counter);
    }
    if (o["x-slice"])
      n.alpha *=
        quality >= 3 || settings.transparency === false
          ? 1 / (o.opacity || 1)
          : o.opacity === undefined
            ? 0.56
            : 1;
    if (
      !opts.flat &&
      !quality &&
      settings.depthOfField &&
      !settings.focusIds?.includes(n.id) &&
      !o["x-screenFixed"] &&
      (o.type !== "text" ||
        (o["x-kind"] &&
          !["markdown", "equation", "code"].includes(o["x-kind"])))
    ) {
      Object.assign(n, {
        blur: Math.min(7, Math.abs(p.depth - (settings.focusZ ?? 0)) / 120),
      });
    }
    const fx = frame.fx.get(n.id);
    if (fx?.spawn?.anim?.source?.range)
      Object.assign(n, {
        spawn: { ...fx.spawn.anim.source, progress: fx.progress },
      });
  }
  // Re-sample the actual clock and camera. Never measure the previous
  // displayed frame: cold seek, rewind and movie export must agree.
  const history = new Map<number, ReturnType<typeof geometry>>();
  const composites = def.composites?.map((group: Obj) => ({
    id: group.id,
    targets: group.targets,
    effects: group.effects
      .filter((fx: Obj) => fx.enabled !== false)
      .map((fx: Obj) => {
        if (fx.kind !== "motionBlur" || !past || !frame.clock?.stepMs)
          return fx;
        const id = fx.driverId ?? group.targets[0],
          current = geo.get(id);
        if (!current) return fx;
        const lag = Math.min(frame.clock.stepMs, fx.shutterMs ?? 50);
        let other = history.get(lag);
        if (!other) {
          const previous = stageFrame(plan, past(lag), i, !!opts.flat).frame;
          other = geometry(previous, w, h, !!opts.flat);
          history.set(lag, other);
        }
        const from = other.get(id);
        if (!from) return fx;
        const a = from.point(0.5, 0.5),
          b = current.point(0.5, 0.5);
        const dx = a[0] - b[0],
          dy = a[1] - b[1],
          k = Math.min(1, 256 / Math.max(1, Math.hypot(dx, dy)));
        return {
          ...fx,
          dx: dx * k,
          dy: dy * k,
          samples: quality ? Math.min(4, fx.samples ?? 8) : fx.samples,
        };
      }),
  }));
  reuse?.save(out.nodes);
  probe?.mark(3);
  out.issues = out.issues.filter(
    (v) => !v.startsWith("BACK_FACE:") && !v.startsWith("TEXT_ANCHOR:"),
  );
  return Object.assign(out, {
    ...(ends
      ? { transitionRecipe: transitionRecipe(plan, i, frame, out, ends) }
      : {}),
    events,
    controls: def.controls,
    composites,
    cameraState: frame.state.camera,
    matches: opts.preview ? frameMatches(deck, i) : undefined,
  });
}

export function bind(raw: string, numbers?: (number[] | ArrayBuffer)[]) {
  const ir: SceneIR & { cueIndex?: CueAddress[] } = JSON.parse(raw);
  if (ir.version !== SCENE_VERSION) throw Error("SCENE_VERSION");
  const catalog = ir.cueIndex?.length
    ? new MotionCatalog(ir.plan, ir.cueIndex, numbers)
    : undefined;
  const main = new Deck(ir.plan);
  const stream = new FrameStream();
  return (
    index: number,
    position: number,
    runtime?: string,
    sequence = 0,
    base = 0,
    measure = 0,
    prepareTransition = 0,
  ) => {
    const probe =
      measure && typeof Date !== "undefined" && typeof Date.now === "function"
        ? new SampleProbe()
        : undefined;
    const opts: Obj = runtime ? JSON.parse(runtime) : {};
    try {
      if (opts.shapes)
        return JSON.stringify({
          version: SCENE_VERSION,
          shapes: opts.shapes.map((v: Obj) =>
            buildShape(v.shape, v.w, v.h, v.params),
          ),
        });
      if (opts.chartDraft)
        return JSON.stringify({
          version: SCENE_VERSION,
          chartDraft: chartDraft(opts.chartDraft),
        });
      if (opts.preview) checkCamera(main, opts);
      // Native authoring uses the same camera fit, ancestor filtering and
      // transform order as live exploration. This branch only returns a draft.
      if (opts.spatialDraft) {
        const { id, source, duration, ease, origin } = opts.spatialDraft;
        const state = main.states[index].S;
        const settings: SpaceOptions = {
          ...source,
          ids: rootSelection(state, source.ids),
        };
        const { to, before } = origin
          ? { to: origin.before, before: origin.to }
          : poseFor(state, main.width, main.height, settings);
        const ops = spatialOps(settings, to, duration, ease, id);
        return JSON.stringify({
          version: SCENE_VERSION,
          edits: {
            ops,
            recipe: {
              ...settings,
              before,
              to,
              duration,
              ease,
              generated: ops.map((o) => o.op_id),
            },
          },
        });
      }
      const root = opts.subplan ? subdeck(main, opts.subplan) : main;
      const state = opts.explore
        ? undefined
        : replay(root, index, position, opts);
      const x: Exploration | undefined = opts.explore ?? state?.explore;
      const nested = localTimeline(root.plan, x);
      const deck = nested ? subdeck(root, x!.local.sceneId) : root;
      const i = nested ? x!.local.step : (x?.index ?? index);
      const ms = state?.positionMs ?? position;
      const hostMs = x?.local.soloClock?.parent.positionMs ?? ms;
      const sid =
        x?.local.sceneId ??
        root.plan.stops?.[index]?.sceneId ??
        root.plan.document.meta["x-sceneId"] ??
        "";
      const info = sceneDef(root.plan, sid);
      let loc = x?.local.followMs
        ? atStageTime(root.plan, info, x.local, hostMs)
        : x?.local;
      const issues: string[] = [];
      const camera = cameraOverride(root, index, opts, x?.local.sceneId);
      let edits: ReturnType<typeof constraintDrag> | undefined;
      probe?.mark(0);
      const get = (
        page: Deck,
        step: number,
        time: number,
        local?: Location | Column,
        paneScale = 1,
      ) => {
        const resolution = (opts.viewportScale ?? 1) * paneScale;
        const boundary =
          x && local && !opts.contentOnly && !opts.timelineDraft
            ? liveBoundary(
                root.plan,
                page,
                step,
                time,
                local,
                x,
                issues,
                resolution,
              )
            : undefined;
        let sample =
          boundary ??
          (opts.contentOnly && page === deck
            ? emptyFrame(page.states[step].S)
            : opts.timelineDraft && page === deck
              ? page.draft(step, time, opts.timelineDraft)
              : page.sample(step, time));
        sample.viewportScale = resolution;
        // New objects in an uncommitted end pose exist only on the editor canvas.
        if (opts.poseAdds && page === deck) {
          const { elements, order } = sample.state;
          const list = (opts.poseAdds as Obj[]).filter(
            (o) => !Object.hasOwn(elements, o.id),
          );
          sample = {
            ...sample,
            state: {
              ...sample.state,
              order: [...order, ...list.map((o) => o.id)],
              elements: {
                ...elements,
                ...Object.fromEntries(list.map((o) => [o.id, o])),
              },
            },
            constrained: false,
          };
        }
        if (opts.edit && page === deck) {
          const start = sample.state;
          const elements = { ...sample.state.elements };
          for (const [id, patch] of Object.entries(
            opts.edit as Record<string, Obj>,
          )) {
            if (Object.hasOwn(elements, id)) {
              const before = elements[id];
              elements[id] = { ...before, ...patch };
              if (patch.style)
                elements[id].style = { ...before.style, ...patch.style };
            }
          }
          sample = {
            ...sample,
            state: { ...sample.state, elements },
            constrained: false,
          };
          edits = constraintDrag(start, step, opts.edit, sample.state);
        }
        if (!boundary && x && local)
          sample = liveFrame(
            root.plan,
            sample,
            local,
            x,
            issues,
            page.width,
            page.height,
          );
        if (camera)
          sample.state = {
            ...sample.state,
            camera: { ...sample.state.camera, ...camera },
          };
        if (opts.quality) sample.quality = opts.quality;
        if (opts.parallax) sample.parallax = opts.parallax;
        return sample;
      };
      const sample = get(deck, i, hostMs, loc);
      if (loc && info.simulations?.length)
        loc = {
          ...loc,
          vars: simulationVars(loc, info, sample.clock?.sceneMs ?? 0),
        };
      const editing = opts.canvasOverview
        ? {
            ...sample,
            state: {
              ...sample.state,
              camera: {
                ...sample.state.camera,
                x: deck.width / 2,
                y: deck.height / 2,
                zoom: 1,
                tiltX: 0,
                tiltY: 0,
                roll: 0,
              },
            },
          }
        : sample;
      const result: Obj = scene(
        deck,
        editing,
        i,
        issues,
        opts,
        1,
        catalog,
        sequence > 0,
        probe,
        !!prepareTransition,
        (lag) => get(deck, i, editing.clock!.stepMs - lag, loc),
      );
      // Timeline probes expose only requested geometry and editable style.
      if (opts.canvasOverview) result.cameraState = sample.state.camera;
      if (opts.timelineProbe) {
        const probe: Record<string, Obj> = Object.create(null);
        for (const id of opts.timelineProbe) {
          const o = sample.state.elements[id];
          if (!o) continue;
          const row: Obj = {};
          for (const key of [
            "x",
            "y",
            "z",
            "w",
            "h",
            "scale",
            "rotateX",
            "rotateY",
            "rotateZ",
            "opacity",
            "visible",
          ])
            if (o[key] != null) row[key] = o[key];
          if (o.style) {
            row.style = {};
            for (const key of ["bg", "color", "fontSize", "strokeWidth"])
              if (o.style[key] != null) row.style[key] = o.style[key];
          }
          probe[id] = row;
        }
        result.timelineProbe = probe;
      }
      if (loc && rows(info).length && !opts.noViews) {
        const stage = stages(info).find((s) => s.id === loc.stageId);
        const panes = layoutPanes(root, info, loc, sample.layout, opts);
        if (!info.viewLayout && !loc.override) result.nodes = [];
        for (const pane of panes) {
          const c = loc.columns[pane.id],
            sub = subdeck(root, pane.sceneId);
          if (!c) continue;
          pane.missing = !!c.missing;
          const chapter =
            pane.adaptive &&
            (sub.plan.document.steps[c.step - 1]?.title ||
              Object.values(sub.states[0].S.elements).find(
                (o) => o["x-role"] === "Title",
              )?.content);
          if (pane.showStage)
            pane.caption = c.missing
              ? stage?.title
              : chapter ||
                (stage?.title ? stage.title + " · " : "") +
                  c.step +
                  " / " +
                  sub.plan.steps.length;
          if (c.missing) continue;
          const time =
            loc.soloClock?.viewId === pane.id ? ms : (c.ms ?? hostMs);
          const frame = scene(
            sub,
            get(sub, c.step, time, c, pane.pose[2]),
            c.step,
            [],
            opts,
            pane.pose[2],
            catalog,
            sequence > 0,
            probe,
            false,
            (lag) =>
              get(
                sub,
                c.step,
                Math.min(sub.plan.steps[c.step - 1]?.durationMs ?? 0, time) -
                  lag,
                c,
                pane.pose[2],
              ),
          );
          issues.push(...frame.issues);
          pane.frame = frame;
          if (pane.narrow) {
            const target = get(
              sub,
              c.step,
              sub.plan.steps[c.step - 1]?.durationMs ?? 0,
              c,
            );
            pane.roles = Object.values(target.state.elements)
              .filter(
                (o) =>
                  ["Heading", "Title", "Body", "Caption"].includes(
                    o["x-role"],
                  ) &&
                  o.visible !== false &&
                  (o.opacity ?? 1) > 0 &&
                  c.layers?.[o["x-layerId"]] !== false,
              )
              .sort((a, b) => a.y - b.y)
              .map((o) => [
                o["x-role"],
                o["x-source"] ?? o.content ?? o.text ?? "",
              ]);
          }
        }
        result.panes = panes;
        result.frameMode = loc.mode;
        result.issues = issues;
      }
      if (loc) result.highlights = loc.highlights;
      if (opts.preview)
        result.preview = {
          camera: result.cameraState,
          step_index: i,
          position_ms: ms,
          scene_id: sid || result.scene,
          stage: loc?.stageId,
          progress: loc?.progress,
          mode: loc?.mode,
          columns: loc?.columns,
          selected: loc?.selected,
          highlights: loc?.highlights,
          tracking: loc?.tracking,
          interaction_sequence: x?.serial,
          variables: opts.simulate ? { ...x?.shared, ...loc?.vars } : undefined,
          stage_id: opts.simulate ? loc?.stageId : undefined,
          stack: x?.stack.map((f) => f.local.sceneId),
          // Authoring can freeze the resolved branch, without retaining a
          // navigation stack, media clock, input history or callbacks. Rebase
          // the focused scene as the root of its own local editing plan.
          branch:
            opts.simulate && opts.captureSimulation && x && loc
              ? {
                  state: {
                    serial: x.serial,
                    index: i,
                    local: { ...loc, step: i, soloClock: undefined },
                    shared: x.shared,
                    stack: [],
                    undoDepth: 0,
                  },
                  ms: hostMs,
                }
              : undefined,
        };
      if (edits) result.edits = edits;
      const packed = sequence ? stream.encode(result, sequence, base) : result;
      return probe ? probe.finish(packed) : JSON.stringify(packed);
    } catch (e) {
      if (!opts.preview) throw e;
      const code =
        e instanceof Error && /^[A-Z_]+$/.test(e.message)
          ? e.message
          : "PREVIEW_FAILED";
      return JSON.stringify({
        version: SCENE_VERSION,
        preview: { error: code },
      });
    }
  };
}

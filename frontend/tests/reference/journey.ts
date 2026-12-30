import {
  type SimulationTrack,
  recordSimulationInput,
  resetSimulationInputs,
  scenePosition,
  simulationVars,
} from "./simulationInput";
import { zoomAt, unitView, type ZoomView } from "../../engine/wheel";
import type { Obj, Plan } from "./plan";
import {
  dict,
  evaluate,
  fail,
  finite,
  get,
  initial,
  own,
  resolveBindings,
  valueFor,
} from "./expressions";
import {
  clamp,
  atStageTime,
  comparison,
  duration,
  localPlan,
  modes,
  related,
  rows,
  setStage,
  stages,
  type Column,
  type Comparison,
  type ViewPose,
} from "./stages";

// The desktop leader and the standalone file both use this state machine.
// It consumes JSON values, never a script, template, or function from a slide.
// Clocks, frame interpolation and input de-duplication belong to the leader.
export type Location = SimulationTrack &
  Comparison &
  ViewPose & {
    sceneId: string;
    // The shared playback clock can drive a focused column while its
    // containing slide stays on the exact frame where focus began.
    soloClock?: {
      viewId: string;
      parent: Pick<
        ClockFrame,
        "status" | "direction" | "durationMs" | "positionMs"
      >;
    };
    step: number;
    vars: Obj;
    layers: Obj;
    selected: string[];
    selectedScene?: string;
    selectedView?: string;
    highlights: Obj[];
    tracking: boolean;
    unmatched?: boolean;
  };
type ClockFrame = {
  stepId: string | null;
  durationMs: number;
  positionMs: number;
  direction: string;
  status: string;
  strokes: Obj[];
  view: Obj;
  clipId: string;
  clipPlaying: boolean;
  clipMs: number;
};
type ReturnFrame = ClockFrame & {
  local: Location;
  index: number;
  route?: boolean;
};
export type Exploration = {
  serial: number;
  index: number;
  stack: ReturnFrame[];
  local: Location;
  shared: Obj;
  sharedTrack?: Obj[];
  problem?: string;
  undoDepth: number;
};
type Moment = ClockFrame & { explore: Exploration };
type Result = { data: Moment; exit?: boolean };
const copy = <T>(v: T): T => JSON.parse(JSON.stringify(v));
const clock = (s: Obj): ClockFrame => ({
  stepId: s.stepId ?? null,
  durationMs: s.durationMs ?? 0,
  positionMs: s.positionMs ?? 0,
  direction: s.direction ?? "forward",
  status: s.status ?? "idle",
  strokes: s.strokes ?? [],
  view: s.view ?? { zoom: 1, center: [0.5, 0.5] },
  clipId: s.clipId ?? "",
  clipPlaying: !!s.clipPlaying,
  clipMs: s.clipMs ?? 0,
});
export function sceneDef(plan: Plan, id: string): Obj {
  return get(plan.document.meta["x-scenes"], id) ?? {};
}
// An empty stepId explicitly means Base. An omitted stepId matches any
// stop. Hit testing, keyboard dispatch and speaker choices must agree.
export function eventsAt(scene: Obj, stepId: string): Obj[] {
  return (
    scene.events?.filter(
      (e: Obj) => !own(e.on, "stepId") || e.on.stepId === stepId,
    ) ?? []
  );
}
// A local simulation has only its own timeline. A jump there changes the
// active timeline without creating a return frame. Real routes use stops.
export function localTimeline(plan: Plan, x?: Exploration) {
  if (!x) return false;
  const meta = plan.document.meta;
  return (
    (!!x.stack.length && !x.stack.at(-1)?.route) ||
    (!!meta["x-previewTargets"] && x.local.sceneId !== meta["x-sceneId"])
  );
}
const sharedDef = (d: Obj) => d.scope === "session" || d.shared === true;
function variableDefs(plan: Plan, info: Obj): Obj[] {
  return [
    ...(plan.document.meta["x-variables"] ?? []),
    ...(info.variables ?? []),
  ];
}
export function defaults(plan: Plan, scene: Obj, shared: Obj) {
  const vars = dict();
  for (const def of variableDefs(plan, scene)) {
    const dest = sharedDef(def) ? shared : vars;
    if (!own(dest, def.id)) dest[def.id] = initial(def);
  }
  const layers = dict<boolean>();
  for (const layer of scene.layers ?? [])
    layers[layer.id] = layer.visible !== false;
  return { vars, layers };
}
function location(p: Plan, sceneId: string, shared: Obj): Location {
  const scene = sceneDef(p, sceneId);
  const loc: Location = {
    sceneId,
    step: 0,
    ...defaults(p, scene, shared),
    ...comparison(scene),
    selected: [],
    highlights: [],
    tracking: false,
  };
  for (const v of rows(scene)) {
    loc.columns[v.id] = {
      sceneId: v.sceneId,
      step: 0,
      ms: 0,
      ...defaults(p, sceneDef(p, v.sceneId), shared),
    };
  }
  return loc;
}
export function initExplore(plan: Plan, index: number): Exploration {
  const shared = dict();
  const sceneId =
    plan.stops?.[index]?.sceneId ?? plan.document.meta["x-sceneId"] ?? "";
  const local = location(plan, sceneId, shared);
  local.step = plan.stops?.[index]?.stepIndex ?? index;
  return { serial: 0, index, local, shared, stack: [], undoDepth: 0 };
}
const checkedIndex = (n: number, max: number) => {
  if (!Number.isSafeInteger(n) || n < 0 || n > max) fail("OFF_ROUTE");
  return n;
};
function validPose(value: Obj) {
  const pose = dict<number>();
  for (const [k, min, max] of [
    ["x", -1e7, 1e7],
    ["y", -1e7, 1e7],
    ["zoom", 0.001, 128],
    ["perspective", 100, 1e7],
    ["roll", -360, 360],
    ["tiltX", -85, 85],
    ["tiltY", -85, 85],
  ] as const) {
    if (!own(value, k)) continue;
    if (!finite(value[k])) fail("INVALID_CAMERA");
    pose[k] = clamp(value[k], min, max);
  }
  if (!Object.keys(pose).length) fail("INVALID_CAMERA");
  return pose;
}

export class Journey {
  private history: Moment[] = [];
  private gesture = "";
  constructor(
    readonly plan: Plan,
    readonly keep = false,
  ) {}
  run(s: Obj, input: Obj): Result {
    const p = this.plan,
      meta = p.document.meta;
    const start = input.type === "start";
    const old: Moment = {
      ...clock(s),
      explore:
        start || !s.explore ? initExplore(p, input.value ?? 0) : s.explore,
    };
    const data = copy(old);
    let x = data.explore;
    delete x.problem;
    let exit = false;
    let navigated = false;
    let changed = false;
    let moveHistory = false;
    const visited = new Set<string>(),
      notices = new Set<string>();
    const scene = () => sceneDef(p, x.local.sceneId);
    const nested = () => localTimeline(p, x);
    const timeline = () => (nested() ? localPlan(p, x.local.sceneId) : p);
    const current = () => (nested() ? x.local.step : x.index);
    const stepId = () =>
      nested()
        ? (timeline().document.steps[current() - 1]?.id ?? "")
        : (p.stops?.[current()]?.stepId ?? data.stepId ?? "");
    const clean = () => {
      data.view = { zoom: 1, center: [0.5, 0.5] };
      data.clipId = "";
      data.clipPlaying = false;
      data.clipMs = 0;
      if (!this.keep) data.strokes = [];
    };
    const pause = () => {
      if (data.status === "playing") data.status = "paused";
    };
    function syncStage() {
      const def = scene(),
        list = stages(def);
      const key = stepId();
      const named = list.find(
        (stage) => stage.stepId !== undefined && stage.stepId === key,
      );
      const fallback = list[x.local.step];
      const stage =
        named ?? (fallback?.stepId === undefined ? fallback : undefined);
      if (stage) {
        const timed =
          stage.durationMs > 0 && data.durationMs > 0 && x.local.step > 0;
        setStage(
          p,
          def,
          x.local,
          stage.id,
          timed ? data.positionMs / data.durationMs : 1,
        );
        if (timed) x.local.followMs = data.durationMs;
      } else {
        delete x.local.followMs;
        delete x.local.beforeSolo;
      }
    }
    function scrubStage(stageId: string, progress: number) {
      const l = x.local,
        def = scene();
      const list = stages(def),
        stage = list.find((item) => item.id === stageId);
      setStage(p, def, l, stageId, progress);
      pause();
      // Direct scrubbing also moves the host cursor when the stage has a
      // corresponding stop. Its next/previous actions now start here.
      const line = timeline(),
        sub = nested(),
        rootStop = !sub && p.stops?.[x.index];
      const order = list.indexOf(stage!);
      const localIndex =
        stage?.stepId === undefined
          ? order
          : stage.stepId === ""
            ? 0
            : rootStop
              ? p.stops!.find(
                  (q) =>
                    q.routeIndex === rootStop.routeIndex &&
                    q.stepId === stage.stepId,
                )?.stepIndex
              : line.document.steps.findIndex((q) => q.id === stage.stepId) + 1;
      if (localIndex === undefined || localIndex < 0) return;
      const n = rootStop
        ? p.stops!.findIndex(
            (q) =>
              q.routeIndex === rootStop.routeIndex &&
              q.stepIndex === localIndex,
          )
        : localIndex;
      if (n < 0 || n > line.steps.length) return;
      // An explicitly assigned stage wins over an implicit index.
      const key = rootStop
        ? p.stops![n].stepId
        : (line.document.steps[n - 1]?.id ?? "");
      if (list.some((s) => s !== stage && s.stepId === key)) return;
      l.step = localIndex;
      if (!sub) {
        x.index = n;
        data.stepId = line.document.steps[n - 1]?.id ?? null;
      }
      data.durationMs = duration(line, n);
      if (stage?.durationMs > 0 && localIndex > 0 && data.durationMs > 0)
        l.followMs = data.durationMs;
      data.positionMs = l.followMs ? l.followMs * l.progress : data.durationMs;
      data.status = data.positionMs < data.durationMs ? "paused" : "idle";
      data.direction = "forward";
    }
    function position(
      n: number,
      playing = false,
      reverse = false,
      reset = false,
    ) {
      const sub = nested(),
        line = timeline();
      checkedIndex(n, line.steps.length);
      const sid = sub
        ? x.local.sceneId
        : (p.stops?.[n]?.sceneId ?? meta["x-sceneId"] ?? "");
      const enter = reset || x.local.sceneId !== sid;
      if (enter) x.local = location(p, sid, x.shared);
      if (!sub) {
        x.index = n;
        data.stepId = p.document.steps[n - 1]?.id ?? null;
      }
      x.local.step = sub ? n : (p.stops?.[n]?.stepIndex ?? n);
      data.durationMs = duration(line, n);
      data.positionMs = playing && !reverse ? 0 : data.durationMs;
      data.direction = reverse ? "reverse" : "forward";
      data.status = playing && data.durationMs > 0 ? "playing" : "idle";
      if (enter && x.sharedTrack) {
        x.local.tracking = true;
        x.local.highlights = x.sharedTrack;
      }
      syncStage();
      if (enter) fire({ type: "enter" });
      // An entry chain belongs to the page change, not a second click.
      if (
        !reverse &&
        !input.static &&
        !navigated &&
        data.status === "idle" &&
        x.local.step === 0 &&
        current() === n &&
        line.steps[n]?.enter &&
        (input.type === "start" ||
          input.type === "next" ||
          input.type === "settle")
      ) {
        position(n + 1, true);
        return;
      }
      if (data.status === "idle" && x.local.sceneId === sid && current() === n)
        fire({ type: "stop" });
    }
    function finishColumn() {
      const l = x.local,
        solo = l.soloClock;
      if (!solo) return;
      const col = l.columns[solo.viewId];
      if (data.direction === "reverse") col.step--;
      col.ms = duration(localPlan(p, col.sceneId), col.step);
      Object.assign(data, solo.parent);
      delete l.soloClock;
    }
    function rememberStage() {
      const l = x.local,
        saved = l.beforeSolo;
      if (!saved) return;
      saved.followMs = l.followMs;
      for (const [id, column] of Object.entries(saved.columns)) {
        const { step, ms, missing } = l.columns[id];
        Object.assign(column, { step, ms, missing });
      }
    }
    // Layout changes stay on the shared stage clock. Only a local seek or
    // step detaches the column. The suspended clock belongs to Back, not K.
    function detachColumn() {
      const l = x.local;
      if (l.beforeSolo && l.mode === "single") {
        l.beforeSolo.status ??= data.status;
        data.status = "idle";
      } else pause();
      delete l.followMs;
    }
    function playColumn(viewId: string, forward: boolean) {
      const l = x.local,
        col = l.columns[viewId];
      const dir = forward ? "forward" : "reverse";
      if (l.followMs && data.status === "playing" && data.direction !== dir) {
        data.direction = dir;
        return;
      }
      if (l.soloClock) {
        if (data.status === "paused" || data.direction !== dir) {
          data.direction = dir;
          data.status = "playing";
          return;
        }
        finishColumn();
      }
      const line = localPlan(p, col.sceneId);
      const target = col.missing ? 0 : col.step + (forward ? 1 : -1);
      if (target < 0 || target > line.steps.length) {
        if (l.beforeSolo) control({ type: "compare", returnToGroup: true });
        return;
      }
      detachColumn();
      const transition = forward ? target : col.step;
      const length = duration(line, transition);
      if (!length || col.missing) {
        col.step = target;
        col.ms = duration(line, target);
        col.missing = false;
        return;
      }
      const { status, direction, durationMs, positionMs } = data;
      l.soloClock = {
        viewId,
        parent: { status, direction, durationMs, positionMs },
      };
      // On reverse, sample the very same transition backwards. Only its
      // completion commits the preceding stop, even for zero-duration steps.
      data.direction = dir;
      data.durationMs = length;
      data.positionMs = forward ? 0 : Math.min(col.ms, length);
      data.status = "playing";
      col.step = transition;
      col.ms = data.positionMs;
    }
    function finish() {
      if (x.local.soloClock) return finishColumn();
      const oldLocation = x.local;
      const focus =
        x.local.mode === "single" && x.local.followMs
          ? x.local.beforeSolo
          : undefined;
      const n = current();
      if (
        data.direction === "reverse" &&
        timeline().steps[n - 1]?.enter &&
        n > 1 &&
        !nested()
      ) {
        position(n - 1, true, true);
        if (data.durationMs === 0) position(n - 2, false, true);
        return;
      }
      position(
        n - (data.direction === "reverse" ? 1 : 0),
        false,
        data.direction === "reverse",
      );
      // Completing an inherited stage updates the board's return position
      // without dismissing the focused view or advancing another step.
      if (focus && x.local === oldLocation && x.local.mode === "single") {
        x.local.beforeSolo = focus;
        rememberStage();
      }
    }
    function back(home: boolean) {
      if (!x.stack.length) fail("NO_RETURN");
      const saved = home ? x.stack[0] : x.stack[x.stack.length - 1];
      x.stack.length = home ? 0 : x.stack.length - 1;
      const { local, index, route: _, ...rest } = saved;
      x.local = local;
      x.index = index;
      if (x.sharedTrack) {
        local.highlights = x.sharedTrack;
        local.tracking = x.sharedTrack.length > 0;
      }
      Object.assign(data, rest);
      pause();
    }
    function page(forward: boolean) {
      const l = x.local;
      // Remote clickers, presenter buttons, keyboard navigation and the next
      // frame prediction all take this path while a column is in focus.
      if (l.mode === "single" && (l.beforeSolo || l.soloClock)) {
        playColumn(l.active[0], forward);
        return;
      }
      data.clipId = "";
      data.clipPlaying = false;
      data.clipMs = 0;
      data.view = unitView();
      for (const column of Object.values(l.columns)) delete column.viewport;
      const dir = forward ? "forward" : "reverse";
      if (
        data.status === "paused" ||
        (data.status === "playing" && data.direction !== dir)
      ) {
        data.status = "playing";
        data.direction = dir;
        return;
      }
      if (data.status === "playing") {
        finish();
        if (navigated) return;
      }
      if (data.status === "ended" && forward) {
        exit = true;
        return;
      }
      const n = current(),
        count = timeline().steps.length;
      if (!forward && !n) return;
      if (forward && n === count) {
        if (x.stack.length) back(false);
        else data.status = "ended";
        return;
      }
      clean();
      // The active step always refers to the forward transition, including
      // reverse motion. Only settling at zero chooses the previous snapshot.
      if (!forward && duration(timeline(), n) === 0)
        position(n - 1, false, true);
      else position(n + (forward ? 1 : 0), true, !forward);
    }
    function navigate(a: Obj) {
      if (navigated) fail("MULTIPLE_NAVIGATION");
      navigated = true;
      if (a.type === "return" || a.type === "home")
        return back(a.type === "home");
      if (a.type === "jump") {
        const dest =
          !p.stops?.length && get(meta["x-previewTargets"], a.slideId);
        if (dest) {
          const line = localPlan(p, dest);
          const n = a.stepId
            ? line.document.steps.findIndex((s) => s.id === a.stepId) + 1
            : 0;
          if (a.stepId && !n) fail("DANGLING_STEP");
          x.stack = [];
          clean();
          x.local = location(p, dest, x.shared);
          position(n, false, false, true);
          return;
        }
        const i = (p.stops ?? []).findIndex(
          (q) => q.slideId === a.slideId && q.stepId === (a.stepId ?? ""),
        );
        if (i < 0) fail("OFF_ROUTE");
        x.stack = [];
        clean();
        position(i, false, false, true);
        return;
      }
      if (x.stack.length >= 8) fail("SCENE_DEPTH");
      if (!get(meta["x-subplans"], a.sceneId)) fail("DANGLING_SCENE");
      if (
        a.sceneId === x.local.sceneId ||
        x.stack.some((frame) => frame.local.sceneId === a.sceneId)
      )
        fail("SCENE_CYCLE");
      x.stack.push({ ...clock(data), index: x.index, local: x.local });
      clean();
      data.strokes = [];
      x.local = location(p, a.sceneId, x.shared);
      position(0, false, false, true);
    }
    function select(ids: string[], sid: string, viewId?: string) {
      const local = x.local;
      if (
        !Array.isArray(ids) ||
        ids.length > 4096 ||
        ids.some((id) => typeof id !== "string")
      )
        fail("INVALID_VALUE");
      if (
        local.selected.length === ids.length &&
        local.selectedScene === sid &&
        local.selectedView === viewId &&
        ids.every((id, i) => id === local.selected[i])
      )
        return;
      local.selected = ids;
      local.selectedScene = sid;
      local.selectedView = viewId;
      fire({
        type: "selection",
        sceneId: sid,
        viewId,
        elementId: ids[0] ?? "",
        selection: ids,
      });
    }
    function emphasize(id: string, sid: string, explicit?: string[]) {
      const l = x.local;
      const match = explicit
        ? explicit.map((elementId) => ({ sceneId: sid, elementId }))
        : id
          ? related(meta["x-links"] ?? [], sid, id)
          : [];
      l.highlights =
        l.sync?.highlight === false
          ? match.filter((p) => p.sceneId === sid)
          : match;
      l.unmatched =
        !!id && !explicit && rows(scene()).length > 0 && match.length === 1;
    }
    function trackTime(target: Location | Column) {
      return "ms" in target
        ? scenePosition(localPlan(p, target.sceneId), target.step, target.ms)
        : scenePosition(
            timeline(),
            current(),
            x.local.soloClock?.parent.positionMs ?? data.positionMs,
          );
    }
    function syncInputs() {
      const update = (target: Location | Column, source: Obj) => {
        if (source.simulations?.length)
          target.vars = simulationVars(target, source, trackTime(target));
      };
      update(x.local, scene());
      for (const column of Object.values(x.local.columns))
        update(column, sceneDef(p, column.sceneId));
    }
    function recordInput(
      target: Location | Column,
      source: Obj,
      id: string,
      value: unknown,
    ) {
      if (source.simulations?.length)
        recordSimulationInput(target, source, trackTime(target), id, value);
    }
    function fire(evt: Obj) {
      const local = x.local;
      const channel: Column | undefined = evt.viewId
        ? get(local.columns, evt.viewId)
        : undefined;
      const sid = channel?.sceneId ?? evt.sceneId ?? local.sceneId;
      const source = sceneDef(p, sid),
        target = channel ?? local;
      const sourceStep = channel
        ? (localPlan(p, channel.sceneId).document.steps[channel.step - 1]?.id ??
          "")
        : stepId();
      const ctx = {
        vars: target.vars,
        shared: x.shared,
        tables: meta["x-tables"],
        input: evt,
      };
      const issues: string[] = [];
      const bindings = source.bindings?.length
        ? resolveBindings(source, ctx, issues)
        : {};
      const evaluateNow = (expr: any, fallback: any = false) => {
        try {
          return evaluate(expr, { ...ctx, ref: (key) => get(bindings, key) });
        } catch (err) {
          notices.add((err as Error).message);
          return fallback;
        }
      };
      // All guards see one snapshot. Actions can then intentionally read an
      // earlier assignment in this same batch.
      const events = eventsAt(source, sourceStep);
      const fallbackHover =
        evt.type === "activate" &&
        !events.some(
          (e) =>
            ["activate", "click"].includes(e.on.type) &&
            (!e.on.elementId || e.on.elementId === evt.elementId),
        );
      const matching = events.filter((e: Obj) => {
        const on = e.on;
        if (evt.type === "widget") {
          return (
            e.id === evt.eventId &&
            (e.when === undefined || !!evaluateNow(e.when, e.fallback ?? false))
          );
        }
        const type =
          on.type === evt.type ||
          (fallbackHover && on.type === "hover") ||
          (evt.type === "activate" &&
            (on.type === "click" || (on.type === "key" && !!evt.key)));
        if (
          !type ||
          (on.elementId && on.elementId !== evt.elementId) ||
          (on.key && on.key !== evt.key)
        )
          return false;
        return (
          e.when === undefined || !!evaluateNow(e.when, e.fallback ?? false)
        );
      });
      for (const e of matching) {
        const key = JSON.stringify([sid, e.id]);
        if (visited.has(key) || visited.size > 128) fail("EVENT_LOOP");
        visited.add(key);
      }
      for (const e of matching) {
        changed = true;
        for (const a of e.actions) {
          switch (a.type) {
            case "openScene":
            case "return":
            case "home":
            case "jump":
              navigate(a);
              break;
            case "select":
              select(a.ids ?? [a.elementId ?? evt.elementId], sid, evt.viewId);
              break;
            case "highlight":
              emphasize(a.elementId ?? evt.elementId, sid, a.ids);
              break;
            case "setVariable": {
              const def = variableDefs(p, source).find(
                (d) => d.id === a.variableId,
              );
              if (!def) fail("DANGLING_VARIABLE");
              const value = evaluateNow(
                a.expr ?? a.value,
                a.fallback ?? initial(def),
              );
              const dest = sharedDef(def) ? x.shared : target.vars;
              dest[def.id] = valueFor(def, value);
              recordInput(target, source, def.id, dest[def.id]);
              break;
            }
            default:
              control({ ...a, viewId: a.viewId ?? evt.viewId });
          }
        }
      }
      if (evt.type === "activate" && evt.elementId && !matching.length) {
        if (!local.tracking) emphasize(evt.elementId, sid);
        select([evt.elementId], sid, evt.viewId);
        changed = true;
      }
    }
    function control(a: Obj) {
      const l = x.local;
      const v: Column | undefined = a.viewId
        ? get(l.columns, a.viewId)
        : undefined;
      if (a.viewId && !v) fail("DANGLING_VIEW");
      const dest = v ?? l;
      const def = sceneDef(p, dest.sceneId);
      const affected: ViewPose[] =
        v && l.linked ? Object.values(l.columns) : [dest];
      changed = true;
      switch (a.type) {
        case "widget": {
          const widget = (def.controls ?? []).find(
            (c: Obj) => c.id === a.controlId,
          );
          if (!widget) fail("DANGLING_CONTROL");
          let value = a.value;
          if (widget.kind !== "button") {
            const variable = variableDefs(p, def).find(
              (d) => d.id === widget.variableId,
            );
            if (!variable) fail("DANGLING_VARIABLE");
            value = valueFor(variable!, value);
            if (widget.kind === "slider" || widget.kind === "handle") {
              const min = widget.min ?? 0,
                max = widget.max ?? 100,
                step = widget.step ?? 1;
              if (
                typeof value !== "number" ||
                !Number.isFinite(value) ||
                value < min ||
                value > max
              )
                fail("INVALID_RANGE");
              value = clamp(
                Number(
                  (min + Math.round((value - min) / step) * step).toPrecision(
                    13,
                  ),
                ),
                min,
                max,
              );
            }
            if (
              widget.kind === "options" &&
              widget.options?.length &&
              !widget.options.includes(value)
            )
              fail("INVALID_ENUM");
            const vars = sharedDef(variable!) ? x.shared : dest.vars;
            vars[variable!.id] = value;
            recordInput(dest, def, variable!.id, value);
          }
          if (widget.eventId)
            fire({
              type: "widget",
              eventId: widget.eventId,
              value,
              viewId: a.viewId,
              elementId: widget.elementId,
            });
          break;
        }
        case "resetControls": {
          resetSimulationInputs(dest, def, dest.vars);
          for (const widget of def.controls ?? []) {
            const variable = variableDefs(p, def).find(
              (d) => d.id === widget.variableId,
            );
            if (variable)
              (sharedDef(variable) ? x.shared : dest.vars)[variable.id] =
                initial(variable);
          }
          break;
        }
        case "visitPage": {
          // A temporary visit uses a real route occurrence. It can be
          // nested with subscenes, even when the route revisits a page.
          if (!Number.isSafeInteger(a.index) || !p.stops?.[a.index])
            fail("OFF_ROUTE");
          if (x.stack.length >= 8) fail("SCENE_DEPTH");
          x.stack.push({
            ...clock(data),
            index: x.index,
            local: x.local,
            route: true,
          });
          clean();
          data.strokes = [];
          position(a.index, false, false, true);
          break;
        }
        case "hold":
          if (data.status === "paused") data.status = "playing";
          else pause();
          break;
        case "return":
        case "home":
          navigate(a);
          break;
        case "toggleLayer": {
          if (!own(dest.layers, a.layerId)) fail("DANGLING_LAYER");
          if (a.visible !== undefined && typeof a.visible !== "boolean")
            fail("INVALID_VALUE");
          dest.layers[a.layerId] = a.visible ?? !dest.layers[a.layerId];
          break;
        }
        case "track": {
          l.tracking = a.locked ?? !l.tracking;
          if (!l.tracking) {
            l.highlights = [];
            l.selected = [];
            l.unmatched = false;
          }
          if (a.shared || x.sharedTrack) x.sharedTrack = l.highlights;
          break;
        }
        case "sync": {
          if (!l.sync || !["stage", "time", "highlight"].includes(a.key))
            fail("INVALID_VALUE");
          l.sync[a.key as keyof typeof l.sync] = !!a.value;
          if (!l.sync.highlight && l.selectedScene)
            l.highlights = l.highlights.filter(
              (p) => p.sceneId === l.selectedScene,
            );
          break;
        }
        case "compare": {
          // Changing the layout keeps an independently advanced column.
          // The explicit Back command restores the pre-focus composition.
          const back = a.returnToGroup && l.beforeSolo;
          const mode = back?.mode ?? a.mode ?? l.mode;
          const dynamic =
            !!scene().viewLayout ||
            ["focus", "summary", "row"].includes(mode) ||
            !!l.override;
          if (a.linked !== undefined && !a.mode) {
            l.linked = !!a.linked;
            break;
          }
          if (
            !back &&
            l.soloClock &&
            mode === "single" &&
            (a.ids?.[0] ?? a.viewId ?? l.active[0]) === l.active[0]
          )
            break;
          finishColumn();
          if (
            !back &&
            ((dynamic && !l.beforeSolo) ||
              (mode === "single" && l.mode !== "single" && !dynamic))
          ) {
            l.beforeSolo = copy({
              mode: l.mode,
              override: l.override,
              active: l.active,
              linked: l.linked,
              columns: l.columns,
              followMs: l.followMs,
            });
          } else if (back && l.beforeSolo) {
            const saved = l.beforeSolo;
            for (const [id, column] of Object.entries(saved.columns)) {
              const { vars, layers } = l.columns[id];
              l.columns[id] = { ...column, vars, layers };
            }
            l.linked = saved.linked;
            l.followMs = saved.followMs;
            if (saved.status) data.status = saved.status;
          }
          if (back || (!dynamic && mode !== "single")) {
            if (
              l.beforeSolo &&
              !back &&
              !l.followMs &&
              data.status === "paused"
            ) {
              data.positionMs = data.durationMs;
              data.status = "idle";
            }
            delete l.beforeSolo;
          }
          l.active = modes(
            scene(),
            mode,
            back?.active ?? a.ids ?? (a.viewId ? [a.viewId] : l.active),
          );
          l.mode = mode;
          l.override = back ? !!back.override : dynamic;
          if (a.linked !== undefined) l.linked = !!a.linked;
          break;
        }
        case "columnStep": {
          if (!v) fail("DANGLING_VIEW");
          if (
            a.play === true &&
            l.mode === "single" &&
            a.viewId === l.active[0] &&
            Math.abs(a.step - v.step) === 1
          ) {
            playColumn(a.viewId, a.step > v.step);
            break;
          }
          finishColumn();
          detachColumn();
          const line = localPlan(p, v.sceneId);
          v.step = checkedIndex(a.step, line.steps.length);
          const progress = a.progress ?? 1;
          if (!finite(progress)) fail("INVALID_POSITION");
          const length = duration(line, v.step);
          v.ms = length * clamp(progress, 0, 1);
          v.missing = false;
          if (
            l.mode === "single" &&
            l.active[0] === a.viewId &&
            v.ms < length
          ) {
            const { status, direction, durationMs, positionMs } = data;
            l.soloClock = {
              viewId: a.viewId,
              parent: { status, direction, durationMs, positionMs },
            };
            data.durationMs = length;
            data.positionMs = v.ms;
            data.direction = "forward";
            data.status = "paused";
          }
          break;
        }
        case "setStage":
          finishColumn();
          if (input.type === "event" && input.event === a)
            scrubStage(a.stageId, a.progress ?? 1);
          else setStage(p, scene(), l, a.stageId, a.progress ?? 1);
          break;
        case "viewport": {
          if (
            !finite(a.factor) ||
            a.factor <= 0 ||
            !Array.isArray(a.point) ||
            a.point.length !== 2 ||
            !a.point.every(
              (n: unknown) => finite(n) && Number(n) >= 0 && Number(n) <= 1,
            )
          )
            fail("INVALID_VALUE");
          pause();
          if (v) {
            for (const item of affected)
              item.viewport = zoomAt(
                item.viewport ?? unitView(),
                a.factor,
                a.point,
              );
          } else data.view = zoomAt(data.view as ZoomView, a.factor, a.point);
          break;
        }
        case "camera": {
          pause();
          const pose = validPose(a.camera);
          for (const item of affected)
            item.camera = { ...item.camera, ...pose };
          break;
        }
        case "fan": {
          if (!finite(a.spacing)) fail("INVALID_VALUE");
          pause();
          for (const item of affected) item.fan = clamp(a.spacing, -2048, 2048);
          break;
        }
        case "space": {
          // Only declarations from a validated event can create a preset.
          if (
            ![
              "explode",
              "assemble",
              "stack",
              "peel",
              "focus",
              "orbit",
              "front",
              "flip",
              "restoreCamera",
            ].includes(a.action)
          )
            fail("INVALID_ACTION");
          pause();
          const list = (dest.effects ??= []);
          if (a.action === "restoreCamera") {
            delete dest.camera;
            for (let i = list.length - 1; i >= 0; i--)
              if (["focus", "orbit", "front"].includes(list[i].action)) {
                list.splice(i, 1);
                break;
              }
          } else if (a.action === "assemble") {
            delete dest.fan;
            for (let i = list.length - 1; i >= 0; i--)
              if (["stack", "peel", "explode"].includes(list[i].action)) {
                list.splice(i, 1);
                break;
              }
          } else {
            if (list.length >= 64) fail("EXPRESSION_LIMIT");
            list.push({
              ...a,
              ids: a.ids ?? (def.planes ?? []).map((o: Obj) => o.id),
            });
          }
          break;
        }
        case "restore": {
          for (const item of [l, ...Object.values(l.columns)]) {
            delete item.viewport;
            delete item.camera;
            delete item.effects;
            delete item.fan;
          }
          data.view = { zoom: 1, center: [0.5, 0.5] };
          break;
        }
        case "reset": {
          finishColumn();
          const n = l.step;
          x.local = location(p, l.sceneId, x.shared);
          x.local.step = n;
          syncStage();
          clean();
          break;
        }
        default:
          fail("INVALID_ACTION");
      }
    }
    try {
      const event = input.event ?? {};
      if (x.local.soloClock)
        x.local.columns[x.local.soloClock.viewId].ms = data.positionMs;
      if (x.local.followMs) {
        x.local = atStageTime(p, scene(), x.local, data.positionMs);
        if (x.local.mode === "single") rememberStage();
      }
      if (input.type === "event") syncInputs();
      switch (input.type) {
        case "start":
        case "jump":
          x.stack = [];
          if (localTimeline(p, x))
            x.local = location(p, meta["x-sceneId"], x.shared);
          clean();
          position(input.value ?? 0, false, false, true);
          break;
        case "next":
        case "prev":
          page(input.type === "next");
          break;
        case "settle":
          finish();
          break;
        case "reset":
          control({ type: "restore" });
          break;
        case "event": {
          switch (event.type) {
            case "undo": {
              const last = this.history[this.history.length - 1];
              if (!last) fail("NOTHING_TO_UNDO");
              Object.assign(data, copy(last));
              x = data.explore;
              pause();
              moveHistory = true;
              break;
            }
            case "activate":
            case "key":
            case "hover":
            case "drag":
            case "click":
              fire(
                event.type === "click" ? { ...event, type: "activate" } : event,
              );
              break;
            default:
              control(event);
          }
          break;
        }
        default:
          fail("INVALID_ACTION");
      }
      syncInputs();
      if (notices.size) x.problem = [...notices][0];
      if (moveHistory) this.history.pop();
      if (start || input.type === "jump") this.history = [];
      const gesture = typeof event.gesture === "string" ? event.gesture : "";
      if (
        (input.type === "event" || input.type === "reset") &&
        changed &&
        !moveHistory &&
        (!gesture || gesture !== this.gesture)
      ) {
        this.history.push(copy(old));
        if (this.history.length > 32) this.history.shift();
      }
      this.gesture = gesture;
      x.undoDepth = this.history.length;
      x.serial = old.explore.serial + 1;
      return { data, exit };
    } catch (e) {
      // No rule, history entry or intermediate target survives a failed batch.
      const failed = copy(old);
      failed.explore.problem = (e as Error).message;
      if (input.type === "settle") failed.status = "paused";
      return { data: failed };
    }
  }
}

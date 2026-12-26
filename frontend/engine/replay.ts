import { Deck, type Obj } from "./plan";
import { Journey, sceneDef } from "./journey";
import { atStageTime, localPlan } from "./stages";
const sources = new WeakMap<Deck, Map<string, Deck>>();
export function subdeck(root: Deck, sid: string) {
  const plan = root.plan;
  const sub = localPlan(plan, sid);
  if (sub === plan) return root;
  let cache = sources.get(root);
  if (!cache) {
    cache = new Map();
    sources.set(root, cache);
  }
  const hit = cache.get(sid);
  if (hit) return hit;
  const meta = plan.document.meta;
  const local = new Deck({
    ...sub,
    document: {
      ...sub.document,
      meta: {
        ...sub.document.meta,
        "x-assets": meta["x-assets"] ?? sub.document.meta["x-assets"],
        "x-sceneId": sid,
        "x-scenes": meta["x-scenes"],
        "x-tables": meta["x-tables"],
        "x-variables": meta["x-variables"],
        "x-links": meta["x-links"],
        "x-subplans": meta["x-subplans"],
      },
    },
  });
  cache.set(sid, local);
  return local;
}

export function cameraOverride(
  deck: Deck,
  index: number,
  options: Obj,
  sid?: string,
) {
  if (!options.named_view) return options.camera;
  const key =
    sid ??
    deck.plan.stops?.[index]?.sceneId ??
    deck.plan.document.meta["x-sceneId"];
  const views =
    sceneDef(deck.plan, key).namedViews ??
    deck.plan.document.meta["x-namedViews"] ??
    [];
  const view = views.find((v: Obj) => v.id === options.named_view);
  if (!view || view.private || options.camera)
    throw Error("UNKNOWN_CAMERA_VIEW");
  const { x, y, zoom, tiltX, tiltY, roll, perspective } = view.camera;
  return Object.fromEntries(
    Object.entries({ x, y, zoom, tiltX, tiltY, roll, perspective }).filter(
      ([, v]) => v != null,
    ),
  );
}
// Replay the same public controls for print, MCP screenshots and simulation.
// No wall clock, browser focus or interactive editor is involved.
export function replay(
  deck: Deck,
  index: number,
  ms: number,
  options: Obj = {},
) {
  const p = deck.plan;
  if (!p.document.meta["x-scenes"]) return;
  const journey = new Journey(p);
  let s = journey.run({}, { type: "start", value: index, static: true }).data;
  if (s.explore.problem) throw Error(s.explore.problem);
  if (ms < s.durationMs) {
    s.positionMs = ms;
    s.status = "paused";
  }
  const list: Obj[] = [...(options.interactions ?? [])];
  if (options.stage || options.stage_id)
    list.unshift({
      type: "setStage",
      stageId: options.stage ?? options.stage_id,
      progress: options.progress ?? 1,
    });
  if (options.mode)
    list.push({
      type: "compare",
      mode: options.mode,
      ids: options.view_ids ?? [],
    });
  for (const a of list) {
    if (a.type === "seekMs") {
      if (typeof a.value !== "number" || a.value < 0 || a.value > s.durationMs)
        throw Error("INVALID_POSITION");
      s.positionMs = a.value;
      s.status = "paused";
      continue;
    }
    const direct = ["next", "prev", "jump", "reset", "settle"].includes(a.type);
    s = journey.run(s, direct ? a : { type: "event", event: a }).data;
    if (s.explore.problem) throw Error(s.explore.problem);
  }
  const l = s.explore.local;
  if (l.followMs)
    s.explore.local = atStageTime(p, sceneDef(p, l.sceneId), l, s.positionMs);
  // A sequential Office export follows a column's own timeline. Preserve
  // its layout, zoom, layer visibility and the host's shared context.
  if (options.view_step != null) {
    const step = options.view_step;
    const column = l.columns[l.active[0]];
    if (!column || l.mode !== "single") throw Error("DANGLING_VIEW");
    const sub = localPlan(p, column.sceneId);
    if (!Number.isInteger(step) || step < 0 || step > sub.steps.length)
      throw Error("INVALID_STATES");
    delete l.followMs;
    delete l.soloClock;
    column.missing = false;
    column.step = step;
    column.ms = sub.steps[step - 1]?.durationMs ?? 0;
  }
  return s;
}

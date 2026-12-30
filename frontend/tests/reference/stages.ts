import type { Obj, Plan } from "./plan";
import { dict, fail, finite, get } from "./expressions";
export type Mode =
  "single" | "pair" | "four" | "overview" | "focus" | "summary" | "row";
export type Position = { step: number; ms: number; missing?: boolean };
export type ViewPose = {
  viewport?: import("../../engine/wheel").ZoomView;
  camera?: Obj;
  fan?: number;
  effects?: Obj[];
};
export type Column = import("./simulationInput").SimulationTrack &
  Position &
  ViewPose & { sceneId: string; vars: Obj; layers: Obj };
export type Comparison = {
  override?: boolean;
  sync?: { stage: boolean; time: boolean; highlight: boolean };
  mode: Mode;
  stageId: string;
  progress: number;
  linked: boolean;
  active: string[];
  columns: Record<string, Column>;
  followMs?: number;
  beforeSolo?: {
    override?: boolean;
    mode: Mode;
    active: string[];
    linked: boolean;
    followMs?: number;
    status?: string;
    columns: Record<string, Column>;
  };
};
export const clamp = (v: number, min: number, max: number) =>
  Math.max(min, Math.min(max, v));
export const duration = (p: Plan, n: number) => p.steps[n - 1]?.durationMs ?? 0;
export const localPlan = (p: Plan, sid: string): Plan =>
  get(p.document.meta["x-subplans"], sid) ?? p;
export const rows = (scene: Obj): Obj[] => scene.views ?? [];
export const stages = (scene: Obj): Obj[] => scene.stages ?? [];
export function modes(scene: Obj, mode: Mode, choice: string[]): string[] {
  const ids = rows(scene).map((v) => v.id);
  if (!ids.length) return [];
  if (
    mode === "overview" ||
    mode === "four" ||
    mode === "row" ||
    mode === "summary"
  )
    return ids;
  if (mode === "focus" && choice.every((id) => ids.includes(id)))
    return [...new Set([...choice, ...ids])];
  if (
    !["single", "pair"].includes(mode) ||
    choice.some((id) => !ids.includes(id))
  )
    fail("DANGLING_VIEW");
  return [...new Set([...choice, ...ids])].slice(0, mode === "single" ? 1 : 2);
}
export function comparison(scene: Obj): Comparison {
  const mode =
    scene.mode ??
    (rows(scene).length > 2
      ? "four"
      : rows(scene).length === 2
        ? "pair"
        : "single");
  return {
    mode,
    stageId: "",
    progress: 1,
    linked: !!(scene.sync?.view ?? scene.linked),
    sync: {
      stage: scene.sync?.stage !== false,
      time: scene.sync?.time !== false,
      highlight: scene.sync?.highlight !== false,
    },
    active: modes(scene, mode, scene.initialViewIds ?? []),
    columns: dict<Column>(),
  };
}
// An interval [first, last] includes the animation entering the first stop.
// A single stop is a still image. Empty/missing ranges never reuse the
// preceding image, which might suggest a correspondence that does not exist.
export function stagePosition(
  plan: Plan,
  mapping: unknown,
  progress: number,
): Position {
  if (mapping == null) return { step: 0, ms: 0, missing: true };
  const steps = (Array.isArray(mapping) ? mapping : [mapping]).map((n) =>
    typeof n === "number"
      ? n
      : n === ""
        ? 0
        : plan.document.steps.findIndex((s) => s.id === n) + 1,
  );
  const start = steps[0],
    end = steps[steps.length - 1];
  if (
    !Number.isInteger(start) ||
    !Number.isInteger(end) ||
    start < 0 ||
    end < start ||
    end > plan.steps.length ||
    !finite(progress)
  )
    fail("STAGE_CONFLICT");
  if (steps.length === 1 || progress >= 1)
    return { step: end, ms: duration(plan, end) };
  let total = 0;
  for (let i = start; i <= end; i++) total += duration(plan, i);
  let ms = total * clamp(progress, 0, 1);
  for (let i = start; i <= end; i++) {
    const len = duration(plan, i);
    if (len > 0 && ms <= len) return { step: i, ms };
    ms -= len;
  }
  return { step: end, ms: duration(plan, end) };
}
export function setStage(
  plan: Plan,
  scene: Obj,
  target: Comparison,
  key: string,
  progress: number,
) {
  if (!stages(scene).some((s) => s.id === key) || !finite(progress))
    fail("STAGE_CONFLICT");
  target.stageId = key;
  delete target.followMs;
  if (target.beforeSolo && target.override && target.mode !== "single") {
    target.beforeSolo.columns = JSON.parse(JSON.stringify(target.columns));
  } else delete target.beforeSolo;
  target.progress = clamp(progress, 0, 1);
  for (const v of rows(scene)) {
    if (target.sync?.stage === false && target.active[0] !== v.id) continue;
    const pos = stagePosition(
      localPlan(plan, v.sceneId),
      get(v.stages, key),
      target.sync?.time === false && target.active[0] !== v.id
        ? 1
        : target.progress,
    );
    const column = get(target.columns, v.id);
    if (!column) fail("DANGLING_VIEW");
    column.step = pos.step;
    column.ms = pos.ms;
    column.missing = !!pos.missing;
  }
}
// A timestamp is shared across the two windows. Derive column frames
// without advancing any document state or accumulating rounding error.
export function atStageTime<T extends Comparison>(
  plan: Plan,
  scene: Obj,
  where: T,
  ms: number,
): T {
  if (!where.followMs) return where;
  const progress = clamp(ms / where.followMs, 0, 1);
  if (progress === where.progress) return where;
  const columns = dict<Column>();
  for (const v of rows(scene)) {
    if (
      (where.sync?.time === false || where.sync?.stage === false) &&
      v.id !== where.active[0]
    ) {
      columns[v.id] = where.columns[v.id];
      continue;
    }
    const pos = stagePosition(
      localPlan(plan, v.sceneId),
      get(v.stages, where.stageId),
      progress,
    );
    columns[v.id] = { ...where.columns[v.id], ...pos, missing: !!pos.missing };
  }
  return { ...where, progress, columns };
}
export function endpoints(link: Obj): Obj[] {
  const out: Obj[] = [];
  for (const side of ["members", "from", "to"]) {
    const a = link[side];
    if (Array.isArray(a)) out.push(...a);
    else if (a) out.push(a);
  }
  return out;
}
export function related(
  links: Obj[],
  sceneId: string,
  elementId: string,
): Obj[] {
  const points = [{ sceneId, elementId }];
  for (const link of links) {
    const group = endpoints(link);
    if (group.some((p) => p.sceneId === sceneId && p.elementId === elementId))
      for (const p of group)
        if (
          !points.some(
            (q) => p.sceneId === q.sceneId && p.elementId === q.elementId,
          )
        )
          points.push({ sceneId: p.sceneId, elementId: p.elementId });
  }
  return points;
}

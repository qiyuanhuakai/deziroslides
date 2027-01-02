import type { PresenterState, Stop } from "./protocol";
import type { Plan } from "./plan";

export type Visit = {
  slideId: string;
  stepId: string;
  visits: number;
  elapsedMs: number;
  motionMs: number;
};
export const maxHold = 86_400_000;
export const timingFormat = "deziroslides.timings/1";
export const seconds = (time: number) => (time / 1000).toFixed(2);
export const proposedHold = (v: Visit) =>
  v.visits
    ? Math.min(
        maxHold,
        Math.max(100, Math.round((v.elapsedMs - v.motionMs) / v.visits)),
      )
    : 0;
export const timingKey = ({
  slideId,
  stepId,
}: Pick<Visit, "slideId" | "stepId">) => JSON.stringify([slideId, stepId]);
export const totalTime = (visits: Visit[]) =>
  visits.reduce((n, v) => n + v.elapsedMs, 0);

// A route may revisit a slide. The stored timing belongs to the actual
// slide and step, so combine repeated route positions before offering it.
export function combineVisits(visits: Visit[]) {
  const rows = new Map<string, Visit>();
  for (const v of visits) {
    const key = timingKey(v),
      r = rows.get(key);
    if (!r) rows.set(key, { ...v });
    else {
      r.visits += v.visits;
      r.elapsedMs += v.elapsedMs;
      r.motionMs += v.motionMs;
    }
  }
  return [...rows.values()];
}
export const distinctStops = (stops: Stop[]) => {
  const seen = new Set<string>();
  return stops.filter((s) => {
    const key = timingKey(s);
    if (seen.has(key)) return false;
    seen.add(key);
    return true;
  });
};

export function readTimings(raw: string, stops: Stop[]): Visit[] {
  let parsed;
  try {
    parsed = JSON.parse(raw);
  } catch {
    throw Error("INVALID_TIMINGS");
  }
  if (parsed?.format !== timingFormat || !Array.isArray(parsed?.visits))
    throw Error("INVALID_TIMINGS");
  const targets = new Set(stops.map(timingKey));
  const seen = new Set<string>();
  for (const v of parsed.visits) {
    if (
      !v ||
      typeof v.slideId !== "string" ||
      typeof v.stepId !== "string" ||
      !Number.isSafeInteger(v.visits) ||
      v.visits < 0 ||
      !Number.isFinite(v.elapsedMs) ||
      v.elapsedMs < 0 ||
      !Number.isFinite(v.motionMs) ||
      v.motionMs < 0 ||
      v.motionMs > v.elapsedMs + 1e-4 ||
      seen.has(timingKey(v))
    )
      throw Error("INVALID_TIMINGS");
    if (!targets.has(timingKey(v))) throw Error("TIMING_MISMATCH");
    seen.add(timingKey(v));
  }
  if (!seen.size) throw Error("INVALID_TIMINGS");
  return parsed.visits;
}
export function downloadTimings(visits: Visit[]) {
  const url = URL.createObjectURL(
    new Blob([JSON.stringify({ format: timingFormat, visits }, null, 2)], {
      type: "application/json",
    }),
  );
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = "DeziroSlides.timings.json";
  anchor.click();
  setTimeout(() => URL.revokeObjectURL(url), 30000);
}

export function schedule(p: Plan) {
  return [
    p.document.meta["x-advanceMs"] ?? 0,
    ...p.document.steps.map((s) => s.advanceMs ?? 0),
  ] as number[];
}
export function canAdvance(s: PresenterState) {
  return (
    !!s.automatic &&
    s.status === "idle" &&
    s.blackout === "none" &&
    !s.clipPlaying &&
    (s.tool === "pointer" || s.tool === "laser") &&
    !(s.explore?.stack as unknown[] | undefined)?.length
  );
}

// Match internal/presenter/timing.go: a single leader charges wall time,
// subtracts incoming motion, pauses countdown in subscenes and never skips
// past the final prompt. No measurement is copied into a public snapshot.
export class Pacing {
  readonly holds: number[];
  readonly enabled: boolean;
  private visits: Visit[] = [];
  private index = -1;
  private active = false;
  private carry = 0;
  takeCarry() {
    const amount = this.carry;
    this.carry = 0;
    return amount;
  }
  constructor(readonly plan: Plan) {
    this.holds = schedule(plan);
    this.enabled = this.holds.some((v) => v > 0);
  }
  start(s: PresenterState, idx: number, rehearse: boolean, now: number) {
    if (this.active || !this.plan.stops?.length) return;
    this.active = true;
    this.visits = rehearse
      ? this.plan.stops.map(({ slideId, stepId }) => ({
          slideId,
          stepId,
          visits: 0,
          elapsedMs: 0,
          motionMs: 0,
        }))
      : [];
    s.rehearsing = rehearse;
    s.automatic = this.enabled && !rehearse;
    s.sentAt = now;
    this.index = -1;
    this.sync(s, idx);
  }
  sync(s: PresenterState, idx: number) {
    if (!this.active || idx === this.index) return;
    this.index = idx;
    if (this.visits[idx]) this.visits[idx].visits++;
    s.remainingMs = this.holds[idx];
  }
  charge(s: PresenterState, dt: number) {
    if (!this.active || s.status === "ended") return;
    const v = this.visits[this.index];
    if (v) {
      v.elapsedMs += dt;
      if (
        s.status === "playing" &&
        !(s.explore?.stack as unknown[] | undefined)?.length
      ) {
        const left =
          s.direction === "reverse"
            ? s.positionMs
            : s.durationMs - s.positionMs;
        v.motionMs += Math.min(dt, Math.max(0, left));
      }
    }
    if (canAdvance(s) && s.remainingMs != null && this.holds[this.index] > 0) {
      // Transfer sub-frame overshoot to the incoming motion. Long sleeps
      // never skip a stop or replay a backlog of slide changes.
      this.carry = Math.min(100, Math.max(0, dt - s.remainingMs));
      s.remainingMs = Math.max(0, s.remainingMs - dt);
    } else this.carry = 0;
  }
  deadline(s: PresenterState) {
    if (canAdvance(s) && this.holds[this.index] > 0)
      return s.sentAt + (s.remainingMs ?? 0);
  }
  due(s: PresenterState, now: number) {
    const deadline = this.deadline(s);
    return deadline !== undefined && deadline <= Math.max(now, s.sentAt);
  }
  finish(s: PresenterState) {
    const prior = this.visits;
    this.active = false;
    this.visits = [];
    this.index = -1;
    delete s.rehearsing;
    delete s.automatic;
    delete s.remainingMs;
    return prior;
  }
}

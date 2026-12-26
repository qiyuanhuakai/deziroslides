import type { PresenterState, Input } from "../engine/protocol";
import type { Plan, Obj } from "../engine/plan";
import { Journey } from "../engine/journey";
import { Pacing, canAdvance } from "../engine/timing";
export type Action = Partial<Input> & { type: string };
export type State = PresenterState;
export type Session = {
  plan: Plan;
  prefs: Obj;
  state: State;
  recorder?: Obj;
  replay?: Obj;
  stage?: Obj;
  theme?: Obj;
};
export const uid = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(16)), (b) =>
    b.toString(16).padStart(2, "0"),
  ).join("");
export const normal = () => ({
  zoom: 1,
  center: [0.5, 0.5] as [number, number],
});
const tools = ["pointer", "laser", "pen", "highlighter", "eraser"];
const num = (v: unknown) => typeof v === "number" && Number.isFinite(v);
const point = (p: unknown) =>
  Array.isArray(p) &&
  p.length === 2 &&
  p.every((v) => num(v) && v >= 0 && v <= 1);
export function validInput(a: Obj): boolean {
  return (
    !!a &&
    typeof a.inputId === "string" &&
    a.inputId.length === 32 &&
    [
      "next",
      "prev",
      "jump",
      "black",
      "white",
      "tool",
      "erase",
      "clear",
      "reset",
      "timer",
      "auto",
      "up",
      "down",
      "restart",
      "off",
      "laser",
      "stroke",
      "point",
      "zoom",
      "exit",
      "speaker",
      "clip",
      "event",
    ].includes(a.type) &&
    (!["jump", "zoom", "down"].includes(a.type) ||
      (num(a.value) && a.value >= 0 && a.value <= 86400000)) &&
    (a.type !== "erase" ||
      (typeof a.strokeId === "string" && a.strokeId.length === 32)) &&
    (a.type !== "tool" || tools.includes(a.tool)) &&
    (a.type !== "event" ||
      (!!a.event &&
        typeof a.event.type === "string" &&
        JSON.stringify(a.event).length <= 65536)) &&
    (a.type !== "clip" ||
      (typeof a.clipId === "string" &&
        a.clipId.length > 0 &&
        (a.value === 0 || a.value === 1))) &&
    (!["laser", "point", "stroke", "zoom"].includes(a.type) || point(a.point))
  );
}
export function validState(s: Obj, p: Plan) {
  return (
    !!s &&
    Number.isSafeInteger(s.sequence) &&
    num(s.sentAt) &&
    Number.isSafeInteger(s.revision) &&
    (!s.clipId ||
      (typeof s.clipId === "string" &&
        p.document.meta["x-assets"]?.[s.clipId]?.mediaType === "video/mp4" &&
        num(s.clipMs ?? 0) &&
        (s.clipMs ?? 0) >= 0 &&
        typeof (s.clipPlaying ?? false) === "boolean")) &&
    (s.stepId === null ||
      p.document.steps.some((step) => step.id === s.stepId)) &&
    ["forward", "reverse"].includes(s.direction) &&
    ["idle", "playing", "paused", "ended"].includes(s.status) &&
    (!s.explore ||
      (Number.isSafeInteger(s.explore.serial) &&
        Array.isArray(s.explore.stack) &&
        s.explore.stack.length <= 8 &&
        typeof s.explore.local?.sceneId === "string")) &&
    num(s.positionMs) &&
    num(s.durationMs) &&
    s.positionMs >= 0 &&
    s.positionMs <= s.durationMs &&
    ["none", "black", "white"].includes(s.blackout) &&
    point([s.laser?.x, s.laser?.y]) &&
    typeof s.laser.active === "boolean" &&
    Array.isArray(s.strokes) &&
    s.strokes.every(
      (st: Obj) =>
        st &&
        typeof st.id === "string" &&
        ["pen", "highlighter"].includes(st.tool) &&
        Array.isArray(st.points) &&
        st.points.every(point),
    ) &&
    tools.includes(s.tool) &&
    num(s.view?.zoom) &&
    s.view.zoom >= 1 &&
    s.view.zoom <= 8 &&
    point(s.view.center) &&
    ["up", "down"].includes(s.timer?.mode) &&
    typeof s.timer.running === "boolean" &&
    num(s.timer.valueMs) &&
    s.timer.valueMs >= 0 &&
    (s.automatic === undefined || typeof s.automatic === "boolean") &&
    (s.rehearsing === undefined || typeof s.rehearsing === "boolean") &&
    (s.remainingMs === undefined || (num(s.remainingMs) && s.remainingMs >= 0))
  );
}
export function sampleTime(s: State, now: number) {
  const dt = Math.max(0, now - s.sentAt);
  const ms =
    s.positionMs +
    (s.status === "playing" ? (s.direction === "reverse" ? -dt : dt) : 0);
  return {
    positionMs: Math.min(s.durationMs, Math.max(0, ms)),
    valueMs: Math.max(
      0,
      s.timer.valueMs +
        (s.timer.running ? (s.timer.mode === "up" ? dt : -dt) : 0),
    ),
  };
}
export class Leader {
  readonly pacing: Pacing;
  state: State;
  index = 0;
  private seen = new Set<string>();
  private countdown = 600000;
  private journey?: Journey;
  constructor(
    readonly plan: Plan,
    readonly keep: boolean,
    sessionId = uid(),
  ) {
    this.pacing = new Pacing(plan);
    this.state = {
      sessionId,
      revision: 1,
      sequence: 0,
      sentAt: performance.now(),
      stepId: null,
      status: "idle",
      direction: "forward",
      positionMs: 0,
      durationMs: 0,
      strokes: [],
      laser: { active: false, x: 0, y: 0 },
      blackout: "none",
      view: normal(),
      timer: { mode: "up", running: false, valueMs: 0 },
      tool: "pointer",
    };
    if (plan.document.meta["x-scenes"]) {
      this.journey = new Journey(plan, keep);
      this.seek(0, true);
    }
  }
  beginTiming(rehearse = false, now = performance.now()) {
    if (
      !this.index &&
      this.plan.steps[0]?.enter &&
      this.state.status === "idle"
    )
      this.seek(0);
    this.pacing.start(this.state, this.index, rehearse, now);
  }
  private run(input: Obj) {
    const { data, exit } = this.journey!.run(this.state, input);
    Object.assign(this.state, data);
    this.index = data.explore.index;
    this.pacing.sync(this.state, this.index);
    if (["next", "prev", "jump", "reset"].includes(input.type))
      this.state.laser.active = false;
    if (exit) return "exit";
  }
  seek(n: number, still = false) {
    if (this.journey) {
      this.run({ type: "start", value: n, static: still });
      return;
    }
    this.index = Math.min(this.plan.steps.length, Math.max(0, Math.trunc(n)));
    const s = this.state;
    s.stepId = this.plan.document.steps[this.index - 1]?.id ?? null;
    s.status = "idle";
    s.durationMs = this.plan.steps[this.index - 1]?.durationMs ?? 0;
    s.positionMs = s.durationMs;
    this.pacing.sync(s, this.index);
  }
  advance(now: number) {
    const s = this.state,
      { positionMs, valueMs } = sampleTime(s, now);
    const dt = Math.max(0, now - s.sentAt);
    const left = s.durationMs - s.positionMs;
    this.pacing.charge(s, dt);
    if (s.clipPlaying) s.clipMs = (s.clipMs ?? 0) + dt;
    s.sentAt = Math.max(s.sentAt, now);
    s.positionMs = positionMs;
    s.timer.valueMs = valueMs;
    if (s.timer.mode === "down" && valueMs === 0) s.timer.running = false;
    if (s.status === "playing") {
      if (this.journey) {
        if (
          s.direction === "forward"
            ? positionMs >= s.durationMs
            : positionMs <= 0
        ) {
          const forward = s.direction === "forward";
          this.run({ type: "settle" });
          if (forward && canAdvance(this.state) && this.state.remainingMs) {
            this.pacing.charge(
              this.state,
              Math.min(100, Math.max(0, dt - left)),
            );
          }
        }
        return;
      }
      if (s.direction === "forward" && positionMs >= s.durationMs)
        this.seek(this.index);
      if (s.direction === "reverse" && positionMs <= 0)
        this.seek(this.index - 1);
    }
  }
  snapshot(now = performance.now()) {
    this.advance(now);
    if (this.pacing.due(this.state, now)) {
      const prev = this.index;
      if (this.journey) this.run({ type: "next" });
      else this.dispatch({ type: "next", inputId: uid() }, now, true);
      if (this.state.status === "playing")
        this.state.positionMs = Math.min(
          this.state.durationMs,
          this.pacing.takeCarry(),
        );
      else this.pacing.takeCarry();
      if (this.index === prev && this.state.status !== "ended")
        this.state.automatic = false;
    }
    this.state.sequence++;
    return structuredClone(this.state);
  }
  dispatch(a: Action, now = performance.now(), scheduled = false) {
    if (!a.inputId || this.seen.has(a.inputId)) return;
    this.seen.add(a.inputId);
    if (!scheduled && ["prev", "next", "jump"].includes(a.type))
      this.state.automatic = false;
    this.advance(now);
    if (
      a.type === "jump" &&
      this.index === a.value &&
      this.state.remainingMs !== undefined
    )
      this.state.remainingMs = this.pacing.holds[this.index];
    if (
      this.journey &&
      ["next", "prev", "jump", "event", "reset"].includes(a.type)
    )
      return this.run(a);
    const s = this.state;
    switch (a.type) {
      case "auto":
        if (!s.rehearsing && this.pacing.enabled) s.automatic = !s.automatic;
        break;
      case "next":
      case "prev":
      case "jump": {
        delete s.clipId;
        delete s.clipPlaying;
        delete s.clipMs;
        if (!this.keep) s.strokes = [];
        s.view = normal();
        s.laser.active = false;
        if (a.type === "jump") {
          this.seek(a.value!);
          break;
        }
        const forward = a.type === "next",
          dir = forward ? "forward" : "reverse";
        if (s.status === "playing") {
          if (s.direction !== dir) {
            s.direction = dir;
            break;
          }
          this.seek(this.index - (forward ? 0 : 1));
        }
        if (forward) {
          if (s.status === "ended") return "exit";
          if (this.index === this.plan.steps.length) {
            s.status = "ended";
            break;
          }
          this.seek(this.index + 1);
          s.positionMs = 0;
        } else if (!this.index) break;
        s.direction = dir;
        s.status = "playing";
        this.advance(now);
        break;
      }
      case "clip":
        if (
          a.clipId &&
          this.plan.document.meta["x-assets"]?.[a.clipId]?.mediaType ===
            "video/mp4"
        ) {
          if (a.clipId !== s.clipId || a.value === 1) {
            s.clipId = a.clipId;
            s.clipMs = 0;
            s.clipPlaying = true;
          } else s.clipPlaying = !s.clipPlaying;
        }
        break;
      case "exit":
        return "exit";
      case "tool":
        s.tool = a.tool!;
        s.laser.active = false;
        break;
      case "erase":
        if (s.tool === "eraser")
          s.strokes = s.strokes.filter((st) => st.id !== a.strokeId);
        break;
      case "clear":
        s.strokes = [];
        break;
      case "black":
      case "white":
        s.blackout = s.blackout === a.type ? "none" : a.type;
        break;
      case "zoom":
        s.view =
          a.value! <= 1
            ? normal()
            : { zoom: Math.min(8, a.value!), center: a.point! };
        break;
      case "reset":
        s.view = normal();
        break;
      case "laser":
        s.laser = { active: true, x: a.point![0], y: a.point![1] };
        break;
      case "off":
        s.laser.active = false;
        break;
      case "stroke":
        if (s.tool === "pen" || s.tool === "highlighter")
          s.strokes.push({ id: a.inputId, tool: s.tool, points: [a.point!] });
        break;
      case "point":
        if (s.strokes.at(-1)?.tool === s.tool)
          s.strokes.at(-1)?.points.push(a.point!);
        break;
      case "timer":
        s.timer.running = !s.timer.running;
        break;
      case "up":
      case "down":
      case "restart":
        if (a.type !== "restart") s.timer.mode = a.type;
        if (a.type === "down" && a.value) this.countdown = a.value;
        s.timer.valueMs = s.timer.mode === "down" ? this.countdown : 0;
    }
  }
}

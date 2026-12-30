import type { Obj } from "../plan";
import type { Comparison } from "../stages";
import {
  clamp,
  mix,
  ease5,
  type MotionFrame,
} from "../../../engine/motion/types";
import { curve, staggered } from "./math";

export type ViewRect = {
  x: number;
  y: number;
  w: number;
  h: number;
  opacity: number;
  summary: number;
  priority: number;
};
export type Layout = Map<string, ViewRect>;
export function places(
  def: Obj,
  width: number,
  height: number,
  layout: string,
  order?: string[],
  area?: Obj,
): Layout {
  const views = def.views as Obj[],
    cfg = def.viewLayout ?? {};
  const ids = [...new Set([...(order ?? []), ...views.map((v) => v.id)])];
  const n = ids.length;
  const s = Math.min(width / 1280, height / 720);
  const pad = s * 22;
  const {
    x = pad,
    y = pad,
    w = width - 2 * pad,
    h = height - 2 * pad,
  } = area ?? cfg.region ?? {};
  const gap = Math.min(cfg.gap ?? s * 14, w / (n + 1), h / (n + 1));
  const cells: Layout = new Map();
  for (const [i, id] of ids.entries()) {
    const show =
      layout !== "shared" &&
      !(layout === "pair" && i > 1) &&
      !(layout === "single" && i > 0);
    const summary = +(layout === "summary");
    if (!show) {
      const common = layout === "shared";
      const dw = w * (common ? 0.38 : 0.23),
        dh = h * (common ? 0.38 : 0.24);
      cells.set(id, {
        x: x + w * (common ? 0.5 : 0.27 + (i % 2) * 0.46) - dw / 2,
        y: y + h * (common ? 0.5 : 0.87) - dh / 2,
        w: dw,
        h: dh,
        opacity: 0,
        priority: 0,
        summary: 0,
      });
      continue;
    }
    if (layout === "focus" && n > 1) {
      const aside = (w - gap) * 0.247;
      const hh = (h - gap * (n - 2)) / (n - 1);
      cells.set(id, {
        x: i ? x + w - aside : x,
        y: i ? y + (hh + gap) * (i - 1) : y,
        w: i ? aside : w - gap - aside,
        h: i ? hh : h,
        opacity: 1,
        priority: i ? 1 : 3,
        summary: 0,
      });
      continue;
    }
    const cols =
      layout === "row"
        ? n
        : summary || layout === "single"
          ? 1
          : layout !== "pair" && n > 4
            ? Math.ceil(Math.sqrt(n))
            : Math.min(2, n);
    const rows =
      layout === "single" || layout === "pair" ? 1 : Math.ceil(n / cols);
    const cw = Math.max(1, (w - (cols - 1) * gap) / cols),
      ch = Math.max(1, (h - (rows - 1) * gap) / rows);
    cells.set(id, {
      x:
        x +
        ((i % cols) + (i >= n - (n % cols) ? (cols - (n % cols)) / 2 : 0)) *
          (cw + gap),
      y: y + Math.floor(i / cols) * (ch + gap),
      w: cw,
      h: ch,
      opacity: 1,
      priority: 1,
      summary,
    });
  }
  return cells;
}
// Occluding panes recede while crossing other views. Their underlying scene
// clocks stay independent. Only the rectangle and clip are interpolated.
export function interpolateLayout(
  start: Layout,
  end: Layout,
  value: number,
  m?: MotionFrame,
): Layout {
  if (value <= 0) return start;
  if (value >= 1) return end;
  const out: Layout = new Map();
  for (const [i, [id, to]] of [...end].entries()) {
    const a = start.get(id) ?? to;
    const r = m
      ? curve(
          m.a,
          staggered(value, m.duration, i, end.size, m.a.staggerMs),
          true,
        )
      : ease5(value);
    const dx = to.x + to.w * 0.5 - a.x - a.w * 0.5,
      dy = to.y + to.h * 0.5 - a.y - a.h * 0.5;
    const crossing =
      Math.hypot(dx, dy) > Math.min(a.w, to.w) * 0.65 &&
      a.opacity > 0 &&
      to.opacity > 0;
    const retreat =
      crossing && to.priority <= 1 && a.priority <= 1
        ? Math.sin(Math.PI * r)
        : 0;
    const w = mix(a.w, to.w, r),
      h = mix(a.h, to.h, r);
    const emerge = a.opacity === 0 && to.opacity > 0;
    // When leaving a shared view, panes used to cover one another until
    // their centres were far enough apart. Grow within the opened space.
    const k = emerge
      ? Math.min(1, r * Math.min(to.w / w, to.h / h))
      : 1 - 0.24 * retreat;
    const opacity =
      to.opacity === 0
        ? mix(a.opacity, 0, clamp(r * 2.5))
        : a.opacity === 0
          ? mix(0, to.opacity, ease5(clamp((r - 0.23) / 0.66)))
          : mix(a.opacity, to.opacity, r);
    out.set(id, {
      x: mix(a.x, to.x, r) + w * (1 - k) * 0.5,
      y: mix(a.y, to.y, r) + h * (1 - k) * 0.5,
      w: w * k,
      h: h * k,
      priority: Math.max(a.priority, to.priority),
      opacity: opacity * (1 - 0.8 * retreat),
      summary: mix(a.summary, to.summary, r),
    });
  }
  return out;
}
export function resolveLayout(
  def: Obj,
  loc: Comparison,
  m: MotionFrame | undefined,
  w: number,
  h: number,
) {
  const base =
    def.viewLayout?.layout ?? (def.arrangement === "row" ? "row" : "grid");
  const a = m?.a;
  if (loc.override || !a) {
    const layout = loc.override
      ? loc.mode === "four"
        ? (def.arrangement ?? "grid")
        : loc.mode
      : loc.mode === "focus" ||
          (def.initialViewIds?.length && ["single", "pair"].includes(loc.mode))
        ? loc.mode
        : base;
    return places(def, w, h, layout, loc.active);
  }
  const start = places(
    def,
    w,
    h,
    a.fromLayout ?? base,
    a.fromViewIds,
    a.fromRegion,
  );
  const end = places(def, w, h, a.layout ?? base, a.viewIds, a.region);
  return interpolateLayout(start, end, m!.raw, m);
}
export class LayoutPlayer {
  private last?: Layout;
  private previous?: string;
  private request = 0;
  private end?: Layout;
  private render?: (v: Layout) => void;
  update(
    layout: Layout,
    loc: Comparison,
    ms: number,
    apply: (v: Layout) => void,
  ) {
    const key = loc.override ? [loc.mode, ...loc.active].join("/") : "";
    const move = key !== this.previous && this.last && ms > 0;
    this.previous = key;
    this.end = layout;
    this.render = apply;
    if (move) {
      cancelAnimationFrame(this.request);
      const from = this.last!,
        start = performance.now();
      const run = (t: number) => {
        const r = clamp((t - start) / ms);
        this.render!((this.last = interpolateLayout(from, this.end!, r)));
        this.request = r < 1 ? requestAnimationFrame(run) : 0;
      };
      run(start);
    } else if (!this.request || !ms) {
      if (this.request) this.cancel();
      apply((this.last = layout));
    }
  }
  cancel() {
    cancelAnimationFrame(this.request);
    this.request = 0;
  }
}

import { Plane, surfaceSize } from "./frameBuffers";
import type { Frame, Obj } from "./plan";
import type { Scene } from "./scene";
import type { Projection } from "./paintPacket";
import type { MotionFrame, MotionPoint, TraceStroke } from "./motion/types";

type Stroke = TraceStroke & {
  path: Path2D;
  length: number;
};
type Item = {
  node: HTMLElement;
  m: number[];
  alpha: number;
  w: number;
  h: number;
  color: string;
  ellipse: boolean;
  radius: number;
  fixed: boolean;
  stroke?: Stroke;
};
type Run = { items: Item[]; z: number; cost: number };
type Layer = { plane: Plane; prior?: Item[] };

function same(a: Item, b: Item) {
  return (
    a.node === b.node &&
    a.alpha === b.alpha &&
    a.w === b.w &&
    a.h === b.h &&
    a.color === b.color &&
    a.ellipse === b.ellipse &&
    a.radius === b.radius &&
    a.stroke?.path === b.stroke?.path &&
    a.stroke?.progress === b.stroke?.progress &&
    a.stroke?.color === b.stroke?.color &&
    a.stroke?.cap === b.stroke?.cap &&
    a.stroke?.join === b.stroke?.join &&
    a.stroke?.width === b.stroke?.width &&
    a.m.every((v, i) => v === b.m[i])
  );
}

function paint(
  ctx: CanvasRenderingContext2D,
  item: Item,
  sx: number,
  sy: number,
) {
  const {
    m: [a, b, c, d, e, f, g, h],
    alpha,
    w,
    h: height,
    color,
    radius,
    ellipse,
    stroke,
  } = item;
  ctx.globalAlpha = Math.max(0, Math.min(1, alpha));
  ctx.setTransform(a * sx, b * sy, c * sx, d * sy, e * sx, f * sy);
  if (stroke) {
    if (stroke.progress <= 0 || stroke.length === 0) return;
    ctx.save();
    ctx.lineJoin = stroke.join;
    ctx.lineCap = stroke.cap;
    ctx.strokeStyle = stroke.color;
    ctx.lineWidth = stroke.width;
    if (stroke.progress < 1)
      ctx.setLineDash([stroke.progress * stroke.length, stroke.length]);
    ctx.stroke(stroke.path);
    ctx.restore();
    return;
  }
  ctx.fillStyle = color;
  ctx.beginPath();
  if (ellipse && Math.abs(g * w) + Math.abs(h * height) > 1e-7) {
    // Project the perimeter through the very same homography as the hit node.
    // Near the eye plane, the browser path is retained instead.
    ctx.setTransform(sx, 0, 0, sy, 0, 0);
    const radiusPx =
      Math.max(Math.hypot(a, b) * w, Math.hypot(c, d) * height) *
      Math.max(sx, sy);
    const n = Math.min(192, Math.max(16, Math.ceil(9 * Math.sqrt(radiusPx))));
    for (let j = 0; j < n; j++) {
      const t = (2 * Math.PI * j) / n;
      const x = ((1 + Math.cos(t)) * w) / 2,
        y = ((1 + Math.sin(t)) * height) / 2;
      const u = 1 / (1 + g * x + h * y);
      ctx.lineTo((a * x + c * y + e) * u, (b * x + d * y + f) * u);
    }
    ctx.closePath();
  } else if (ellipse)
    ctx.ellipse(w / 2, height / 2, w / 2, height / 2, 0, 0, 2 * Math.PI);
  else if (radius > 0) ctx.roundRect(0, 0, w, height, radius);
  else ctx.rect(0, 0, w, height);
  ctx.fill();
}

const geometryOnly = new Set([
  "path",
  "follow",
  "particles",
  "keyframes",
  "move",
  "scale",
  "rotate",
  "fade",
  "transform",
  "pulse",
  "camera",
]);
function solid(color: string) {
  return /^(?:#[0-9a-f]{3,8}|rgba?\([\d.,% /]+\)|transparent)$/i.test(color);
}
const clear = (c: string) => c === "transparent" || c === "rgba(0, 0, 0, 0)";

export class DenseLayers {
  private paths = new WeakMap<
    MotionPoint[],
    { path: Path2D; length: number }
  >();
  private layers: Layer[] = [];
  private owned = new Set<HTMLElement>();
  private step = -1;
  private expected = 0;
  private recent = 0;
  private reason = "";
  constructor(private scene: Scene) {}
  resetPaths() {
    this.paths = new WeakMap();
  }
  private stroke(m: MotionFrame): Stroke | undefined {
    const points: MotionPoint[] = m.a.controlPoints;
    if (!m.ink) return;
    const { color, width } = m.ink;
    if (
      !points?.length ||
      !solid(color) ||
      !CSS.supports("color", color) ||
      !(width > 0)
    )
      return;
    // Action specs in a compiled plan are immutable. A new path has a new array.
    let poly = this.paths.get(points);
    if (!poly) {
      const path = new Path2D();
      let length = 0;
      path.moveTo(points[0].x, points[0].y);
      for (let i = 1; i < points.length; i++) {
        const p = points[i],
          prev = points[i - 1];
        length += Math.hypot(p.x - prev.x, p.y - prev.y);
        path.lineTo(p.x, p.y);
      }
      poly = { path, length };
      this.paths.set(points, poly);
    }
    return { ...poly, ...m.ink };
  }
  private item(
    node: HTMLElement,
    o: Obj,
    p: Projection,
    actions: MotionFrame[] | undefined,
  ): Item | undefined {
    const { style: s = {}, w, h, shape } = o,
      m = p.transform;
    // An open guide with a transparent contour contributes only its trace.
    // Preserve ordinary SVG ordering when the guide itself has paint.
    const guide =
      shape === "polyline" &&
      p.outline?.open &&
      s.border === "transparent" &&
      (!s.bg || clear(s.bg)) &&
      !o["x-appearance"]?.gradient &&
      !o["x-appearance"]?.glow &&
      actions?.some((q) => q.a.kind === "trace");
    if (
      o.type !== "shape" ||
      !m ||
      (!guide && p.outline) ||
      !(w > 0 && h > 0) ||
      o.content ||
      o.text ||
      o.backContent ||
      o["x-kind"] ||
      o["x-assetId"] ||
      o["x-semanticZoom"] ||
      o["x-slice"] ||
      (!guide && (o["x-appearance"] || s.border)) ||
      s.shadow ||
      s.clip ||
      node.parentElement?.classList.contains("dz-layer") ||
      node.style.filter ||
      (!guide && shape !== "ellipse" && shape !== "pill" && shape !== "rect") ||
      !m.every(Number.isFinite)
    )
      return;
    const color = node.style.backgroundColor;
    if (!solid(color)) return;
    let stroke: Stroke | undefined;
    if (actions)
      for (const motion of actions) {
        const { a } = motion;
        if (a.destination) return;
        if (a.kind === "trace") {
          if (stroke || !clear(color)) return;
          stroke = this.stroke(motion);
          if (!stroke) return;
        } else if (!geometryOnly.has(a.kind) || a.controlPoints?.length) return;
      }
    const ellipse = shape === "ellipse",
      perspective = Math.abs(m[6] * w) + Math.abs(m[7] * h);
    if (perspective > 1e-7 && (!ellipse || stroke || perspective > 0.45))
      return;
    return {
      node,
      m,
      alpha: p.alpha,
      w,
      h,
      color,
      ellipse,
      radius: shape === "pill" ? 999 : (s.radius ?? 14),
      fixed: !!o["x-screenFixed"],
      stroke,
    };
  }
  private anticipate(step: number, frame: Frame) {
    if (this.step === step) return this.expected;
    this.step = step;
    const state = frame.state;
    let score = state.order.filter(
      (id) =>
        state.elements[id].type === "shape" && !state.elements[id].content,
    ).length;
    for (const cue of this.scene.deck.plan.steps[step - 1]?.motion ?? [])
      score += cue.spec.kind === "trace" ? 5 : 1;
    this.expected = score;
    return score;
  }
  private runs(frame: Frame, step: number) {
    const { nodes, geo, deck } = this.scene;
    if (nodes.size < 2 && !frame.motion?.size) return [];
    const ahead = this.anticipate(step, frame);
    // Map order equals insertion order of .atom children; stable sort therefore
    // preserves CSS paint order even at z-index ties or the signed-32-bit cap.
    const entries: {
      z: number;
      item?: Item;
      cost: number;
    }[] = [];
    let score = 0;
    for (const [id, node] of nodes) {
      if (node.style.display === "none") continue;
      const o = frame.state.elements[id],
        p = geo.get(id)!;
      const actions = frame.motion?.get(id);
      const item = this.item(node, o, p, actions);
      const coverage = Math.min(
        1,
        (p.box[2] * p.box[3]) / (deck.width * deck.height),
      );
      const cost = item
        ? 1 +
          Math.sqrt(coverage) * 2 +
          (item.stroke ? 5 : 0) +
          (actions?.length ?? 0)
        : 0;
      score += cost + (node.style.filter ? 3 : 0);
      entries.push({
        z: Math.min(2147483647, Number(node.style.zIndex)),
        item,
        cost,
      });
    }
    const target = Math.max(
      24,
      80 -
        Math.min(28, this.recent) -
        Math.min(24, ahead / 4) -
        (this.layers.length ? 12 : 0),
    );
    if (score < target) return [];
    // A visible connector separates runs just like a non-batched text box.
    // Otherwise foreground shapes can be flattened into a canvas below it.
    for (const line of this.scene.lines.values()) {
      if (line.style.display === "none") continue;
      entries.push({ z: Number(line.ownerSVGElement!.style.zIndex), cost: 0 });
    }
    entries.sort((a, b) => a.z - b.z);
    const runs: Run[] = [];
    let run: Run | undefined;
    for (let i = 0; i < entries.length;) {
      let end = i + 1;
      const { z, item } = entries[i];
      let valid = !!item;
      while (end < entries.length && entries[end].z === z) {
        if (!entries[end].item || entries[end].item?.fixed !== item?.fixed)
          valid = false;
        end++;
      }
      if (!valid) run = undefined;
      else {
        if (!run || run.items[0].fixed !== item!.fixed) {
          run = { z, items: [], cost: 0 };
          runs.push(run);
        }
        for (let j = i; j < end; j++) {
          run.items.push(entries[j].item!);
          run.cost += entries[j].cost;
        }
      }
      i = end;
    }
    // Prefer the most expensive uninterrupted planes. Skipped groups stay in
    // the DOM at their exact depth, including all text and interactive overlays.
    return runs.filter((r) => r.cost >= 12).sort((a, b) => b.cost - a.cost);
  }
  draw(frame: Frame, step: number, scale: number, pixels: number) {
    const {
      stage,
      deck: { width, height },
    } = this.scene;
    const start = performance.now();
    let runs: Run[] = [];
    let reason = "light";
    const pending: { layer: Layer; run: Run; ready: boolean }[] = [];
    const available = new Set(this.layers);
    const owned = new Set<HTMLElement>();
    if (pixels > 0) {
      try {
        runs = this.runs(frame, step);
      } catch {
        reason = "geometry-fallback";
      }
    }
    // Reserve space for a populated replacement when switching DPI or layout.
    const limit = Math.max(
      1,
      Math.floor(pixels / (width * height * Math.min(1, scale) ** 2 * 3)),
    );
    const chosen = runs.slice(0, Math.min(limit, 8));
    if (chosen.length)
      reason = chosen.length < runs.length ? "mixed-budget" : "dense";
    const [w, h] = surfaceSize(
      width,
      height,
      scale,
      pixels / (3 * Math.max(1, chosen.length)),
    );
    for (const run of chosen) {
      const layer = this.layers.find(
        (l) => available.has(l) && l.prior?.[0].node === run.items[0].node,
      ) ??
        available.values().next().value ?? {
          plane: new Plane(stage, "motion-points"),
        };
      available.delete(layer);
      const { plane, prior } = layer;
      const current = plane.front?.getContext("2d");
      const ready = !!(
        plane.front &&
        plane.front.width === w &&
        plane.front.height === h &&
        current &&
        !current.isContextLost?.() &&
        prior?.length === run.items.length &&
        prior.every((v, i) => same(v, run.items[i]))
      );
      try {
        if (!ready) {
          const ctx = plane.prepare(w, h);
          for (const item of run.items) paint(ctx, item, w / width, h / height);
          if (ctx.isContextLost?.()) throw Error("CANVAS_LOST");
        }
        pending.push({ layer, run, ready });
      } catch {
        available.add(layer);
        reason = "canvas-fallback";
      }
    }
    const prepared = performance.now();
    this.layers = [];
    let reused = 0;
    for (const { layer, run, ready } of pending) {
      try {
        if (ready) {
          layer.plane.front!.style.zIndex = String(run.z);
          reused++;
        } else layer.plane.commit(run.z);
      } catch {
        available.add(layer);
        reason = "canvas-fallback";
        continue;
      }
      layer.prior = run.items;
      this.layers.push(layer);
      for (const { node } of run.items) {
        owned.add(node);
        if (!this.owned.has(node)) node.dataset.batched = "";
      }
    }
    for (const node of this.owned)
      if (!owned.has(node)) delete node.dataset.batched;
    this.owned = owned;
    for (const l of available) l.plane.destroy();
    const end = performance.now();
    this.recent = 0.85 * this.recent + 0.15 * (end - start);
    if (this.reason !== reason) {
      stage.dataset.layerReason = reason;
      this.reason = reason;
    }
    stage.dataset.batchedCount = String(owned.size);
    if (owned.size) stage.dataset.denseBackend = "Canvas 2D";
    else delete stage.dataset.denseBackend;
    stage.dataset.reusedLayers = String(reused);
    stage.dataset.layerPixels = String(
      this.layers.reduce((s, l) => s + l.plane.pixels, 0),
    );
    return end - prepared;
  }
  destroy() {
    for (const l of this.layers) l.plane.destroy();
    this.layers = [];
    for (const node of this.owned) delete node.dataset.batched;
    this.owned.clear();
    this.resetPaths();
    this.step = -1;
    this.reason = "";
  }
}

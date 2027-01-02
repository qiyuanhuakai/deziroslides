import { graphicsPreference } from "./motion/effects";
import { PathSurface } from "./pathSurface";
import type { TraceStroke } from "./motion/types";
import { layer, pixelBudget, surfaceSize } from "./frameBuffers";
import type { Scene } from "./scene";

export type Face = {
  shape: string;
  fill?: string;
  stroke?: string;
  radius?: number;
  width?: number;
  open?: boolean;
  ink?: TraceStroke;
  points?: [number, number][];
  brush?: Path2D;
  length?: number;
};
export type Sheet = {
  id: number;
  faces?: Face[];
  colors?: string[];
  rgbaCount?: number;
  pathStep?: number;
  count: number;
  runs: number;
  data?: Float32Array;
};
const transparent = (c: string | undefined) => !c || c === "transparent";
type Context = CanvasRenderingContext2D;

function checkPaint(c?: string) {
  // Canvas silently keeps the previous brush on invalid or contextual CSS.
  if (
    c &&
    !/^#(?:[0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/.test(c) &&
    (!CSS.supports("color", c) ||
      /(?:var\(|currentcolor|inherit|unset|revert|initial)/i.test(c))
  )
    throw Error("CONTEXTUAL_PAINT");
}
function prepare(f: Face) {
  checkPaint(f.fill);
  checkPaint(f.stroke);
  checkPaint(f.ink?.color);
  if (!f.points?.length) return;
  const path = new Path2D();
  let prev = f.points[0],
    len = 0;
  path.moveTo(prev[0], prev[1]);
  for (let i = 1; i < f.points.length; i++) {
    const point = f.points[i];
    path.lineTo(point[0], point[1]);
    len += Math.hypot(point[0] - prev[0], point[1] - prev[1]);
    prev = point;
  }
  f.brush = path;
  f.length = len;
  f.points = undefined;
}

// The core supplies local path operations, alpha, the brush, and the complete
// sampled transform. The browser only maps these to 2D drawing commands.
function vector(
  ctx: Context,
  d: Float32Array,
  at: number,
  f: Face,
  colors: string[],
  sx: number,
  sy: number,
) {
  const w = d[at + 9],
    h = d[at + 10],
    progress = d[at + 13],
    ops = d[at + 14];
  let j = at + 15;
  ctx.globalAlpha = Math.min(1, Math.max(0, d[at + 2]));
  ctx.setTransform(
    d[at + 3] * sx,
    d[at + 4] * sy,
    d[at + 5] * sx,
    d[at + 6] * sy,
    d[at + 7] * sx,
    d[at + 8] * sy,
  );
  if (f.ink) {
    if (progress <= 0 || !f.length || !f.brush) return j;
    ctx.strokeStyle = f.ink.color;
    ctx.lineWidth = f.ink.width;
    ctx.lineJoin = f.ink.join;
    ctx.lineCap = f.ink.cap;
    if (progress < 1) ctx.setLineDash([progress * f.length, f.length]);
    ctx.stroke(f.brush);
    if (progress < 1) ctx.setLineDash([]);
    ctx.lineCap = "butt";
    ctx.lineJoin = "round";
    return j;
  }
  const fc = d[at + 11],
    sc = d[at + 12];
  const fill = fc ? colors[fc - 1] : f.fill,
    stroke = sc ? colors[sc - 1] : f.stroke;
  const pen = transparent(stroke) ? 0 : (f.width ?? 0);
  ctx.beginPath();
  if (ops) {
    for (let k = 0; k < ops; k++) {
      switch (d[j++]) {
        case 0:
          ctx.moveTo(d[j++], d[j++]);
          break;
        case 1:
          ctx.lineTo(d[j++], d[j++]);
          break;
        case 2:
          ctx.quadraticCurveTo(d[j++], d[j++], d[j++], d[j++]);
          break;
        case 3:
          ctx.bezierCurveTo(d[j++], d[j++], d[j++], d[j++], d[j++], d[j++]);
          break;
        case 4:
          ctx.closePath();
          break;
        default:
          throw Error("INVALID_VECTOR_OP");
      }
    }
  } else {
    // CSS border-box strokes point inward, SVG path strokes are centered.
    const inset = Math.max(0, Math.min(w, h, pen) / 2);
    if (f.shape === "ellipse")
      ctx.ellipse(
        w / 2,
        h / 2,
        w / 2 - inset,
        h / 2 - inset,
        0,
        0,
        2 * Math.PI,
      );
    else {
      const radius = f.shape === "pill" ? Math.min(w, h) / 2 : (f.radius ?? 0);
      if (radius > inset)
        ctx.roundRect(
          inset,
          inset,
          w - 2 * inset,
          h - 2 * inset,
          radius - inset,
        );
      else ctx.rect(inset, inset, w - 2 * inset, h - 2 * inset);
    }
  }
  if (fill && !transparent(fill)) {
    ctx.fillStyle = fill;
    ctx.fill();
  }
  if (stroke && pen > 0) {
    ctx.strokeStyle = stroke;
    ctx.lineWidth = pen;
    ctx.stroke();
  }
  return j;
}

// Some canvas backends rasterize long, changing strokes synchronously.
// In that case let the compositor paint the very same sampled vertices.
// Use one SVG only for a contiguous plane of sampled paths. No
// simplification, quantization, per-frame sampling or UA detection.
const svg = <T extends keyof SVGElementTagNameMap>(name: T) =>
  document.createElementNS("http://www.w3.org/2000/svg", name);
class PathPlane {
  private root = svg("svg");
  private paths: SVGPathElement[] = [];
  constructor(w: number, h: number) {
    const el = this.root;
    el.classList.add("sheet-layer");
    el.setAttribute("aria-hidden", "true");
    el.setAttribute("viewBox", "0 0 " + w + " " + h);
    el.setAttribute("fill", "none");
    el.setAttribute("stroke-linejoin", "round");
    el.setAttribute("stroke-linecap", "butt");
    Object.assign(el.style, {
      position: "absolute",
      inset: "0",
      width: "100%",
      height: "100%",
      pointerEvents: "none",
      overflow: "hidden",
    });
  }
  remove() {
    this.root.remove();
  }
  draw(stage: HTMLElement, d: Float32Array, faces: Face[], colors: string[]) {
    let n = 0;
    for (let j = 0; j < d.length;) {
      const f = faces[d[j]],
        ops = d[j + 14];
      if (f.ink || ops < 2 || d[j + 1] !== d[1] + n) return false;
      const fill = d[j + 11] ? colors[d[j + 11] - 1] : f.fill;
      const stroke = d[j + 12] ? colors[d[j + 12] - 1] : f.stroke;
      if (
        (!transparent(fill) && !fill?.startsWith("#")) ||
        (!transparent(stroke) && !stroke?.startsWith("#"))
      )
        return false;
      let path = this.paths[n];
      if (!path) {
        path = svg("path");
        this.paths.push(path);
        this.root.append(path);
      }
      n++;
      const alpha = String(Math.min(1, Math.max(0, d[j + 2])));
      path.setAttribute(
        "transform",
        "matrix(" + d.subarray(j + 3, j + 9).join(" ") + ")",
      );
      path.setAttribute("fill", !fill || transparent(fill) ? "none" : fill);
      path.setAttribute("fill-opacity", alpha);
      path.setAttribute(
        "stroke",
        !stroke || transparent(stroke) || !f.width || f.width <= 0
          ? "none"
          : stroke,
      );
      path.setAttribute("stroke-width", String(f.width ?? 0));
      path.setAttribute("stroke-opacity", alpha);
      j += 15;
      let points = "";
      for (let i = 0; i < ops; i++) {
        const op = d[j++];
        if (op === 4) {
          points += "Z";
          continue;
        }
        if (op !== 0 && op !== 1) return false;
        points += (op ? "L" : "M") + d[j++] + " " + d[j++];
      }
      path.setAttribute("d", points);
    }
    while (this.paths.length > n) this.paths.pop()!.remove();
    this.root.style.zIndex = String(d[1]);
    if (this.root.parentNode !== stage) stage.append(this.root);
    return true;
  }
}

export class SheetLayers {
  private preference = graphicsPreference();
  private gpu?: PathSurface | null;
  private lostSurface = () => {
    const active = this.gpu?.visible;
    this.gpu?.dispose();
    this.gpu = null;
    this.scene.stage.dataset.layerPixels = "0";
    if (active)
      this.scene.stage.dispatchEvent(
        new Event("repaintframe", { bubbles: true }),
      );
  };
  // A busy compositor can starve idle work for the entire cue. The
  // reservation belongs to this sheet, not to a particular animation
  // frame. Starting playback must not cancel it. Never sample another
  // sheet or retain the frame packet in the callback.
  private pathStep = 0;
  private cancelWarm?: () => void;
  private warm(scale: number) {
    if (!this.pathStep || this.cancelWarm || !this.large(scale)) return;
    if (!this.faces.some((f) => f.open && !f.ink)) {
      this.pathStep = 0;
      return;
    }
    const id = this.active;
    const run = () => {
      this.cancelWarm = undefined;
      if (id !== this.id || !this.scene.stage.isConnected || document.hidden)
        return;
      const step = this.pathStep;
      this.pathStep = 0;
      this.prepare(step - 1, scale);
    };
    if (typeof requestIdleCallback === "function") {
      const task = requestIdleCallback(run, { timeout: 64 });
      this.cancelWarm = () => cancelIdleCallback(task);
    } else {
      const task = setTimeout(run, 32);
      this.cancelWarm = () => clearTimeout(task);
    }
  }
  private prepare(index: number, scale: number) {
    if (
      this.gpu === null ||
      graphicsPreference() === "compatGPU" ||
      !this.active
    )
      return;
    if (this.planes.length || this.gpu?.visible) return;
    const { deck } = this.scene;
    const size = deck.pathExtent(index, this.active);
    if (!size || !(size[0] > 0 && size[1] > 0)) return;
    const pixels = pixelBudget(scale, deck.width, deck.height);
    const [w, h] = surfaceSize(deck.width, deck.height, scale, pixels);
    const fills = this.faces.some((f) => f.shape === "freeform" && !f.open);
    if (!this.gpu || this.gpu.fills !== fills) {
      this.gpu?.dispose();
      this.gpu = PathSurface.create(
        this.lostSurface,
        fills,
        this.preference === "forceGPU",
      );
    }
    try {
      this.gpu?.reserve(
        w,
        h,
        (size[0] * w) / deck.width,
        (size[1] * h) / deck.height,
        pixels,
      );
      if (this.gpu)
        this.scene.stage.dataset.layerPixels = String(this.gpu.pixels);
    } catch {
      this.gpu?.dispose();
      this.gpu = null;
    }
  }
  private large(scale: number) {
    const { width, height } = this.scene.deck;
    return (
      width * height * scale * scale >= 1440000 ||
      graphicsPreference() === "forceGPU"
    );
  }
  dispose() {
    this.reset();
    this.gpu?.dispose();
    this.gpu = undefined;
  }

  private paths?: PathPlane;
  private slow = 0;
  private faces: Face[] = [];
  private planes: HTMLCanvasElement[] = [];
  private blocked = false;
  private active = 0;
  get id() {
    return this.blocked ? undefined : this.active;
  }
  constructor(private scene: Scene) {}
  private lost = () => {
    this.blocked = true;
    this.scene.stage.dispatchEvent(
      new Event("repaintframe", { bubbles: true }),
    );
  };
  private trim(n: number) {
    while (this.planes.length > n) {
      const el = this.planes.pop()!;
      el.removeEventListener("contextlost", this.lost);
      el.remove();
      el.width = 0;
    }
  }
  private report(t: Sheet, backend: string, pixels: number) {
    const { dataset } = this.scene.stage;
    dataset.sheet = String(t.id);
    dataset.layerPixels = String(pixels);
    dataset.batchedCount = String(t.count);
    dataset.denseBackend = backend;
    dataset.layerReason = "retained";
  }
  private dropPaths() {
    this.cancelWarm?.();
    this.cancelWarm = undefined;
    this.pathStep = 0;
    this.gpu?.release();
    this.paths?.remove();
    this.paths = undefined;
    this.slow = 0;
  }
  reset() {
    if (!this.active && !this.planes.length && !this.paths) return;
    this.trim(0);
    this.dropPaths();
    this.faces = [];
    this.active = 0;
    delete this.scene.stage.dataset.sheet;
  }
  draw(t: Sheet, scale: number, pixels: number) {
    try {
      const {
        stage,
        deck: { width, height },
      } = this.scene;
      if (t.faces) {
        this.dropPaths();
        this.faces = t.faces;
        for (const f of this.faces) prepare(f);
        this.active = t.id;
        this.pathStep = t.pathStep ?? 0;
      }
      if (this.active !== t.id) throw Error("STALE_VECTOR_BASE");
      this.warm(scale);
      const d = t.data ?? new Float32Array(),
        colors = t.colors ?? [];
      for (const c of colors) checkPaint(c);
      // On a large surface the costly part of a stroke may happen in
      // the compositor *after* the 2D call returns. Keep even a small
      // opening group on SVG while its full plane is prepared at idle.
      const large = this.large(scale);
      const dense = d.length >= 3000;
      const candidate =
        t.runs === 1 &&
        t.count <= 128 &&
        d.length <= 24576 &&
        (dense || (large && this.faces[d[0]]?.open && !this.faces[d[0]].ink));
      const [w, h] = surfaceSize(
        width,
        height,
        scale,
        pixels / Math.max(1, t.runs),
      );
      const sx = w / width,
        sy = h / height;
      if (this.preference !== graphicsPreference()) {
        this.preference = graphicsPreference();
        this.gpu?.dispose();
        this.gpu = undefined;
      }
      if (candidate && this.slow >= 0 && (this.slow >= 3 || large)) {
        if (this.gpu?.pixels) {
          try {
            const used = this.gpu.draw(
              stage,
              d,
              this.faces,
              colors,
              w,
              h,
              sx,
              sy,
              pixels,
            );
            if (used) {
              this.trim(0);
              this.paths?.remove();
              this.paths = undefined;
              this.report(t, "WebGL2", used);
              return true;
            }
            this.gpu.hide();
          } catch {
            this.gpu.dispose();
            this.gpu = null;
          }
        }
        this.paths ??= new PathPlane(width, height);
        if (this.paths.draw(stage, d, this.faces, colors)) {
          this.trim(0);
          this.report(t, "SVG", this.gpu?.pixels ?? 0);
          return true;
        }
        this.dropPaths();
        if (dense) this.slow = -1;
      } else {
        this.gpu?.hide();
        this.paths?.remove();
        this.paths = undefined;
      }
      if (d.length) this.gpu?.release();
      const start = candidate && this.slow >= 0 ? performance.now() : undefined;
      let n = 0,
        prior = -2,
        ctx: Context | undefined;
      for (let j = 0; j < d.length;) {
        const z = d[j + 1];
        if (!ctx || z !== prior + 1) {
          let el = this.planes[n];
          if (!el) {
            el = layer("sheet-layer");
            el.addEventListener("contextlost", this.lost);
            stage.append(el);
            this.planes.push(el);
          }
          n++;
          if (el.width !== w) el.width = w;
          if (el.height !== h) el.height = h;
          el.style.zIndex = String(z);
          const context = el.getContext("2d");
          if (!context || context.isContextLost?.())
            throw Error("CANVAS_UNAVAILABLE");
          ctx = context;
          ctx.resetTransform();
          ctx.clearRect(0, 0, w, h);
          ctx.lineJoin = "round";
        }
        prior = z;
        j = vector(ctx, d, j, this.faces[d[j]], colors, sx, sy);
      }
      this.trim(n);
      if (start !== undefined)
        this.slow =
          performance.now() - start >= 4
            ? this.slow + 1
            : Math.max(0, this.slow - 1);
      this.report(t, "Canvas 2D", n * w * h + (this.gpu?.pixels ?? 0));
      return true;
    } catch {
      // A context can be unavailable or lost. Retry this same timestamp via
      // the ordinary frame protocol and let the DOM own all objects again.
      this.blocked = true;
      this.reset();
      return false;
    }
  }
}

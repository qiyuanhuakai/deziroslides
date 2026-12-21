import { AcceleratedEffects } from "./gl";
import { pathAt, seedAt, distances, sampleLine } from "./math";
import { clamp, mix, type MotionPoint, type MotionFrame } from "./types";
import type { Frame } from "../plan";
import type { Scene } from "../scene";

export const modes = ["autoGPU", "compatGPU", "forceGPU"] as const;
export type Backend = (typeof modes)[number];
let preference: Backend = "autoGPU";
export function preferBackend(value?: string) {
  preference = modes.find((v) => v === value) ?? "autoGPU";
}
const maxInstances = 80000;
function rgb(text: string) {
  let s = text.slice(1);
  if (s.length === 3)
    s = s
      .split("")
      .map((c) => c + c)
      .join("");
  if (s.length === 6) s += "ff";
  return [0, 2, 4, 6].map((i) => parseInt(s.slice(i, i + 2), 16) / 255);
}

// Build the very same quantized list for software and WebGL. No random state
// survives a frame. Trails sample earlier points of the curve, never a bitmap.
export class ParticleBatch {
  data = new Float32Array(9 * 256);
  count = 0;
  blur = 0;
  clear() {
    this.count = 0;
    this.blur = 0;
  }
  private add(
    x: number,
    y: number,
    u: number,
    v: number,
    d: number,
    r: number,
    g: number,
    b: number,
    a: number,
  ) {
    if (this.count >= maxInstances || a <= 0) return;
    const i = 9 * this.count++;
    if (i === this.data.length) {
      const data = new Float32Array(Math.min(i * 2, 9 * maxInstances));
      data.set(this.data);
      this.data = data;
    }
    const out = this.data;
    out[i] = x;
    out[i + 1] = y;
    out[i + 2] = u;
    out[i + 3] = v;
    out[i + 4] = d;
    out[i + 5] = r;
    out[i + 6] = g;
    out[i + 7] = b;
    out[i + 8] = clamp(a);
  }
  emit(m: MotionFrame, point: (u: number) => MotionPoint, quality = 0) {
    const { a, raw } = m;
    const first = rgb(a.color ?? "#5acbef"),
      last = a.endColor ? rgb(a.endColor) : first;
    const seed = a.seed ?? 1;
    const count = Math.min(
      maxInstances,
      Math.ceil((a.count ?? 42) / 2 ** quality),
    );
    const rate = (a.rate ?? 1) * (a.reverse ? -1 : 1);
    const trail = a.trail ?? 0.038,
      n =
        trail > 0
          ? Math.max(1, Math.ceil(Math.min(10, trail * 60) / (quality + 1)))
          : 0;
    const gain = clamp(
      (a.intensity ?? 1) * Math.min(1, raw * 18, (1 - raw) * 18),
    );
    if (!quality && a.effect !== "trail")
      this.blur = Math.max(this.blur, clamp(a.feather ?? 3, 0, 16));
    for (let i = 0; i < count && this.count < maxInstances; i++) {
      const p = seedAt(seed, 2 * i),
        q = seedAt(seed, 2 * i + 1);
      const t = p + raw * rate;
      const f = t - Math.floor(t);
      const r = mix(first[0], last[0], f),
        g = mix(first[1], last[1], f),
        b = mix(first[2], last[2], f);
      const alpha = mix(first[3], last[3], f) * gain * (0.5 + q * 0.5);
      const size = clamp((a.amount ?? 5) * (0.5 + q * 0.7), 0.5, 80);
      let u = point(f);
      this.add(u.x, u.y, u.x, u.y, size, r, g, b, alpha);
      for (let j = 1; j <= n; j++) {
        const tail = f - trail * (j / n) * Math.sign(rate);
        const v = point(clamp(tail));
        this.add(
          u.x,
          u.y,
          v.x,
          v.y,
          size * 0.6,
          r,
          g,
          b,
          alpha * (1 - (j - 0.5) / n),
        );
        if (tail <= 0 || tail >= 1) break;
        u = v;
      }
    }
  }
}
function software(
  ctx: CanvasRenderingContext2D,
  w: number,
  h: number,
  batch: ParticleBatch,
) {
  const canvas = ctx.canvas,
    a = batch.data;
  ctx.setTransform(canvas.width / w, 0, 0, canvas.height / h, 0, 0);
  ctx.clearRect(0, 0, w, h);
  ctx.lineCap = "round";
  for (let i = 0; i < batch.count * 9; i += 9) {
    const text =
      "rgb(" +
      Math.round(a[i + 5] * 255) +
      "," +
      Math.round(a[i + 6] * 255) +
      "," +
      Math.round(a[i + 7] * 255) +
      ")";
    ctx.globalAlpha = a[i + 8];
    ctx.beginPath();
    if (a[i] === a[i + 2] && a[i + 1] === a[i + 3]) {
      ctx.fillStyle = text;
      ctx.arc(a[i], a[i + 1], a[i + 4] * 0.5, 0, 2 * Math.PI);
      ctx.fill();
    } else {
      ctx.strokeStyle = text;
      ctx.lineWidth = a[i + 4];
      ctx.moveTo(a[i], a[i + 1]);
      ctx.lineTo(a[i + 2], a[i + 3]);
      ctx.stroke();
    }
  }
  ctx.globalAlpha = 1;
  // Blur once after compositing; a shadow on every draw is costly in software.
  canvas.style.filter = batch.blur
    ? "drop-shadow(0 0 " + batch.blur + "px currentColor)"
    : "none";
  if (batch.count)
    canvas.style.color =
      "rgb(" + a[5] * 255 + "," + a[6] * 255 + "," + a[7] * 255 + ")";
}
export class Effects {
  private gl?: WebGL2RenderingContext;
  private gpu?: AcceleratedEffects;
  private cpu?: CanvasRenderingContext2D;
  private unavailable = false;
  private batch?: ParticleBatch;
  private quality = 0;
  private current?: Backend;
  private lost = (event: Event) => {
    event.preventDefault();
    this.gpu = undefined;
    this.unavailable = true;
    this.scene.stage.dataset.fallback = "GL_LOST";
    this.render();
  };
  private restored = () => {
    this.unavailable = false;
    this.render();
  };
  constructor(private scene: Scene) {}
  private create() {
    const canvas = document.createElement("canvas");
    canvas.className = "motion-effects";
    canvas.setAttribute("aria-hidden", "true");
    Object.assign(canvas.style, {
      position: "absolute",
      inset: "0",
      width: "100%",
      height: "100%",
      pointerEvents: "none",
      zIndex: "2147483070",
    });
    this.scene.stage.append(canvas);
    return canvas;
  }
  private start() {
    if (!this.gl) {
      const canvas = this.create();
      const gl = canvas.getContext("webgl2", {
        antialias: false,
        depth: false,
        stencil: false,
        premultipliedAlpha: true,
        preserveDrawingBuffer: true,
      });
      if (!gl) {
        canvas.remove();
        throw Error("GL_UNAVAILABLE");
      }
      this.gl = gl;
      canvas.addEventListener("webglcontextlost", this.lost);
      canvas.addEventListener("webglcontextrestored", this.restored);
    }
    this.gpu ??= new AcceleratedEffects(this.gl);
    return this.gpu;
  }
  private render() {
    const {
      stage,
      deck: { width: w, height: h },
    } = this.scene;
    const batch = this.batch;
    if (!batch?.count) {
      if (this.gl) (this.gl.canvas as HTMLCanvasElement).hidden = true;
      if (this.cpu) this.cpu.canvas.hidden = true;
      if (stage.dataset.backend !== "SVG") stage.dataset.backend = "SVG";
      return;
    }
    const scale =
      Math.min(1, 2048 / Math.max(w, h)) / (this.quality > 0 ? 1.5 : 1);
    const size = (canvas: HTMLCanvasElement) => {
      const x = Math.max(1, Math.round(w * scale)),
        y = Math.max(1, Math.round(h * scale));
      if (canvas.width !== x) canvas.width = x;
      if (canvas.height !== y) canvas.height = y;
      canvas.hidden = false;
    };
    if (this.current !== preference) {
      this.current = preference;
      if (!this.gl?.isContextLost()) this.unavailable = false;
    }
    if (preference !== "compatGPU" && !this.unavailable) {
      try {
        const renderer = this.start();
        size(this.gl!.canvas as HTMLCanvasElement);
        renderer.paint(batch.data, batch.count, w, h, batch.blur);
        if (this.cpu) this.cpu.canvas.hidden = true;
        stage.dataset.backend = "WebGL2";
        return;
      } catch (e) {
        this.unavailable = true;
        stage.dataset.fallback =
          e instanceof Error && e.message.startsWith("GL_")
            ? e.message
            : "GL_UNAVAILABLE";
      }
    }
    if (this.gl) (this.gl.canvas as HTMLCanvasElement).hidden = true;
    this.cpu ??= this.create().getContext("2d") ?? undefined;
    if (!this.cpu) {
      stage.dataset.fallback = "CANVAS_UNAVAILABLE";
      stage.dataset.backend = "SVG";
      return;
    }
    size(this.cpu.canvas);
    software(this.cpu, w, h, batch);
    stage.dataset.backend = "Canvas";
  }
  draw(frame: Frame) {
    this.batch?.clear();
    this.quality = frame.quality ?? 0;
    const scene = this.scene;
    if (frame.motion)
      for (const [id, items] of frame.motion) {
        for (const m of items) {
          if (m.a.kind !== "particles" || !m.active) continue;
          const box = scene.geo.get(id);
          const edge = scene.lines.get(id);
          if (!box?.alpha && (!edge || edge.style.display === "none")) continue;
          if (this.batch?.count === maxInstances) break;
          const batch = (this.batch ??= new ParticleBatch());
          if (m.a.path?.length)
            batch.emit(m, (t) => pathAt(m.a.path!, t, m.a.curve), this.quality);
          else if (edge) {
            const path = edge.firstElementChild as SVGPathElement;
            // Sample the projected edge once per batch, even for 20,000 sparks.
            const length = path.getTotalLength();
            const n = this.quality ? 24 : 56;
            const samples = Array.from({ length: n + 1 }, (_, i) =>
              path.getPointAtLength((length * i) / n),
            );
            const dist = distances(samples);
            batch.emit(m, (t) => sampleLine(samples, dist, t), this.quality);
          } else if (box) {
            const [x, y, w, h] = box.box;
            batch.emit(
              m,
              (t) => ({
                x: x + w * (0.5 + 0.5 * Math.cos(2 * Math.PI * t)),
                y: y + h * (0.5 + 0.5 * Math.sin(2 * Math.PI * t)),
              }),
              this.quality,
            );
          }
        }
      }
    this.render();
  }
  destroy() {
    if (this.gl) {
      const canvas = this.gl.canvas as HTMLCanvasElement;
      canvas.removeEventListener("webglcontextlost", this.lost);
      canvas.removeEventListener("webglcontextrestored", this.restored);
      this.gpu?.destroy();
      this.gl.getExtension("WEBGL_lose_context")?.loseContext();
      canvas.remove();
    }
    this.cpu?.canvas.remove();
    this.gpu = this.gl = this.cpu = this.batch = undefined;
  }
}

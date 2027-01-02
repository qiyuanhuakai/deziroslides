import { layer, Plane, surfaceSize } from "../frameBuffers";
import { AcceleratedEffects } from "./gl";
import type { BrowserFrame } from "../browser";
import type { Scene } from "../scene";

export const modes = ["autoGPU", "compatGPU", "forceGPU"] as const;
export type Backend = (typeof modes)[number];
let preference: Backend = "autoGPU";
export function graphicsPreference() {
  return preference;
}
export function preferBackend(value?: string) {
  preference = modes.find((v) => v === value) ?? "autoGPU";
}
type ParticleBatch = NonNullable<BrowserFrame["packet"]["particles"]>;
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
  private cpu?: Plane;
  private vector?: SVGSVGElement;
  private dropVector() {
    this.vector?.remove();
    this.vector = undefined;
  }
  // Rare environments block both canvas contexts. Reuse the evaluated
  // capsules without advancing the clock or changing their identities.
  private fallback(w: number, h: number, batch: ParticleBatch) {
    const ns = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(ns, "svg");
    svg.setAttribute("viewBox", "0 0 " + w + " " + h);
    svg.setAttribute("aria-hidden", "true");
    Object.assign(svg.style, {
      position: "absolute",
      inset: "0",
      width: "100%",
      height: "100%",
      pointerEvents: "none",
      zIndex: "2147483070",
    });
    svg.setAttribute("stroke-linecap", "round");
    const a = batch.data;
    for (let i = 0; i < batch.count * 9; i += 9) {
      const line = document.createElementNS(ns, "line");
      line.setAttribute("x1", String(a[i]));
      line.setAttribute("x2", String(a[i + 2]));
      line.setAttribute("y1", String(a[i + 1]));
      line.setAttribute("y2", String(a[i + 3]));
      line.setAttribute("stroke-width", String(a[i + 4]));
      line.setAttribute(
        "stroke",
        "rgb(" +
          [a[i + 5], a[i + 6], a[i + 7]]
            .map((v) => Math.round(v * 255))
            .join(",") +
          ")",
      );
      line.setAttribute("stroke-opacity", String(a[i + 8]));
      svg.append(line);
    }
    svg.classList.add("motion-effects");
    const start = performance.now();
    if (this.vector) this.vector.replaceWith(svg);
    else this.scene.stage.append(svg);
    this.vector = svg;
    if (this.gl) (this.gl.canvas as HTMLCanvasElement).hidden = true;
    this.cpu?.destroy();
    this.cpu = undefined;
    this.scene.stage.dataset.backend = "SVG";
    return performance.now() - start;
  }
  private scale = 1;
  private pixels = 16 * 1024 ** 2;
  private report() {
    const canvas = this.gl?.canvas;
    const gpu =
      canvas && this.gpu ? Math.ceil(canvas.width * canvas.height * 2.5) : 0;
    this.scene.stage.dataset.effectBytes = String(
      ((this.cpu?.pixels ?? 0) + gpu) * 4 +
        (this.batch?.data.byteLength ?? 0) * (gpu ? 2 : 1),
    );
  }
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
    const canvas = layer("motion-effects");
    canvas.hidden = true;
    canvas.style.zIndex = "2147483070";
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
    let commit = 0;
    if (!batch?.count) {
      this.dropVector();
      if (this.gl) (this.gl.canvas as HTMLCanvasElement).hidden = true;
      this.cpu?.destroy();
      this.cpu = undefined;
      if (this.gpu) {
        this.gpu.destroy();
        this.gpu = undefined;
        this.gl!.canvas.width = 1;
        this.gl!.canvas.height = 1;
      }
      this.batch = undefined;
      this.report();
      if (stage.dataset.backend !== "SVG") stage.dataset.backend = "SVG";
      return 0;
    }
    const [x, y] = surfaceSize(
      w,
      h,
      this.scale / (this.quality > 0 ? 1.5 : 1),
      this.pixels / 5,
    );
    if (this.current !== preference) {
      this.current = preference;
      if (!this.gl?.isContextLost()) this.unavailable = false;
    }
    if (preference !== "compatGPU" && !this.unavailable) {
      try {
        const renderer = this.start();
        commit = renderer.paint(
          batch.data,
          batch.count,
          w,
          h,
          batch.blur,
          x,
          y,
        );
        this.dropVector();
        (this.gl!.canvas as HTMLCanvasElement).hidden = false;
        this.cpu?.destroy();
        this.cpu = undefined;
        stage.dataset.backend = "WebGL2";
        delete stage.dataset.fallback;
        this.report();
        return commit;
      } catch (e) {
        this.unavailable = true;
        stage.dataset.fallback =
          e instanceof Error && e.message.startsWith("GL_")
            ? e.message
            : "GL_UNAVAILABLE";
      }
    }
    try {
      const plane = (this.cpu ??= new Plane(stage, "motion-effects"));
      const ctx = plane.prepare(x, y);
      software(ctx, w, h, batch);
      const start = performance.now();
      const canvas = plane.commit(2147483070);
      this.dropVector();
      canvas.style.color = ctx.canvas.style.color;
      canvas.style.filter = ctx.canvas.style.filter;
      if (this.gl) (this.gl.canvas as HTMLCanvasElement).hidden = true;
      if (preference === "compatGPU") delete stage.dataset.fallback;
      stage.dataset.backend = "Canvas";
      commit = performance.now() - start;
    } catch {
      stage.dataset.fallback = "CANVAS_UNAVAILABLE";
      commit = this.fallback(w, h, batch);
    }
    this.report();
    return commit;
  }
  draw(frame: BrowserFrame, scale = 1, pixels = 16 * 1024 ** 2) {
    this.scale = scale;
    this.pixels = pixels;
    this.batch = frame.packet.particles;
    this.quality = frame.quality ?? 0;
    return this.render();
  }
  destroy() {
    this.dropVector();
    if (this.gl) {
      const canvas = this.gl.canvas as HTMLCanvasElement;
      canvas.removeEventListener("webglcontextlost", this.lost);
      canvas.removeEventListener("webglcontextrestored", this.restored);
      this.gpu?.destroy();
      this.gl.getExtension("WEBGL_lose_context")?.loseContext();
      canvas.remove();
    }
    this.cpu?.destroy();
    this.gpu = this.gl = this.cpu = this.batch = undefined;
  }
}

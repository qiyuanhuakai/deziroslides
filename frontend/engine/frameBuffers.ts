// HTML playback has its own process in many browsers. Bound all active panes,
// including both sides of a replacement, independently of the native pool.
// Limits are for backing pixels, not an estimate of total driver use.
export function pixelBudget(scale: number, width: number, height: number) {
  const memory = (navigator as Navigator & { deviceMemory?: number })
    .deviceMemory;
  const cap = memory && memory <= 2 ? 32 : memory && memory <= 4 ? 64 : 128;
  return Math.min(
    cap * 262144,
    8 * 1024 ** 2 + 3 * width * height * scale ** 2,
  );
}

export function surfaceSize(
  w: number,
  h: number,
  scale: number,
  pixels: number,
) {
  const k = Math.min(scale, Math.sqrt(pixels / (w * h)), 8192 / Math.max(w, h));
  return [Math.max(1, Math.floor(w * k)), Math.max(1, Math.floor(h * k))];
}

export function layer(name: string) {
  const el = document.createElement("canvas");
  el.className = name;
  el.setAttribute("aria-hidden", "true");
  Object.assign(el.style, {
    position: "absolute",
    inset: "0",
    width: "100%",
    height: "100%",
    pointerEvents: "none",
  });
  return el;
}
function buffer(canvas: HTMLCanvasElement, w: number, h: number) {
  if (canvas.width !== w) canvas.width = w;
  if (canvas.height !== h) canvas.height = h;
  const ctx = canvas.getContext("2d");
  if (!ctx || ctx.isContextLost?.()) throw Error("CANVAS_UNAVAILABLE");
  return ctx;
}

// Only the detached surface is ever cleared. Replace a resized front after
// populating it. For the common same-size case, keep one compositor layer.
export class Plane {
  front?: HTMLCanvasElement;
  private back?: HTMLCanvasElement;
  constructor(
    private stage: HTMLElement,
    private name: string,
  ) {}
  get pixels() {
    return (
      (this.back ? this.back.width * this.back.height : 0) +
      (this.front ? this.front.width * this.front.height : 0)
    );
  }
  private lost = () => {
    this.stage.dispatchEvent(new Event("repaintframe", { bubbles: true }));
  };
  prepare(w: number, h: number) {
    if (this.back?.getContext("2d")?.isContextLost?.()) this.back = undefined;
    const ctx = buffer((this.back ??= document.createElement("canvas")), w, h);
    ctx.resetTransform();
    ctx.clearRect(0, 0, w, h);
    return ctx;
  }
  commit(z: number) {
    const back = this.back!;
    let next = this.front;
    if (
      !next ||
      next.width !== back.width ||
      next.height !== back.height ||
      next.getContext("2d")?.isContextLost?.()
    ) {
      next = layer(this.name);
    }
    const ctx = buffer(next, back.width, back.height);
    ctx.globalCompositeOperation = "copy";
    ctx.drawImage(back, 0, 0);
    next.style.zIndex = String(z);
    if (this.front !== next) {
      next.addEventListener("contextlost", this.lost);
      if (this.front) {
        this.front.removeEventListener("contextlost", this.lost);
        this.front.replaceWith(next);
        this.front.width = 0;
      } else this.stage.append(next);
      this.front = next;
    }
    return next;
  }
  destroy() {
    if (this.front) {
      this.front.removeEventListener("contextlost", this.lost);
      this.front.remove();
      this.front.width = 0;
    }
    if (this.back) this.back.width = 0;
    this.front = this.back = undefined;
  }
}

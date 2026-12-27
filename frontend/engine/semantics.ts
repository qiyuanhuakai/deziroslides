import type { Obj } from "./plan";

export type Detail = "overview" | "label" | "detail";
const levels = ["overview", "label", "detail"] as const;

// The dead band is applied only along a continuous camera move. A seek
// samples the requested state directly, independent of the previous stop.
export function detailLevel(
  size: number,
  config: Obj,
  previous?: Detail,
): Detail {
  const start = Number(config.labelAt ?? 60),
    end = Number(config.detailAt ?? 160);
  const gap = Math.min(
    (end - start) / 2,
    Math.max(0, Number(config.hysteresis ?? 4)),
  );
  const last = previous ? levels.indexOf(previous) : -1;
  const threshold = (cutoff: number, n: number) =>
    cutoff + (last < 0 ? 0 : last < n ? gap : -gap);
  return size < threshold(start, 1)
    ? "overview"
    : size < threshold(end, 2)
      ? "label"
      : "detail";
}

// One policy is shared by the active surface and all its comparison views.
// Restore more slowly than we shed decorative work. Neither operation
// may drop content, alter opacity or change the camera.
export type Quality = 0 | 1 | 2 | 3;
export class PaintBudget {
  quality: Quality = 0;
  private since = 0;
  private count = 0;
  private last = 0;
  private healthy = 0;
  sample(now: number) {
    if (!this.since || now - this.last > 400) {
      this.since = now;
      if (now - this.last > 400) this.healthy = 0;
      this.count = 0;
    }
    this.count++;
    const elapsed = now - this.since;
    if (elapsed >= 1500) {
      const fps = ((this.count - 1) * 1000) / elapsed;
      if (fps < 26 && this.quality < 3)
        this.quality = (this.quality + 1) as Quality;
      this.healthy = fps >= 48 ? this.healthy + 1 : 0;
      if (this.healthy >= 3 && this.quality > 0) {
        this.quality = (this.quality - 1) as Quality;
        this.healthy = 0;
      }
      this.count = 0;
      this.since = 0;
    }
    this.last = now;
    return this.quality;
  }
}

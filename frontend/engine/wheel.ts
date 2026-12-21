// Pixel wheels, line wheels and precision pads all pass through this gate.
// It deliberately has no page cursor. A pulse is the same command as a key.
export type WheelSample = {
  deltaX: number;
  deltaY: number;
  deltaMode: number;
  timeStamp: number;
  ctrlKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
  metaKey?: boolean;
};
export type WheelOptions = {
  wheelZoom?: boolean;
  reverseWheel?: boolean;
  spread?: boolean;
  editor?: boolean;
  // The position of a top-level slide, in screen pixels relative to center.
  editorPage?: { y: number; limit: number };
  pageHeight?: number;
};
export type WheelIntent =
  | { type: "zoom" | "fan"; delta: number }
  | { type: "pan"; x: number; y: number }
  | { type: "prev" | "next" };

export function linesToPixels(e: WheelSample, pageHeight = 800) {
  const scale =
    e.deltaMode === 1 ? 20 : e.deltaMode === 2 ? Math.max(1, pageHeight) : 1;
  return [e.deltaX * scale, e.deltaY * scale];
}

// Leave room for the editor tools above and below the paper at either end.
export const paperInset = 56;
export function paperLimit(height: number, viewport: number) {
  return Math.max(0, (height - viewport) / 2 + paperInset);
}

export class WheelGate {
  private last = -Infinity;
  private total = 0;
  private locked = false;
  private mode = "";
  private direction = 0;
  private tail = false;
  reset() {
    this.last = -Infinity;
    this.mode = "";
    this.total = 0;
    this.locked = false;
    this.direction = 0;
    this.tail = false;
  }
  read(e: WheelSample, opt: WheelOptions = {}): WheelIntent | undefined {
    const [x, y] = linesToPixels(e, opt.pageHeight);
    if (!Number.isFinite(x + y)) return;
    const page =
      opt.editor && !e.shiftKey && !e.altKey && Math.abs(y) > Math.abs(x)
        ? opt.editorPage
        : undefined;
    const mode =
      e.ctrlKey || e.metaKey
        ? "ctrl"
        : opt.editor
          ? page
            ? "page"
            : "pan"
          : e.altKey || (opt.wheelZoom && opt.spread)
            ? "fan"
            : opt.wheelZoom
              ? "zoom"
              : e.shiftKey
                ? "shift"
                : "play";
    const quiet = e.timeStamp - this.last >= 180 || e.timeStamp < this.last;
    if (quiet || mode !== this.mode) {
      this.tail =
        !quiet &&
        (this.mode === "ctrl" || this.mode === "fan" || this.tail) &&
        (mode === "play" || mode === "page");
      this.total = 0;
      this.locked = false;
      this.direction = 0;
    }
    this.mode = mode;
    this.last = e.timeStamp;
    if (mode === "pan")
      return e.shiftKey
        ? { type: "pan", x: Math.abs(x) > Math.abs(y) ? x : y, y: 0 }
        : { type: "pan", x, y };
    if (!y || mode === "shift") return;
    if (mode === "zoom" || mode === "ctrl" || mode === "fan")
      return {
        type: mode === "fan" ? "fan" : "zoom",
        delta: Math.max(-800, Math.min(800, y)),
      };
    if (Math.abs(x) >= Math.abs(y)) return;
    const d = Math.sign(y);
    // Browser wheel notches are normally 100 px (Chromium), 120 px
    // (WebView2), 3 lines (Firefox) or a whole page in page mode.
    const notch = e.deltaMode !== 0 || (!x && [100, 120].includes(Math.abs(y)));
    if (this.tail && !(page && notch)) return;
    if (page) {
      // One event can reach the edge OR change pages. Never carry an
      // overshoot (or the tail of a touchpad swipe) onto the next page.
      if (!notch && this.locked && (d === this.direction || Math.abs(y) < 6))
        return;
      const remaining = page.limit + d * page.y;
      if (remaining > 0.5) {
        this.total = 0;
        this.locked = false;
        this.direction = d;
        return { type: "pan", x, y: d * Math.min(Math.abs(y), remaining) };
      }
    }
    if (!notch) {
      if (Math.abs(y) < 1) return;
      if (d !== this.direction) {
        if (this.locked && Math.abs(y) < 6) return;
        this.direction = d;
        this.total = 0;
        this.locked = false;
      }
      if (this.locked) return;
      this.total += Math.abs(y);
      if (this.total < 60) return;
      this.locked = true;
    } else {
      this.locked = true;
      this.direction = d;
      this.total = 0;
    }
    return { type: d > 0 !== (!page && !!opt.reverseWheel) ? "next" : "prev" };
  }
}
export function ownsWheel(e: WheelEvent, host: Element) {
  if (e.defaultPrevented) return false;
  for (const el of e.composedPath()) {
    if (el === host) return true;
    if (!(el instanceof Element)) continue;
    if (
      el.matches(
        "input,textarea,select,button,iframe,video,audio,dialog,[contenteditable]:not([contenteditable=false]),[data-local-wheel],[role=slider],[role=dialog],.notes,.live-controls,.float,.moveable-control,.ProseMirror",
      )
    )
      return false;
    if (el.scrollHeight > el.clientHeight || el.scrollWidth > el.clientWidth) {
      const s = getComputedStyle(el);
      if (/auto|scroll/.test(s.overflowX + " " + s.overflowY)) return false;
    }
  }
  return false;
}
export type ZoomView = { zoom: number; center: number[] };
export const unitView = (): ZoomView => ({ zoom: 1, center: [0.5, 0.5] });
// A similarity around the projected hit point also fixes the ray/plane
// intersection for any depth. No inversion of a nearly edge-on plane.
export function zoomAt(
  view: ZoomView,
  factor: number,
  point: number[],
): ZoomView {
  const zoom = Math.max(1, Math.min(8, view.zoom * factor));
  if (zoom === 1) return unitView();
  const center = view.center.map((c, i) =>
    Math.max(0, Math.min(1, c + (point[i] - 0.5) * (1 / view.zoom - 1 / zoom))),
  ) as [number, number];
  return { zoom, center };
}

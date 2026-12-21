import { clamp } from "./motion/types";
import {
  type Tile,
  type Rect,
  TileIndex,
  bounds,
  fit,
  inView,
  nearestSnap,
  zoomAt,
  type Camera2,
  hit,
} from "./atlas";
import "./atlas.css";
export type AtlasOptions = {
  t: (s: string) => string;
  select: (ids: string[]) => void;
  preview?: (t: Tile) => void;
  move?: (positions: Tile[]) => void;
  edit?: (id: string) => void;
  zoom?: (n: number) => void;
};
function child<K extends keyof HTMLElementTagNameMap>(
  parent: HTMLElement,
  tag: K,
  cls: string,
) {
  const n = document.createElement(tag);
  n.className = cls;
  parent.append(n);
  return n;
}
function place(n: HTMLElement, a: Rect) {
  Object.assign(n.style, {
    transform: "translate(" + a.x + "px," + a.y + "px)",
    width: Math.max(a.w, 1) + "px",
    height: Math.max(a.h, 1) + "px",
  });
}
function drawArea(c: HTMLCanvasElement) {
  const d = Math.min(window.devicePixelRatio || 1, 2),
    w = c.clientWidth,
    h = c.clientHeight;
  if (c.width !== Math.round(w * d) || c.height !== Math.round(h * d)) {
    c.width = Math.round(w * d);
    c.height = Math.round(h * d);
  }
  const g = c.getContext("2d")!;
  g.setTransform(d, 0, 0, d, 0, 0);
  g.clearRect(0, 0, w, h);
  return { g, w, h };
}
type Drag = {
  sx: number;
  sy: number;
  first?: Tile;
  moving?: Tile[];
  base: Camera2;
  box?: boolean;
  moved?: boolean;
  mode: string;
  id: number;
};
export class AtlasView {
  private index = new TileIndex([]);
  private tiles = new Map<string, Tile>();
  private nodes = new Map<string, HTMLButtonElement>();
  private route: string[] = [];
  private layer: HTMLElement;
  private mini: HTMLCanvasElement;
  private lines: HTMLCanvasElement;
  private box: HTMLElement;
  private resize: ResizeObserver;
  private abort = new AbortController();
  private c?: Camera2;
  private d?: Drag;
  private cameraMini?: Camera2;
  private queued = 0;
  private selected: string[] = [];
  private hovered = "";
  current = "";
  done = new Set<string>();
  snap = true;
  constructor(
    readonly root: HTMLElement,
    readonly opt: AtlasOptions,
  ) {
    root.classList.add("atlas-field");
    root.dataset.localWheel = "";
    root.tabIndex = 0;
    root.setAttribute("aria-label", opt.t("spaceMap"));
    this.lines = child(root, "canvas", "atlas-routes");
    this.layer = child(root, "div", "atlas-tiles");
    this.box = child(root, "div", "atlas-box");
    this.box.hidden = true;
    this.mini = child(root, "canvas", "atlas-mini");
    this.mini.title = opt.t("mapMini");
    this.resize = new ResizeObserver(() => this.schedule());
    this.resize.observe(root);
    const signal = this.abort.signal;
    root.addEventListener(
      "wheel",
      (e) => {
        if (!this.c) return;
        e.preventDefault();
        e.stopPropagation();
        const k =
          e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? root.clientHeight : 1;
        const b = root.getBoundingClientRect();
        if (e.ctrlKey || e.metaKey)
          this.zoom(
            Math.exp(Math.max(-1, Math.min(1, -e.deltaY * k * 0.002))),
            e.clientX - b.left - b.width / 2,
            e.clientY - b.top - b.height / 2,
          );
        else {
          this.c.x +=
            ((e.shiftKey ? e.deltaY || e.deltaX : e.deltaX) * k) / this.c.zoom;
          if (!e.shiftKey) this.c.y += (e.deltaY * k) / this.c.zoom;
          this.schedule();
        }
      },
      { signal, passive: false },
    );
    root.addEventListener("pointerdown", (e) => this.start(e), { signal });
    root.addEventListener("pointermove", (e) => this.change(e), { signal });
    root.addEventListener("pointerup", (e) => this.end(e), { signal });
    root.addEventListener("pointercancel", (e) => this.end(e, true), {
      signal,
    });
    root.addEventListener(
      "keydown",
      (e) => {
        if (!this.c) return;
        const delta = e.shiftKey ? 40 : 8,
          x =
            e.key === "ArrowRight" ? delta : e.key === "ArrowLeft" ? -delta : 0,
          y = e.key === "ArrowDown" ? delta : e.key === "ArrowUp" ? -delta : 0;
        if (x || y) {
          if (opt.move && this.selected.length) this.move(this.items(), x, y);
          else {
            this.c.x += (x * 6) / this.c.zoom;
            this.c.y += (y * 6) / this.c.zoom;
            this.schedule();
          }
        } else if (e.key === "+" || e.key === "=") this.zoom(1.25);
        else if (e.key === "-") this.zoom(0.8);
        else if (e.key === "0") this.fitAll();
        else if ((e.ctrlKey || e.metaKey) && e.key === "a" && opt.move)
          this.select([...this.tiles.keys()]);
        else return;
        e.preventDefault();
        e.stopPropagation();
      },
      { signal },
    );
  }
  destroy() {
    this.abort.abort();
    this.resize.disconnect();
    cancelAnimationFrame(this.queued);
    this.root.replaceChildren();
    this.nodes.clear();
  }
  update(tiles: Tile[], route: string[], selected: string[]) {
    this.index = new TileIndex(tiles);
    this.tiles = new Map(tiles.map((t) => [t.id, t]));
    this.route = route;
    this.selected = selected;
    this.schedule();
  }
  private items() {
    return this.selected
      .map((id) => this.tiles.get(id))
      .filter((t): t is Tile => !!t);
  }
  private tile(e: Event) {
    return this.tiles.get(
      (e.target as HTMLElement).closest<HTMLButtonElement>("[data-tile]")
        ?.dataset.tile ?? "",
    );
  }
  private choose(id: string, multi = false) {
    if (multi && this.opt.move)
      this.select(
        this.selected.includes(id)
          ? this.selected.filter((s) => s !== id)
          : [...this.selected, id],
      );
    else this.select([id]);
  }
  private select(ids: string[]) {
    this.selected = ids;
    this.opt.select(ids);
    this.schedule();
  }
  private start(e: PointerEvent) {
    if (!this.c || this.d || e.button > 1) return;
    this.root.focus({ preventScroll: true });
    const first = e.button === 1 ? undefined : this.tile(e),
      mode = e.target === this.mini ? "mini" : first ? "item" : "pan";
    if (first) {
      if (first.collapsed && this.opt.edit) {
        this.opt.edit(first.id);
        return;
      }
      if (
        !this.selected.includes(first.id) ||
        e.ctrlKey ||
        e.metaKey ||
        e.shiftKey
      )
        this.choose(first.id, e.ctrlKey || e.metaKey || e.shiftKey);
      this.opt.preview?.(first);
    }
    this.d = {
      sx: e.clientX,
      sy: e.clientY,
      first,
      base: { ...this.c },
      box: !first && !!this.opt.move && e.shiftKey,
      mode,
      id: e.pointerId,
    };
    if (mode === "mini") this.miniGo(e);
    this.root.setPointerCapture(e.pointerId);
    e.preventDefault();
  }
  private miniGo(e: PointerEvent) {
    if (!this.c || !this.cameraMini) return;
    const b = this.mini.getBoundingClientRect(),
      c = this.cameraMini;
    this.c = {
      x: c.x + (e.clientX - b.left - b.width / 2) / c.zoom,
      y: c.y + (e.clientY - b.top - b.height / 2) / c.zoom,
      zoom: this.c.zoom,
    };
    this.schedule();
  }
  private change(e: PointerEvent) {
    const d = this.d;
    if (!d) {
      const q = this.tile(e);
      if (q?.id !== this.hovered && q && e.pointerType !== "touch") {
        this.hovered = q.id;
        this.opt.preview?.(q);
      }
      return;
    }
    if (e.pointerId !== d.id) return;
    if (d.mode === "mini") return this.miniGo(e);
    const sx = e.clientX - d.sx,
      sy = e.clientY - d.sy;
    if (!d.moved && Math.hypot(sx, sy) < 3) return;
    d.moved = true;
    const dx = sx / d.base.zoom,
      dy = sy / d.base.zoom;
    if (d.box) {
      const b = this.root.getBoundingClientRect();
      const area = {
        x: Math.min(d.sx, e.clientX) - b.left,
        y: Math.min(d.sy, e.clientY) - b.top,
        w: Math.abs(sx),
        h: Math.abs(sy),
      };
      this.box.hidden = false;
      place(this.box, area);
      this.select(
        this.index.tiles
          .filter((t) => hit(area, inView(t, d.base, b.width, b.height)))
          .map((t) => t.id),
      );
    } else if (d.first && this.opt.move && this.selected.includes(d.first.id)) {
      const ids = new Set(this.selected);
      const [u, v] =
        this.snap && !e.altKey
          ? nearestSnap(
              d.first,
              this.index.tiles.filter((t) => !ids.has(t.id)),
              dx,
              dy,
              7 / d.base.zoom,
            )
          : [dx, dy];
      d.moving = this.items().map((t) => ({ ...t, x: t.x + u, y: t.y + v }));
    } else this.c = { ...d.base, x: d.base.x - dx, y: d.base.y - dy };
    this.schedule();
  }
  private move(a: Tile[], dx: number, dy: number) {
    this.opt.move?.(a.map((t) => ({ ...t, x: t.x + dx, y: t.y + dy })));
  }
  private end(e: PointerEvent, cancel = false) {
    if (!this.d || this.d.id !== e.pointerId) return;
    const d = this.d;
    this.d = undefined;
    this.box.hidden = true;
    if (this.root.hasPointerCapture(e.pointerId))
      this.root.releasePointerCapture(e.pointerId);
    if (!cancel && d.moving) this.move(d.moving, 0, 0);
    if (!cancel && !d.moved && d.mode === "pan" && !d.box && this.opt.move)
      this.select([]);
    this.schedule();
  }
  fitAll(items = this.index.tiles) {
    if (!items.length || !this.root.clientWidth) return;
    this.c = fit(bounds(items), this.root.clientWidth, this.root.clientHeight);
    this.schedule();
  }
  locate(id: string) {
    const item = this.tiles.get(id);
    if (!item) return;
    this.c = fit(item, this.root.clientWidth, this.root.clientHeight);
    this.c.zoom *= 0.62;
    this.schedule();
  }
  zoom(factor: number, x = 0, y = 0) {
    if (this.c) this.c = zoomAt(this.c, factor, x, y);
    this.schedule();
  }
  schedule() {
    if (!this.queued)
      this.queued = requestAnimationFrame(() => {
        this.queued = 0;
        this.draw();
      });
  }
  private draw() {
    const { g, w, h } = drawArea(this.lines);
    if (!w || !h) return;
    const all = this.index.tiles,
      b = bounds(all);
    const c = this.c ?? (this.c = fit(b, w, h));
    this.opt.zoom?.(c.zoom);
    const bg = getComputedStyle(this.root);
    const color = bg.getPropertyValue("--accent").trim() || "#2186e8";
    const pitch = 80 * c.zoom * 2 ** Math.ceil(Math.log2(24 / (80 * c.zoom)));
    this.root.style.backgroundSize = pitch + "px " + pitch + "px";
    this.root.style.backgroundPosition =
      w / 2 -
      ((c.x * c.zoom) % pitch) +
      "px " +
      (h / 2 - ((c.y * c.zoom) % pitch)) +
      "px";
    const shift = new Map((this.d?.moving ?? []).map((t) => [t.id, t]));
    const visible = this.index.visible({
      x: c.x - (w / 2 + 64) / c.zoom,
      y: c.y - (h / 2 + 64) / c.zoom,
      w: (w + 128) / c.zoom,
      h: (h + 128) / c.zoom,
    });
    const targets = new Set([...visible.map((t) => t.id), ...shift.keys()]);
    const chosen = new Set(this.selected);
    for (const [id, n] of this.nodes)
      if (!targets.has(id)) {
        n.remove();
        this.nodes.delete(id);
      }
    const point = (t: Tile) => inView(shift.get(t.id) ?? t, c, w, h);
    g.strokeStyle = color;
    g.globalAlpha = 0.65;
    g.lineWidth = 1.5;
    g.beginPath();
    let prev: Rect | undefined;
    for (const key of this.route) {
      const t = this.tiles.get(key);
      if (!t) continue;
      const a = point(t);
      if (prev) {
        const x = prev.x + prev.w / 2,
          y = prev.y + prev.h / 2,
          X = a.x + a.w / 2,
          Y = a.y + a.h / 2;
        g.moveTo(x, y);
        g.lineTo(X, Y);
        const q = Math.atan2(Y - y, X - x);
        for (const dir of [q - 0.55, q + 0.55]) {
          g.moveTo((X + x) / 2, (Y + y) / 2);
          g.lineTo(
            (X + x) / 2 - 6 * Math.cos(dir),
            (Y + y) / 2 - 6 * Math.sin(dir),
          );
        }
      }
      prev = a;
    }
    g.stroke();
    g.globalAlpha = 1;
    for (const key of targets) {
      const t = this.tiles.get(key);
      if (!t) continue;
      const r = point(t);
      if (r.w < 16 || r.h < 12) {
        const old = this.nodes.get(key);
        old?.remove();
        this.nodes.delete(key);
        g.fillStyle =
          chosen.has(key) || this.current === key ? color : "#798fa5";
        g.fillRect(r.x, r.y, Math.max(2, r.w), Math.max(2, r.h));
        continue;
      }
      let n = this.nodes.get(key);
      if (!n) {
        n = child(this.layer, "button", "atlas-tile");
        n.type = "button";
        n.dataset.tile = key;
        child(n, "span", "atlas-cap");
        child(n, "strong", "atlas-title");
        n.onclick = (e) => {
          if (e.detail) return;
          this.choose(key, e.ctrlKey || e.metaKey);
          const t = this.tiles.get(key);
          if (t) this.opt.preview?.(t);
        };
        n.ondblclick = () => this.opt.edit?.(key);
        this.nodes.set(key, n);
      }
      const cap =
        (this.done.has(key) ? "✓ " : "") +
        (t.number || "◇") +
        (r.w >= 98 ? "  " + t.chapter : "");
      if (n.children[0].textContent !== cap) n.children[0].textContent = cap;
      const str = t.title + (t.collapsed ? " (" + t.collapsed + ")" : "");
      if (n.children[1].textContent !== str) n.children[1].textContent = str;
      n.title = str;
      n.setAttribute("aria-label", cap + " " + str);
      n.setAttribute("aria-pressed", String(chosen.has(key)));
      n.classList.toggle("current", this.current === key);
      n.classList.toggle("compact", r.h < 49 || r.w < 62);
      n.classList.toggle("folded", !!t.collapsed);
      n.style.fontSize = clamp(r.w / 11, 10, 20) + "px";
      place(n, r);
    }
    const { g: m, w: W, h: H } = drawArea(this.mini);
    const z = (this.cameraMini = fit(b, W, H, 7));
    for (const t of all) {
      const a = inView(shift.get(t.id) ?? t, z, W, H);
      m.fillStyle =
        chosen.has(t.id) || t.id === this.current ? color : "#869ab2";
      m.fillRect(a.x, a.y, Math.max(1, a.w - 1), Math.max(1, a.h - 1));
    }
    const a = inView(
      {
        x: c.x - w / 2 / c.zoom,
        y: c.y - h / 2 / c.zoom,
        w: w / c.zoom,
        h: h / c.zoom,
      },
      z,
      W,
      H,
    );
    m.strokeStyle = color;
    m.lineWidth = 1.6;
    m.strokeRect(a.x, a.y, Math.max(2, a.w), Math.max(2, a.h));
  }
}

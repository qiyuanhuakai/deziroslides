import type { Obj, Plan } from "./plan";
import { clamp } from "./motion/types";
export type Rect = { x: number; y: number; w: number; h: number };
export type Tile = Rect & {
  id: string;
  title: string;
  chapter: string;
  section: string;
  number: number;
  scene: string;
  index: number;
  accent?: string;
  collapsed?: number;
  overview?: string;
  private?: boolean;
};
export type Camera2 = { x: number; y: number; zoom: number };
export type PageSet = { tiles: Tile[]; route: string[] };
export function bounds(items: Rect[]): Rect {
  if (!items.length) return { x: 0, y: 0, w: 1280, h: 720 };
  let x = Infinity,
    y = x,
    X = -x,
    Y = X;
  for (const p of items) {
    x = Math.min(x, p.x);
    y = Math.min(y, p.y);
    X = Math.max(X, p.x + p.w);
    Y = Math.max(Y, p.y + p.h);
  }
  return { x, y, w: Math.max(X - x, 1), h: Math.max(Y - y, 1) };
}
export const hit = (tile: Rect, r: Rect) =>
  tile.x < r.x + r.w &&
  tile.y < r.y + r.h &&
  tile.x + tile.w > r.x &&
  tile.y + tile.h > r.y;
// The view centre is the floating origin. Never subtract two huge, already
// scaled CSS translations; thin route strokes otherwise shimmer under zoom.
export function inView(p: Rect, c: Camera2, w: number, h: number): Rect {
  return {
    x: (p.x - c.x) * c.zoom + w / 2,
    y: (p.y - c.y) * c.zoom + h / 2,
    w: p.w * c.zoom,
    h: p.h * c.zoom,
  };
}
export function fit(r: Rect, w: number, h: number, margin = 28): Camera2 {
  return {
    x: r.x + r.w / 2,
    y: r.y + r.h / 2,
    zoom: clamp(
      Math.min(
        Math.max(1, w - 2 * margin) / r.w,
        Math.max(1, h - 2 * margin) / r.h,
      ),
      1e-12,
      10,
    ),
  };
}
export function zoomAt(c: Camera2, factor: number, x: number, y: number) {
  const z = clamp(c.zoom * factor, 1e-12, 10);
  return {
    x: c.x + x * (1 / c.zoom - 1 / z),
    y: c.y + y * (1 / c.zoom - 1 / z),
    zoom: z,
  };
}
// Map a small number of nearby chunks. Extremely large frames and overviews
// use a bounded linear fallback instead of allocating a vast empty grid.
export class TileIndex {
  private chunks = new Map<string, Tile[]>();
  private big: Tile[] = [];
  constructor(readonly tiles: Tile[]) {
    for (const t of tiles)
      if (
        !this.range(t, (k) => {
          const a = this.chunks.get(k) ?? [];
          a.push(t);
          this.chunks.set(k, a);
        })
      )
        this.big.push(t);
  }
  private range(t: Rect, fn: (s: string) => void) {
    const a = Math.floor(t.x / 3072),
      b = Math.floor(t.y / 3072),
      c = Math.floor((t.x + t.w) / 3072),
      d = Math.floor((t.y + t.h) / 3072);
    if (
      (c - a + 1) * (d - b + 1) > 400 ||
      ![a, b, c, d].every(Number.isSafeInteger)
    )
      return false;
    for (let x = a; x <= c; x++) for (let y = b; y <= d; y++) fn(x + "/" + y);
    return true;
  }
  visible(r: Rect) {
    const possible = new Set(this.big);
    return (
      this.range(r, (k) => this.chunks.get(k)?.forEach((t) => possible.add(t)))
        ? [...possible]
        : this.tiles
    ).filter((t) => hit(t, r));
  }
}
export function pageMap(doc: Obj): Tile[] {
  const list: Tile[] = [],
    pages = new Map<string, Obj>(doc.slides.map((s: Obj) => [s.id, s]));
  const w = doc.meta?.viewport?.width || 1280,
    h = doc.meta?.viewport?.height || 720;
  let row = 0;
  for (const s of doc.sections) {
    for (const [i, id] of s.slideIds.entries()) {
      const page = pages.get(id);
      if (!page) continue;
      const f = page.frame ?? {};
      list.push({
        id,
        number: list.length + 1,
        title: page.title || id,
        scene: page.sceneId,
        index: list.length,
        chapter: s.title || "",
        section: s.id,
        x: f.x ?? w * 1.13 * (i % 5),
        y: f.y ?? h * 1.23 * (row + Math.floor(i / 5)),
        w: f.w ?? w,
        h: f.h ?? h,
        private: f.private || page.private || s.private,
        overview: s.spaceOverviewId,
      });
    }
    row += Math.ceil(s.slideIds.length / 5);
  }
  for (const item of (doc.scenes ?? []) as Obj[])
    if (!item.slideId) {
      const f = item.frame ?? {};
      list.push({
        id: "scene/" + item.id,
        number: 0,
        title: item.title || item.id,
        scene: item.id,
        index: -1,
        chapter: "",
        section: "",
        x: f.x ?? -w * 1.26,
        y: f.y ?? rowAux(list, h),
        w: f.w ?? w,
        h: f.h ?? h,
        private: true,
      });
    }
  return list;
}
function rowAux(tiles: Tile[], h: number) {
  return tiles.reduce((a, t) => a + Number(!t.number), 0) * h * 1.23;
}
export function visibleChapters(tiles: Tile[], sections: Obj[]) {
  const by = new Map(sections.map((s) => [s.id, s]));
  const folded = new Map<string, Tile[]>(),
    out: Tile[] = [];
  for (const item of tiles) {
    let p = by.get(item.section),
      key = "";
    const visited = new Set<string>();
    while (p && !visited.has(p.id)) {
      visited.add(p.id);
      if (p.spaceCollapsed) key = p.id;
      p = by.get(p.spaceParentId);
    }
    if (!key) out.push(item);
    else {
      const a = folded.get(key) ?? [];
      a.push(item);
      folded.set(key, a);
    }
  }
  for (const [id, items] of folded) {
    const s = by.get(id)!;
    const first = items.find((t) => t.id === s.spaceOverviewId) ?? items[0];
    out.push({
      ...first,
      section: id,
      title: s.title || first.title,
      collapsed: items.length,
    });
  }
  return out;
}
// Map repeated route occurrences to one visual frame. A route entry retains
// the actual timeline index, so jumps never resolve to an earlier occurrence.
export function playbackMap(p: Plan) {
  const rows: Tile[] = [],
    by = new Map<string, Tile>();
  const meta = p.document.meta,
    w = meta.viewport?.width || 1280,
    h = meta.viewport?.height || 720;
  for (const [index, s] of (p.stops ?? []).entries()) {
    if (s.stepIndex) continue;
    const key = s.slideId;
    let tile = by.get(key);
    const entry = p.steps[index]?.enter ? index + 1 : index;
    if (!tile) {
      const a = meta["x-map"]?.[key] ?? {},
        j = by.size;
      tile = {
        id: key,
        scene: s.sceneId,
        title: s.title || s.slideId,
        index: entry,
        section: a.sectionId ?? s.section,
        chapter: s.section,
        number: s.number,
        x: a.x ?? (j % 5) * w * 1.13,
        y: a.y ?? Math.floor(j / 5) * h * 1.23,
        w: a.w ?? w,
        h: a.h ?? h,
        overview: a.overview,
      };
      by.set(key, tile);
    }
    rows.push({ ...tile, index: entry });
  }
  return { tiles: [...by.values()], rows };
}
export function nearestSnap(
  a: Tile,
  others: Tile[],
  dx: number,
  dy: number,
  tolerance: number,
) {
  const one = (key: "x" | "y", size: "w" | "h", delta: number) => {
    let min = tolerance,
      adjust = 0;
    for (const t of others) {
      for (const k of [0, 0.5, 1]) {
        const diff = t[key] - a[key] + (t[size] - a[size]) * k - delta;
        if (Math.abs(diff) < min) {
          min = Math.abs(diff);
          adjust = diff;
        }
      }
    }
    return delta + adjust;
  };
  return [one("x", "w", dx), one("y", "h", dy)];
}

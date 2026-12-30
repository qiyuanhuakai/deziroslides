import { subdeck } from "./replay";
import { type Deck, type Obj } from "./plan";
import { sceneDef, type Location } from "./journey";
import { type Layout, interpolateLayout, resolveLayout } from "./motion/layout";
import { clamp, ease5, mix, type MotionFrame } from "../../engine/motion/types";
import { rows } from "./stages";

function fixed(
  info: Obj,
  loc: Location,
  width: number,
  height: number,
): Layout {
  const n = loc.active.length,
    grid = loc.mode === "overview" || info.arrangement === "grid";
  const cols = grid && n > 2 ? Math.ceil(Math.sqrt(n)) : n,
    count = Math.ceil(n / cols);
  const size = Math.min(width / 1280, height / 720),
    gap = 14 * size,
    pad = 22 * size;
  const w = (width - 2 * pad - gap * (cols - 1)) / cols,
    h = (height - 2 * pad - gap * (count - 1)) / count;
  return new Map(
    loc.active.map((id, i) => {
      const row = Math.floor(i / cols),
        rowSize = Math.min(cols, n - row * cols);
      return [
        id,
        {
          x: pad + ((i % cols) + (cols - rowSize) / 2) * (w + gap),
          y: pad + row * (h + gap),
          w,
          h,
          opacity: 1,
          summary: 0,
          priority: 1,
        },
      ];
    }),
  );
}

// Pose maps a child point into the root page. Clip and header use that same
// coordinate system, so hover, pen and selection survive a layout transition.
export function layoutPanes(
  root: Deck,
  info: Obj,
  loc: Location,
  m: MotionFrame | undefined,
  opts: Obj,
) {
  const { width, height } = root,
    size = Math.min(width / 1280, height / 720);
  const cfg = info.viewLayout ?? {},
    dynamic = info.viewLayout || loc.override;
  let layout = dynamic
    ? resolveLayout(info, loc, m, width, height)
    : fixed(info, loc, width, height);
  if (opts.previousLayout && opts.layoutProgress < 1)
    layout = interpolateLayout(
      new Map(Object.entries(opts.previousLayout)),
      layout,
      opts.layoutProgress,
    );
  const out: Obj[] = [];
  for (const v of rows(info)) {
    const cell = layout.get(v.id);
    if (!cell || cell.opacity <= 0 || cell.w < 1 || cell.h < 1) continue;
    const { x, y, w, h, opacity, priority, summary } = cell;
    const sub = subdeck(root, v.sceneId);
    const head = dynamic
      ? Math.max(0, Math.min(h * 0.27, cfg.head ?? 42 * size))
      : 44 * size;
    const f = Math.max(11 * size, Math.min(20 * size, head * 0.48, w / 14));
    const narrow = !dynamic && !!(v.adaptive && v.region && h > w * 0.9),
      pair = narrow && h <= w * 1.25;
    const wide =
      dynamic && v.adaptive && !summary
        ? ease5(clamp((Math.min(w / width, h / height) - 0.52) / 0.23))
        : v.adaptive && !narrow && !dynamic
          ? 1
          : 0;
    const source = v.region ?? { x: 0, y: 0, w: sub.width, h: sub.height };
    const rw = mix(source.w, sub.width, wide),
      rh = mix(source.h, sub.height, wide);
    const rx = source.x * (1 - wide),
      ry = source.y * (1 - wide);
    const roomH = h - head * (1 - summary),
      roomW = w * (1 - 0.69 * summary);
    const k = Math.min(
      roomW / rw,
      (roomH * (narrow ? (pair ? 0.49 : 0.295) : 1)) / rh,
    );
    const left = x + w * 0.24 * summary + (roomW - rw * k) / 2;
    const top =
      y +
      head * (1 - summary) +
      roomH * (narrow ? (pair ? 0.403 : 0.345) : 0.5) -
      (rh * k) / 2;
    const viewport = loc.columns[v.id]?.viewport,
      z = viewport?.zoom ?? 1;
    const dx = ((0.5 - (viewport?.center[0] ?? 0.5) * z) * rw - rx * z) * k;
    const dy = ((0.5 - (viewport?.center[1] ?? 0.5) * z) * rh - ry * z) * k;
    out.push({
      id: v.id,
      sceneId: v.sceneId,
      title: v.title || sceneDef(root.plan, v.sceneId).title || v.id,
      box: [x, y, w, h],
      clip: [left, top, rw * k, rh * k],
      pose: [left + dx, top + dy, k * z],
      head,
      opacity,
      priority,
      summary,
      fontSize: f,
      accent: v.accent,
      description: v.summary || sceneDef(root.plan, v.sceneId).description,
      showStage:
        cfg.showStage !== false &&
        summary < 0.15 &&
        (!dynamic || (w > 342 * size && h > 193 * size && w / f > 25)),
      adaptive: v.adaptive,
      narrow,
    });
  }
  return out.sort((a, b) => a.priority - b.priority);
}

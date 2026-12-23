import { clamp, ease5, mix } from "./motion/types";
import { LayoutPlayer, resolveLayout, type Layout } from "./motion/layout";
import { Deck, type Frame, type Obj, type State } from "./plan";
import { Scene } from "./scene";
import { liveFrame, bindState } from "./live";
import { get } from "./expressions";
import {
  Journey,
  localTimeline,
  sceneDef,
  eventsAt,
  type Exploration,
} from "./journey";
import {
  rows,
  stages,
  localPlan,
  duration,
  atStageTime,
  type Column,
} from "./stages";
import { translate } from "../i18n";
import { ColumnText, styleColumn } from "./column";
import "./display.css";

type Pane = {
  scene: Scene;
  id: string;
  sid: string;
  scale: number;
  left: number;
  top: number;
  missing?: HTMLElement;
  caption?: HTMLElement;
  name?: HTMLElement;
  summary?: ColumnText;
  clip?: Obj;
  dynamic?: {
    cell: HTMLElement;
    holder: HTMLElement;
    bar: HTMLElement;
    line: HTMLElement;
    def: Obj;
    hide?: boolean;
  };
};
export type Painted = Pane & { state: State; step: number; events: Obj[] };
export type DrawOptions = {
  camera?: Obj;
  continuous?: boolean;
  quality?: number;
  parallax?: [number, number];
  interactive?: boolean;
  flat?: boolean;
};
const create = (parent: HTMLElement, cls: string) => {
  const el = document.createElement("div");
  el.className = cls;
  parent.append(el);
  return el;
};
const pixels = (n: number) => n + "px";
const sources = new WeakMap<Deck, Map<string, Deck>>();
export function subdeck(root: Deck, sid: string) {
  const plan = root.plan;
  const sub = localPlan(plan, sid);
  if (sub === plan) return root;
  let cache = sources.get(root);
  if (!cache) {
    cache = new Map();
    sources.set(root, cache);
  }
  const hit = cache.get(sid);
  if (hit) return hit;
  const meta = plan.document.meta;
  const local = new Deck({
    ...sub,
    document: {
      ...sub.document,
      meta: {
        ...sub.document.meta,
        "x-assets": meta["x-assets"] ?? sub.document.meta["x-assets"],
        "x-sceneId": sid,
        "x-scenes": meta["x-scenes"],
        "x-tables": meta["x-tables"],
        "x-variables": meta["x-variables"],
        "x-links": meta["x-links"],
        "x-subplans": meta["x-subplans"],
      },
    },
  });
  cache.set(sid, local);
  return local;
}

export function cameraOverride(
  deck: Deck,
  index: number,
  options: Obj,
  sid?: string,
) {
  if (!options.named_view) return options.camera;
  const key =
    sid ??
    deck.plan.stops?.[index]?.sceneId ??
    deck.plan.document.meta["x-sceneId"];
  const views =
    sceneDef(deck.plan, key).namedViews ??
    deck.plan.document.meta["x-namedViews"] ??
    [];
  const view = views.find((v: Obj) => v.id === options.named_view);
  if (!view || view.private || options.camera)
    throw Error("UNKNOWN_CAMERA_VIEW");
  const { x, y, zoom, tiltX, tiltY, roll, perspective } = view.camera;
  return Object.fromEntries(
    Object.entries({ x, y, zoom, tiltX, tiltY, roll, perspective }).filter(
      ([, v]) => v != null,
    ),
  );
}
// Replay the same public controls for print, MCP screenshots and simulation.
// No wall clock, browser focus or interactive editor is involved.
export function replay(
  deck: Deck,
  index: number,
  ms: number,
  options: Obj = {},
) {
  const p = deck.plan;
  if (!p.document.meta["x-scenes"]) return;
  const journey = new Journey(p);
  let s = journey.run({}, { type: "start", value: index, static: true }).data;
  if (s.explore.problem) throw Error(s.explore.problem);
  if (ms < s.durationMs) {
    s.positionMs = ms;
    s.status = "paused";
  }
  const list: Obj[] = [...(options.interactions ?? [])];
  if (options.stage || options.stage_id)
    list.unshift({
      type: "setStage",
      stageId: options.stage ?? options.stage_id,
      progress: options.progress ?? 1,
    });
  if (options.mode)
    list.push({
      type: "compare",
      mode: options.mode,
      ids: options.view_ids ?? [],
    });
  for (const a of list) {
    if (a.type === "seekMs") {
      if (typeof a.value !== "number" || a.value < 0 || a.value > s.durationMs)
        throw Error("INVALID_POSITION");
      s.positionMs = a.value;
      s.status = "paused";
      continue;
    }
    const direct = ["next", "prev", "jump", "reset", "settle"].includes(a.type);
    s = journey.run(s, direct ? a : { type: "event", event: a }).data;
    if (s.explore.problem) throw Error(s.explore.problem);
  }
  const l = s.explore.local;
  if (l.followMs)
    s.explore.local = atStageTime(p, sceneDef(p, l.sceneId), l, s.positionMs);
  return s;
}
export class Display {
  private director?: LayoutPlayer;
  private key?: string;
  private group?: HTMLElement;
  private panes: Pane[] = [];
  private t;
  painted: Painted[] = [];
  issues: string[] = [];
  constructor(
    readonly scene: Scene,
    language = "en",
  ) {
    this.t = translate(language);
  }
  get deck() {
    return this.scene.deck;
  }
  markPairStart(id: string) {
    for (const pane of this.panes) {
      if (!pane.name) continue;
      if (id && pane.id === id) pane.name.setAttribute("aria-pressed", "true");
      else pane.name.removeAttribute("aria-pressed");
    }
  }
  private release() {
    this.director?.cancel();
    this.director = undefined;
    for (const p of this.panes) if (p.scene !== this.scene) p.scene.destroy();
    this.group?.remove();
    this.group = undefined;
    this.panes = [];
  }
  destroy() {
    this.release();
    this.scene.destroy();
  }
  resize(scale: number) {
    const node = this.group ?? this.scene.stage;
    node.style.transformOrigin = "0 0";
    node.style.transform = "scale(" + scale + ")";
    if (this.director) {
      this.scene.stage.style.transformOrigin = "0 0";
      this.scene.stage.style.transform = node.style.transform;
    }
    if (this.group) {
      this.group.style.width = pixels(this.deck.width);
      this.group.style.height = pixels(this.deck.height);
    }
  }
  language(lang: string) {
    this.t = translate(lang);
  }
  private split(x: Exploration | undefined, views: Obj[], sid: string) {
    const loc = x?.local,
      active = loc?.active ?? [];
    const root = this.scene,
      deck = this.deck;
    const def = sceneDef(deck.plan, sid);
    const nested = localTimeline(deck.plan, x);
    const dynamic = views.length > 0 && (def.viewLayout || loc?.override);
    const key = dynamic
      ? "dynamic/" + sid
      : JSON.stringify([
          nested ? sid : "",
          views.length ? sid : "",
          active,
          loc?.mode,
        ]);
    if (this.key === key) return;
    this.key = key;
    this.release();
    root.stage.style.display = nested || views.length ? "none" : "";
    if (!nested && !views.length) {
      this.panes.push({ scene: root, id: "", sid, scale: 1, left: 0, top: 0 });
      return;
    }
    const group = (this.group = create(
      root.stage.parentElement!,
      "live-group",
    ));
    if (!views.length) {
      const scene = new Scene(subdeck(deck, sid), group);
      this.panes.push({ scene, id: "", sid, scale: 1, left: 0, top: 0 });
      return;
    }
    if (dynamic) {
      this.dynamic(group, views, def, sid, !!nested);
      return;
    }
    const w = deck.width,
      h = deck.height;
    const size = Math.min(w / 1280, h / 720);
    const n = active.length,
      grid = loc?.mode === "overview" || def.arrangement === "grid";
    const cols = grid && n > 2 ? 2 : n,
      count = Math.ceil(n / cols);
    const gap = 14 * size,
      pad = 22 * size,
      head = 44 * size;
    const width = (w - 2 * pad - gap * (cols - 1)) / cols,
      height = (h - 2 * pad - gap * (count - 1)) / count;
    group.dataset.mode = loc?.mode;
    group.classList.add("compare-board");
    if (views.every((v) => v.adaptive && v.region))
      group.classList.add("adaptive-board");
    for (const [i, id] of active.entries()) {
      const v = views.find((item) => item.id === id);
      if (!v) continue;
      const sub = subdeck(deck, v.sceneId);
      const left = pad + (i % cols) * (width + gap),
        top = pad + Math.floor(i / cols) * (height + gap);
      const cell = create(group, "compare-cell");
      if (v.adaptive && v.region)
        styleColumn(cell, sub.plan.document.meta["x-background"], v.accent);
      cell.dataset.view = id;
      Object.assign(cell.style, {
        left: pixels(left),
        top: pixels(top),
        width: pixels(width),
        height: pixels(height),
        fontSize: pixels(20 * size),
      });
      const bar = create(cell, "compare-head");
      bar.style.height = pixels(head);
      const name = create(bar, "compare-name");
      name.textContent =
        v.title ||
        sceneDef(deck.plan, v.sceneId).title ||
        this.t("viewLabel") + " " + (i + 1);
      const caption = create(bar, "compare-state");
      const holder = create(cell, "compare-canvas");
      const narrow = !!(v.adaptive && v.region && height > width * 0.9);
      const pair = narrow && height <= width * 1.25;
      cell.classList.toggle("wide-summary", pair);
      const clip = v.adaptive && !narrow ? undefined : v.region;
      const region = clip ?? { x: 0, y: 0, w: sub.width, h: sub.height };
      const area = height - head;
      const k = Math.min(
        width / region.w,
        (narrow ? area * (pair ? 0.49 : 0.295) : area) / region.h,
      );
      const ox = (width - region.w * k) / 2,
        oy = narrow
          ? area * (pair ? 0.403 : 0.345) - (region.h * k) / 2
          : (area - region.h * k) / 2;
      Object.assign(holder.style, {
        left: pixels(ox),
        top: pixels(head + oy),
        width: pixels(region.w * k),
        height: pixels(region.h * k),
      });
      const scene = new Scene(sub, holder);
      const summary = narrow
        ? new ColumnText(cell, head, head + oy, head + oy + region.h * k)
        : undefined;
      const dx = -region.x * k,
        dy = -region.y * k;
      scene.stage.style.transform =
        "translate(" + dx + "px," + dy + "px) scale(" + k + ")";
      const missing = create(cell, "compare-gap");
      missing.style.top = pixels(head);
      missing.hidden = true;
      missing.textContent = this.t("noStage");
      this.panes.push({
        scene,
        id,
        sid: v.sceneId,
        scale: k,
        left: left + ox + dx,
        top: top + head + oy + dy,
        caption,
        missing,
        name,
        summary,
        clip,
      });
    }
  }
  private dynamic(
    group: HTMLElement,
    views: Obj[],
    def: Obj,
    sid: string,
    nested: boolean,
  ) {
    const cfg = def.viewLayout ?? {};
    this.director = new LayoutPlayer();
    group.classList.add("moving-board");
    group.classList.toggle("flat-board", !!cfg.flat);
    // The same root paints shared objects, headings and the stage footer.
    const root = nested
      ? new Scene(subdeck(this.deck, sid), group)
      : this.scene;
    root.stage.style.display = "";
    this.panes.push({ scene: root, id: "", sid, scale: 1, left: 0, top: 0 });
    for (const v of views) {
      const sub = subdeck(this.deck, v.sceneId);
      const cell = create(group, "compare-cell");
      cell.dataset.view = v.id;
      styleColumn(cell, sub.plan.document.meta["x-background"], v.accent);
      const bar = create(cell, "compare-head"),
        name = create(bar, "compare-name"),
        caption = create(bar, "compare-state");
      name.textContent =
        v.title || sceneDef(this.deck.plan, v.sceneId).title || v.id;
      caption.hidden = cfg.showStage === false;
      const holder = create(cell, "compare-canvas");
      const scene = new Scene(sub, holder);
      const missing = create(cell, "compare-gap");
      missing.hidden = true;
      missing.textContent = this.t("noStage");
      const line = create(cell, "summary-line");
      line.textContent =
        v.summary || sceneDef(this.deck.plan, v.sceneId).description || "";
      this.panes.push({
        scene,
        id: v.id,
        sid: v.sceneId,
        scale: 1,
        left: 0,
        top: 0,
        caption,
        name,
        missing,
        dynamic: { cell, holder, bar, line, def: v },
      });
    }
  }
  private place(layout: Layout, def: Obj, loc: Exploration["local"]) {
    const cfg = def.viewLayout ?? {};
    const size = Math.min(this.deck.width / 1280, this.deck.height / 720);
    for (const pane of this.panes) {
      if (!pane.dynamic) continue;
      const { cell, holder, bar, line, def: v } = pane.dynamic;
      const cellBox = layout.get(pane.id);
      const hide = !cellBox || cellBox.opacity <= 0.0001;
      cell.hidden = hide;
      pane.dynamic.hide = hide;
      if (hide || !cellBox) continue;
      const { x, y, w, h, opacity, priority, summary } = cellBox;
      const head = Math.max(0, Math.min(h * 0.27, cfg.head ?? 42 * size));
      const side = w * 0.24 * summary;
      const f = Math.max(11 * size, Math.min(20 * size, head * 0.48, w / 14));
      Object.assign(cell.style, {
        width: pixels(w),
        height: pixels(h),
        transform: "translate(" + pixels(x) + "," + pixels(y) + ")",
        fontSize: pixels(f),
        opacity: String(opacity),
        zIndex: String(priority),
        pointerEvents: opacity < 0.3 ? "none" : "auto",
      });
      const small = w < 342 * size || h < 193 * size;
      cell.classList.toggle("compact-view", small);
      // A zero-height heading means the author has drawn a label inside
      // the scene. Keep a transparent hit area for comparison shortcuts.
      const custom = head === 0 && !summary;
      bar.classList.toggle("custom-head", custom);
      Object.assign(bar.style, {
        height: custom
          ? pixels(Math.min(h * 0.24, 46 * size))
          : pixels(head + (h - head) * summary),
        width: pixels(w - (w - w * 0.24) * summary),
      });
      if (pane.caption) {
        // During expansion reserve the narrow header for the pane's identity.
        // Use the interpolated geometry, without measuring the DOM each frame.
        const room = ease5(clamp((w / f - 25) / 4));
        pane.caption.hidden =
          cfg.showStage === false || summary > 0.15 || small || room === 0;
        pane.caption.style.opacity = String(room);
      }
      if (pane.missing) pane.missing.style.top = pixels(head * (1 - summary));
      line.hidden = !summary;
      if (summary)
        Object.assign(line.style, {
          opacity: String(summary),
          left: pixels(w * 0.56),
          width: pixels(w * 0.42),
        });
      const sub = pane.scene.deck;
      // At grid scale show the authored figure, not a miniature of every
      // paragraph on its slide. Reveal the surrounding text continuously as
      // the speaker expands this pane and leave the local clock untouched.
      const wide =
        v.adaptive && v.region && !summary
          ? ease5(
              clamp(
                (Math.min(w / this.deck.width, h / this.deck.height) - 0.52) /
                  0.23,
              ),
            )
          : 0;
      const source = v.region;
      const clip = (pane.clip =
        wide === 1
          ? undefined
          : !wide
            ? source
            : {
                x: mix(source.x, 0, wide),
                y: mix(source.y, 0, wide),
                w: mix(source.w, sub.width, wide),
                h: mix(source.h, sub.height, wide),
              });
      const region = clip ?? { x: 0, y: 0, w: sub.width, h: sub.height };
      const roomH = h - head * (1 - summary),
        roomW = w * (1 - 0.69 * summary);
      const k = (pane.scale = Math.min(roomW / region.w, roomH / region.h));
      const ox = side + (roomW - region.w * k) * 0.5,
        oy = head * (1 - summary) + (roomH - region.h * k) * 0.5;
      Object.assign(holder.style, {
        left: pixels(ox),
        top: pixels(oy),
        width: pixels(region.w * k),
        height: pixels(region.h * k),
      });
      const viewport = loc.columns[pane.id]?.viewport,
        z = viewport?.zoom ?? 1;
      const dx =
        ((0.5 - (viewport?.center[0] ?? 0.5) * z) * region.w - region.x * z) *
        k;
      const dy =
        ((0.5 - (viewport?.center[1] ?? 0.5) * z) * region.h - region.y * z) *
        k;
      pane.scene.stage.style.transform =
        "translate(" + pixels(dx) + "," + pixels(dy) + ") scale(" + k * z + ")";
      pane.left = x + ox + dx;
      pane.top = y + oy + dy;
      const active = this.painted.find((item) => item.id === pane.id);
      if (active)
        Object.assign(active, {
          scale: k * z,
          left: pane.left,
          top: pane.top,
          clip,
        });
    }
  }
  draw(index: number, ms: number, x?: Exploration, options: DrawOptions = {}) {
    const plan = this.deck.plan;
    let local = x?.local;
    const sid =
      local?.sceneId ??
      plan.stops?.[index]?.sceneId ??
      plan.document.meta["x-sceneId"] ??
      "";
    const info = sceneDef(plan, sid),
      views = local ? rows(info) : [];
    const solo = local?.soloClock;
    const hostMs = solo?.parent.positionMs ?? ms;
    if (local?.followMs) local = atStageTime(plan, info, local, hostMs);
    this.split(x, views, sid);
    this.painted = [];
    this.issues = [];
    if (this.director && local && this.group) {
      const page = this.panes[0].scene.deck;
      const frame = page.sample(
        localTimeline(plan, x) ? local.step : index,
        hostMs,
      );
      const layout = resolveLayout(
        info,
        local,
        frame.layout,
        this.deck.width,
        this.deck.height,
      );
      this.group.dataset.mode = local.override
        ? local.mode
        : (frame.layout?.a.layout ?? info.viewLayout?.layout ?? local.mode);
      this.director.update(
        layout,
        local,
        options.interactive &&
          !options.flat &&
          !matchMedia("(prefers-reduced-motion: reduce)").matches
          ? (info.viewLayout?.durationMs ?? 340)
          : 0,
        (rects) => this.place(rects, info, local!),
      );
    }
    const stage = stages(info).find((s) => s.id === local?.stageId);
    for (const pane of this.panes) {
      const { scene, id, caption, missing } = pane,
        deck = scene.deck;
      const col: Column | undefined = id ? get(local?.columns, id) : undefined;
      if (!id) pane.sid = sid;
      const current = col ?? local;
      const step = col?.step ?? (localTimeline(plan, x) ? local!.step : index);
      if (missing && caption && col) {
        if (
          pane.name &&
          options.interactive &&
          local?.mode !== "single" &&
          !pane.name.hasAttribute("role")
        ) {
          pane.name.tabIndex = 0;
          pane.name.setAttribute("role", "button");
          pane.name.title =
            this.t("compare_single") +
            " · " +
            pane.name.textContent +
            " · " +
            this.t("pairHint");
        }
        const chapter = pane.dynamic?.def?.adaptive
          ? deck.plan.document.steps[step - 1]?.title ||
            Object.values(deck.states[0].S.elements).find(
              (o) => o["x-role"] === "Title",
            )?.content ||
            ""
          : "";
        const text = col.missing
          ? (stage?.title ?? "")
          : chapter
            ? String(chapter).replace(/<[^>]*>/g, "")
            : (stage?.title ? stage.title + " · " : "") +
              step +
              " / " +
              deck.plan.steps.length;
        if (caption.textContent !== text) caption.textContent = text;
        missing.hidden = !col.missing;
        scene.stage.style.display = col.missing ? "none" : "";
        if (col.missing) continue;
      }
      if (col && pane.id && !pane.dynamic) {
        const v = col.viewport,
          z = v?.zoom ?? 1,
          k = pane.scale;
        const r = pane.clip ?? { x: 0, y: 0, w: deck.width, h: deck.height };
        const x = ((0.5 - (v?.center[0] ?? 0.5) * z) * r.w - r.x * z) * k;
        const y = ((0.5 - (v?.center[1] ?? 0.5) * z) * r.h - r.y * z) * k;
        scene.stage.style.transition =
          z === 1 &&
          !options.flat &&
          options.interactive &&
          !matchMedia("(prefers-reduced-motion: reduce)").matches
            ? "transform 180ms ease-out"
            : "none";
        scene.stage.style.transform =
          "translate(" + x + "px," + y + "px) scale(" + k * z + ")";
      }
      if (pane.dynamic?.hide && !options.interactive) continue;
      const time = solo && id === solo.viewId ? ms : (col?.ms ?? hostMs);
      let frame: Frame = deck.sample(step, time);
      if (x && current)
        frame = liveFrame(
          plan,
          frame,
          current,
          x,
          this.issues,
          deck.width,
          deck.height,
        );
      if (options.camera)
        frame.state = {
          ...frame.state,
          camera: { ...frame.state.camera, ...options.camera },
        };
      frame.quality = options.quality;
      frame.continuous = options.continuous;
      frame.parallax = options.parallax;
      frame.viewportScale = pane.scale;
      scene.flat = !!options.flat;
      scene.draw(frame, step);
      if (pane.summary && col && x) {
        // Keep the accompanying text at a readable stop while the illustration
        // interpolates. Sampling two simultaneous fades leaves a blank card.
        const target = bindState(
          plan,
          deck.states[step].S,
          col,
          x.shared,
          [],
          deck.width,
          deck.height,
        );
        pane.summary.update(scene, target, step, col.layers);
      }
      const def = sceneDef(plan, pane.sid);
      const stepId =
        deck.plan.stops?.[step]?.stepId ??
        deck.plan.document.steps[step - 1]?.id ??
        "";
      const events = eventsAt(def, stepId);
      this.painted.push({ ...pane, state: frame.state, step, events });
      if (!x || !local) continue;
      const marks = new Set(
        local.highlights
          .filter((p) => p.sceneId === pane.sid)
          .map((p) => p.elementId),
      );
      const links: Obj[] = plan.document.meta["x-links"] ?? [];
      if (
        !events.length &&
        !marks.size &&
        !views.length &&
        !links.length &&
        !scene.stage.hasAttribute("data-events")
      )
        continue;
      const actions = new Set(
        events
          .filter((e) => !["enter", "stop"].includes(e.on.type))
          .map((e) => e.on?.elementId),
      );
      const whole =
        options.interactive &&
        events.some(
          (e) =>
            !e.on?.elementId &&
            ["activate", "click", "hover"].includes(e.on?.type),
        );
      if (whole) {
        if (!scene.stage.hasAttribute("data-activate")) {
          scene.stage.dataset.activate = "";
          scene.stage.tabIndex = 0;
          scene.stage.setAttribute("role", "button");
          scene.stage.setAttribute(
            "aria-label",
            def.title || this.t("slideExplore"),
          );
        }
      } else if (scene.stage.hasAttribute("data-activate")) {
        scene.stage.removeAttribute("data-activate");
        scene.stage.removeAttribute("role");
        scene.stage.removeAttribute("aria-label");
        scene.stage.removeAttribute("tabindex");
      }
      if (!scene.stage.hasAttribute("data-events"))
        scene.stage.dataset.events = "";
      for (const [key, node] of scene.nodes) {
        const r = pane.clip;
        const box = r && scene.geo.get(key)?.box;
        const clipped =
          r &&
          box &&
          (box[0] + box[2] <= r.x ||
            box[1] + box[3] <= r.y ||
            box[0] >= r.x + r.w ||
            box[1] >= r.y + r.h);
        const active =
          options.interactive &&
          !clipped &&
          node.style.display !== "none" &&
          node.style.pointerEvents !== "none" &&
          (views.length > 0 ||
            actions.has(key) ||
            events.some((e) => e.on.type === "selection" && !e.on.elementId) ||
            links.some((link) =>
              (link.members ?? []).some(
                (v: Obj) => v.sceneId === pane.sid && v.elementId === key,
              ),
            ));
        if (active) {
          if (!node.hasAttribute("role")) {
            node.setAttribute("role", "button");
            node.tabIndex = 0;
          }
          if (!node.hasAttribute("aria-label")) {
            const item = frame.state.elements[key];
            node.setAttribute(
              "aria-label",
              item["x-name"] || item["x-alt"] || node.textContent || key,
            );
          }
        } else if (node.hasAttribute("role")) {
          node.removeAttribute("tabindex");
          node.removeAttribute("role");
          node.removeAttribute("aria-label");
        }
        node.classList.toggle("linked-mark", marks.has(key));
      }
    }
    return this.painted;
  }
  still(index: number, options: Obj = {}) {
    const ms = options.position_ms ?? duration(this.deck.plan, index);
    const snapshot = replay(this.deck, index, ms, options);
    return this.draw(
      snapshot?.explore.index ?? index,
      snapshot?.positionMs ?? ms,
      snapshot?.explore,
      {
        camera: cameraOverride(
          this.deck,
          index,
          options,
          snapshot?.explore.local.sceneId,
        ),
      },
    );
  }
}

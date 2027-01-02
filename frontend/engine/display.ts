import { pixelBudget } from "./frameBuffers";
import {
  subdeck,
  Deck,
  type Packet,
  type View,
  localTimeline,
  sceneDef,
  rows,
  duration,
  type Exploration,
} from "./browser";
export { subdeck } from "./browser";
import type { Obj, State } from "./plan";
import { Scene, renderWithText } from "./scene";
import { clamp, ease5 } from "./motion/types";
import { translate } from "../i18n";
import { ColumnText, styleColumn } from "./column";
import "./display.css";

export type Pane = {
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
export type Painted = Pane & {
  state: State;
  step: number;
  events: Obj[];
  matches: Obj[];
};
export type DrawOptions = {
  contentOnly?: boolean;
  outputScale?: number;
  camera?: Obj;
  named_view?: string;
  preview?: boolean;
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
export class Display {
  variables?: Obj;
  private moving = false;
  private previous?: Packet;
  private lastLayout?: Obj;
  private selection = "";
  private transition?: { start: number; duration: number; from: Obj };
  private refresh = 0;
  private pending?: number;
  private cancelPrepare() {
    if (this.pending !== undefined) {
      cancelIdleCallback(this.pending);
      this.pending = undefined;
    }
  }
  private details: Obj = Object.create(null);
  metrics = { evaluate: 0, paint: 0, commit: 0, bytes: 0 };
  private key?: string;
  private group?: HTMLElement;
  private panes: Pane[] = [];
  // The list of drawn scenes omits gaps. Office also needs visible gap
  // cells so an unmapped stage cannot shift the remaining columns.
  get comparisonCells(): readonly Pane[] {
    return this.panes;
  }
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
    this.cancelPrepare();
    this.previous = undefined;
    cancelAnimationFrame(this.refresh);
    this.refresh = 0;
    this.moving = false;
    this.transition = this.lastLayout = undefined;
    this.selection = "";
    this.details = Object.create(null);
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
    if (this.moving) {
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
  private split(
    x: Exploration | undefined,
    views: Obj[],
    sid: string,
    packet: Packet,
  ) {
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
    if (nested || views.length) root.releaseBuffers();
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
    const size = Math.min(deck.width / 1280, deck.height / 720);
    group.dataset.mode = loc?.mode;
    group.classList.add("compare-board");
    if (views.every((v) => v.adaptive && v.region))
      group.classList.add("adaptive-board");
    for (const [i, id] of active.entries()) {
      const v = views.find((item) => item.id === id);
      if (!v) continue;
      const sub = subdeck(deck, v.sceneId);
      const view = packet.panes?.find((p) => p.id === id);
      if (!view) continue;
      const [left, top, width, height] = view.box,
        head = view.head;
      const cell = create(group, "compare-cell");
      if (v.adaptive && v.region)
        styleColumn(cell, sub.plan.document.meta["x-background"], v.accent);
      cell.dataset.view = id;
      Object.assign(cell.style, {
        left: pixels(left),
        top: pixels(top),
        width: pixels(width),
        height: pixels(height),
        fontSize: pixels(Math.max(14, Math.min(20, width / size / 20)) * size),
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
      const narrow = !!view.narrow;
      cell.classList.toggle("wide-summary", narrow && height <= width * 1.25);
      const [cx, cy, cw, ch] = view.clip;
      const [xPos, yPos, k] = view.pose;
      Object.assign(holder.style, {
        left: pixels(cx - left),
        top: pixels(cy - top),
        width: pixels(cw),
        height: pixels(ch),
      });
      const scene = new Scene(sub, holder);
      const summary = narrow
        ? new ColumnText(cell, head, cy - top, cy - top + ch)
        : undefined;
      const missing = create(cell, "compare-gap");
      missing.style.top = pixels(head);
      missing.hidden = true;
      missing.textContent = this.t("noStage");
      const clip = v.adaptive && !narrow ? undefined : v.region;
      this.panes.push({
        scene,
        id,
        sid: v.sceneId,
        scale: k,
        left: xPos,
        top: yPos,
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
    this.moving = true;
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
  private place(packet: Packet, def: Obj) {
    const cfg = def.viewLayout ?? {};
    const size = Math.min(this.deck.width / 1280, this.deck.height / 720);
    for (const pane of this.panes) {
      if (!pane.dynamic) continue;
      const { cell, holder, bar, line, def: v } = pane.dynamic;
      const view = packet.panes?.find((p) => p.id === pane.id);
      const hide = !view || view.opacity <= 0.0001;
      cell.hidden = hide;
      pane.dynamic.hide = hide;
      if (!view || hide) continue;
      const {
        box: [x, y, w, h],
        opacity,
        priority,
        summary,
        head,
        fontSize: f,
      } = view;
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
      const [cx, cy, cw, ch] = view.clip;
      Object.assign(holder.style, {
        left: pixels(cx - x),
        top: pixels(cy - y),
        width: pixels(cw),
        height: pixels(ch),
      });
    }
  }

  // CSS only places the rectangles emitted by the core. A UI layout
  // transition may continue while the presentation clock is stationary.
  draw(index: number, ms: number, x?: Exploration, options: DrawOptions = {}) {
    const plan = this.deck.plan,
      local = x?.local;
    const sid =
      local?.sceneId ??
      plan.stops?.[index]?.sceneId ??
      plan.document.meta["x-sceneId"] ??
      "";
    const info = sceneDef(plan, sid),
      views = local ? rows(info) : [];
    const selected = local?.override
      ? [local.mode, ...local.active].join("/")
      : "";
    const now = performance.now();
    if (this.refresh) cancelAnimationFrame(this.refresh);
    this.refresh = 0;
    const durationMs =
      options.interactive &&
      !options.flat &&
      !matchMedia("(prefers-reduced-motion: reduce)").matches
        ? (info.viewLayout?.durationMs ?? 340)
        : 0;
    if (!durationMs) this.transition = undefined;
    if (
      this.moving &&
      this.lastLayout &&
      this.key === "dynamic/" + sid &&
      selected !== this.selection &&
      durationMs > 0
    ) {
      this.transition = {
        start: now,
        duration: durationMs,
        from: this.lastLayout,
      };
    }
    const fx = this.transition;
    const progress = fx ? clamp((now - fx.start) / fx.duration) : 1;
    const submit = (sheet?: number) =>
      renderWithText(
        this.deck,
        index,
        ms,
        {
          ...options,
          explore: x,
          viewportScale: options.outputScale,
          previousLayout: progress < 1 ? fx?.from : undefined,
          layoutProgress: progress,
          detailLevels: options.continuous ? this.details : undefined,
        },
        options.continuous ? (this.previous ?? null) : undefined,
        sheet,
      );
    const canRetain =
      options.interactive &&
      !options.flat &&
      options.outputScale &&
      !views.length &&
      !localTimeline(plan, x) &&
      !this.scene.capture &&
      !fx;
    let packet = submit(canRetain ? this.scene.sheets.id : undefined);
    const vectorStart = performance.now();
    if (
      packet.sheet &&
      !this.scene.sheets.draw(
        packet.sheet,
        options.outputScale!,
        pixelBudget(options.outputScale!, this.deck.width, this.deck.height),
      )
    )
      packet = submit();
    const vectorCost = packet.sheet ? performance.now() - vectorStart : 0;
    this.variables = packet.variables;
    this.split(x, views, sid, packet);
    this.cancelPrepare();
    if (
      canRetain &&
      !options.continuous &&
      plan.steps[index]?.transition &&
      typeof requestIdleCallback === "function"
    ) {
      const receipt = packet.sheet?.id ?? 0;
      this.pending = requestIdleCallback(() => {
        this.pending = undefined;
        if (
          this.scene.stage.isConnected &&
          !document.hidden &&
          this.scene.sheets.id === receipt
        ) {
          this.deck.prepare(index, receipt);
        }
      });
    }
    this.previous = options.continuous ? packet : undefined;
    this.selection = selected;
    this.painted = [];
    this.issues = packet.issues ?? [];
    this.details = Object.create(null);
    if (this.moving && this.group && local) {
      this.group.dataset.mode = local.override
        ? local.mode
        : packet.mode || info.viewLayout?.layout || local.mode;
      this.lastLayout = packet.layout;
      this.place(packet, info);
      if (progress < 1)
        this.refresh = requestAnimationFrame(() =>
          this.draw(index, ms, x, options),
        );
      else this.transition = undefined;
    }
    const outputScale = options.outputScale;
    const pixels = outputScale
      ? pixelBudget(outputScale, this.deck.width, this.deck.height) /
        Math.max(1, this.panes.length)
      : 0;
    const metrics = (this.metrics = {
      evaluate: outputScale ? performance.now() - now - vectorCost : 0,
      paint: vectorCost,
      commit: 0,
      bytes: 0,
    });
    for (const pane of this.panes) {
      const { scene, id, caption, missing } = pane,
        deck = scene.deck;
      const view = id ? packet.panes?.find((p) => p.id === id) : undefined;
      const col = id ? local?.columns[id] : undefined;
      if (!id) pane.sid = sid;
      if (id && !view) {
        scene.releaseBuffers();
        continue;
      }
      const data = id ? view?.packet : packet;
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
        const text = (view?.caption ?? "").replace(/<[^>]*>/g, "");
        if (caption.textContent !== text) caption.textContent = text;
        missing.hidden = !view?.missing;
        scene.stage.style.display = view?.missing ? "none" : "";
      }
      if (!data) {
        scene.releaseBuffers();
        continue;
      }
      if (view) {
        const [px, py, k] = view.pose,
          [cx, cy, cw, ch] = view.clip;
        pane.left = px;
        pane.top = py;
        pane.scale = k;
        pane.clip = {
          x: (cx - px) / k,
          y: (cy - py) / k,
          w: cw / k,
          h: ch / k,
        };
        scene.stage.style.transition =
          !pane.dynamic && (col?.viewport?.zoom ?? 1) === 1 && durationMs
            ? "transform 180ms ease-out"
            : "none";
        scene.stage.style.transform =
          "translate(" + (px - cx) + "px," + (py - cy) + "px) scale(" + k + ")";
      }
      const step = data.step;
      const started = outputScale ? performance.now() : 0;
      const frame = deck.unpack(data);
      frame.continuous = options.continuous;
      frame.viewportScale = pane.scale;
      scene.flat = !!options.flat;
      for (const n of data.nodes)
        if (n.detail)
          (this.details[data.scene] ??= Object.create(null))[n.id] = n.detail;
      if (!views.length && scene !== this.scene) {
        scene.capture = this.scene.capture;
      }
      const { evaluated, commit } = scene.draw(
        frame,
        step,
        outputScale
          ? {
              scale: outputScale * pane.scale,
              pixels,
            }
          : undefined,
      );
      if (outputScale) {
        metrics.evaluate += evaluated - started;
        metrics.paint += performance.now() - evaluated - commit;
        metrics.commit += commit;
        metrics.bytes +=
          4 * Number(scene.stage.dataset.layerPixels ?? 0) +
          Number(scene.stage.dataset.effectBytes ?? 0);
      }
      if (pane.summary && view)
        pane.summary.update(scene, view.roles ?? [], step);
      const def = sceneDef(plan, pane.sid);
      const events = data.events ?? [];
      this.painted.push({
        ...pane,
        state: frame.state,
        step,
        events,
        matches: data.matches ?? [],
      });
      if (!x || !local) continue;
      const handles = new Map<string, Obj>();
      for (const c of def.controls ?? []) {
        if (c.kind === "handle" && c.elementId) handles.set(c.elementId, c);
      }
      const marks = new Set(
        local.highlights
          .filter((p) => p.sceneId === pane.sid)
          .map((p) => p.elementId),
      );
      const links: Obj[] = plan.document.meta["x-links"] ?? [];
      if (
        !events.length &&
        !handles.size &&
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
        const handle = handles.get(key);
        const active =
          options.interactive &&
          !clipped &&
          node.style.display !== "none" &&
          node.style.pointerEvents !== "none" &&
          (views.length > 0 ||
            !!handle ||
            actions.has(key) ||
            events.some((e) => e.on.type === "selection" && !e.on.elementId) ||
            links.some((link) =>
              (link.members ?? []).some(
                (v: Obj) => v.sceneId === pane.sid && v.elementId === key,
              ),
            ));
        if ((!handle || !active) && node.hasAttribute("data-handle")) {
          for (const attr of [
            "data-handle",
            "role",
            "aria-valuemin",
            "aria-valuemax",
            "aria-valuenow",
            "aria-orientation",
            "aria-label",
            "tabindex",
          ])
            node.removeAttribute(attr);
        }
        if (active && handle) {
          node.tabIndex = 0;
          node.setAttribute("role", "slider");
          node.dataset.handle = handle.id;
          node.setAttribute("aria-label", handle.label);
          node.setAttribute(
            "aria-orientation",
            ["up", "down"].includes(handle.axis) ? "vertical" : "horizontal",
          );
          node.setAttribute("aria-valuemin", String(handle.min ?? 0));
          node.setAttribute("aria-valuemax", String(handle.max ?? 100));
          const pose = pane.id ? local.columns[pane.id] : local;
          node.setAttribute(
            "aria-valuenow",
            String(
              data.variables?.[handle.variableId] ??
                pose?.vars[handle.variableId] ??
                x.shared[handle.variableId] ??
                handle.min ??
                0,
            ),
          );
        } else if (active) {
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
    const snapshot = this.deck.replay(index, ms, options);
    return this.draw(
      snapshot?.explore.index ?? index,
      snapshot?.positionMs ?? ms,
      snapshot?.explore,
      {
        contentOnly: options.contentOnly,
        interactive: options.visual === true,
        named_view: options.named_view,
        camera: options.camera,
      },
    );
  }
}

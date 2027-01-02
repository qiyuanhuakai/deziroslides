import { BrowserLayers } from "./composites";
import { shapeD } from "./shapeGeometry";
import { SheetLayers } from "./sheet";
import { DenseLayers } from "./denseLayers";
import { Effects } from "./motion/effects";
import { MotionPainter } from "./motion/paint";
import type { FrameIR } from "./frameIR";
import type { Obj } from "./plan";
import { Deck, type BrowserFrame, type Packet, type Paint } from "./browser";
import type { Point } from "./plan";
import { textRange } from "./content";
import { matrix, capture, projection, type Projection } from "./paintPacket";
import { localFields } from "./timeFields";
import { ensureFonts, mediaKey, renderMedia } from "./media";
import "./scene.css";
let shapePaintID = 0;
const svg = <K extends keyof SVGElementTagNameMap>(tag: K) =>
  document.createElementNS("http://www.w3.org/2000/svg", tag);
const attr = (e: Element, k: string, v: string | number) => {
  const x = String(v);
  if (e.getAttribute(k) !== x) e.setAttribute(k, x);
};
const px = (n: number) => n + "px";
export function contentSize(node: HTMLElement) {
  const face = node.firstElementChild as HTMLElement;
  const css = getComputedStyle(node);
  const padX = parseFloat(css.paddingLeft) + parseFloat(css.paddingRight),
    padY = parseFloat(css.paddingTop) + parseFloat(css.paddingBottom);
  return {
    width:
      Math.max(face.scrollWidth, face.offsetWidth) +
      padX +
      node.offsetWidth -
      node.clientWidth,
    height:
      Math.max(face.scrollHeight, face.offsetHeight) +
      padY +
      node.offsetHeight -
      node.clientHeight,
  };
}
// Only an explicit author opt-in can change the displayed size.
// Absolute sizes in rich spans must shrink with the outer font. Keep the
// authored size on the DOM node's lifetime, never a reference to the slide.
const inlineSizes = new WeakMap<HTMLElement, number>();
function fitContent(node: HTMLElement, maximum: number, reset = false) {
  const spans: [HTMLElement, number][] = [];
  for (const item of node.querySelectorAll<HTMLElement>(".face [style]")) {
    if (!item.style?.fontSize?.endsWith("px")) continue;
    const size =
      inlineSizes.get(item) ?? Number.parseFloat(item.style.fontSize);
    if (!Number.isFinite(size)) continue;
    inlineSizes.set(item, size);
    spans.push([item, size]);
  }
  const setSize = (v: number) => {
    node.style.fontSize = px(v);
    for (const [item, size] of spans)
      item.style.fontSize = px((size * v) / maximum);
  };
  setSize(maximum);
  if (reset) return;
  if (!node.isConnected || !node.offsetWidth || !node.offsetHeight) return;
  const fits = () => {
    const v = contentSize(node);
    return v.width <= node.offsetWidth + 1 && v.height <= node.offsetHeight + 1;
  };
  if (fits()) return;
  let low = Math.min(Number(node.dataset.minFit) || maximum * 0.25, maximum),
    high = maximum;
  for (let i = 0; i < 10 && high - low > 0.05; i++) {
    const mid = (low + high) / 2;
    setSize(mid);
    if (fits()) low = mid;
    else high = mid;
  }
  setSize(low);
}
// Keep authored CSS stacks and generic families, but quote a single installed
// face so names with punctuation, leading digits or spaces resolve reliably.
export function fontStack(family?: unknown) {
  const name = (typeof family === "string" && family.trim()) || "Segoe UI";
  const head =
    /[,"']/.test(name[0]) ||
    name.includes(",") ||
    /^(serif|sans-serif|monospace|system-ui|cursive|fantasy|math|emoji|ui-(sans-serif|serif|monospace|rounded))$/i.test(
      name,
    )
      ? name
      : JSON.stringify(name);
  return head + ', "Microsoft YaHei UI", system-ui, sans-serif';
}
const color = (v: unknown, def: string) =>
  typeof v === "string" && CSS.supports("color", v) && !v.includes("(" + "--")
    ? v
    : def;
const radius = (o: Obj) =>
  o.shape === "ellipse"
    ? "50%"
    : o.shape === "pill"
      ? "999px"
      : px(o.style?.radius ?? (o.type === "text" ? 0 : 14));
export class Scene {
  private layers = new BrowserLayers();
  private effects = new Effects(this);
  private dense = new DenseLayers(this);
  readonly sheets = new SheetLayers(this);
  releaseBuffers() {
    this.sheets.dispose();
    this.dense.destroy();
    this.effects.destroy();
  }
  private painter = new MotionPainter(this);
  readonly stage = document.createElement("div");
  readonly nodes = new Map<string, HTMLElement>();
  readonly lines = new Map<string, SVGGElement>();
  private paintKeys = new WeakMap<HTMLElement, string>();
  private contents = new WeakMap<HTMLElement, string>();
  // Fast path for immutable plain shapes in acknowledged frame deltas.
  // Effects restore the previous base style before this map is consulted.
  private shapes = new WeakMap<
    HTMLElement,
    { element: Obj; paint: Paint; shadows: boolean }
  >();
  private sceneKey = "";
  private clock?: ReturnType<typeof setTimeout>;
  private clockMS = 0;
  private fields: (() => void)[] = [];
  private syncClock(ms: number) {
    if (ms === this.clockMS) return;
    clearTimeout(this.clock);
    this.clockMS = ms;
    if (!ms) return;
    const tick = () => {
      if (!this.stage.isConnected) {
        this.clockMS = 0;
        return;
      }
      for (const update of this.fields) update();
      this.clock = setTimeout(tick, ms - (Date.now() % ms) + 12);
    };
    this.clock = setTimeout(tick, ms - (Date.now() % ms) + 12);
  }
  capture?: (frame: FrameIR) => void;
  geo = new Map<string, Projection>();
  constructor(
    readonly deck: Deck,
    host: HTMLElement,
    public flat = false,
  ) {
    void ensureFonts(deck.plan.document.meta)
      .then(() => document.fonts.ready)
      .then(() => {
        if (!this.stage.isConnected) return;
        for (const node of this.nodes.values())
          if (node.dataset.fit) fitContent(node, Number(node.dataset.fit));
      });
    this.stage.className = "stage";
    this.stage.style.backgroundColor = color(
      deck.plan.document.meta["x-background"],
      "#fff",
    );
    this.stage.style.width = px(deck.width);
    this.stage.style.height = px(deck.height);
    host.append(this.stage);
  }
  destroy() {
    this.syncClock(0);
    this.fields.length = 0;
    this.releaseBuffers();
    this.painter.clear();
    this.stage.remove();
  }
  show(i: number, ms?: number) {
    const packet = renderWithText(
      this.deck,
      i,
      ms ?? this.deck.plan.steps[i - 1]?.durationMs ?? 0,
      { flat: this.flat },
    );
    this.draw(this.deck.unpack(packet), i);
  }
  draw(
    frame: BrowserFrame,
    i: number,
    playback?: { scale: number; pixels: number },
  ) {
    this.painter.clear();
    this.fields.length = 0;
    let resolution = 0;
    const { elements, order } = frame.state;
    const { scene: sid, background, quality = 0, settings = {} } = frame.packet;
    const shadows = quality < 2 && settings.shadows !== false;
    if (sid !== this.sceneKey) this.dense.resetPaths();
    this.sceneKey = sid;
    this.stage.style.backgroundColor = color(background, "#fff");
    for (const [id, node] of this.nodes)
      if (
        !Object.hasOwn(elements, id) ||
        ["edge", "group"].includes(elements[id].type)
      ) {
        node.remove();
        this.nodes.delete(id);
      }
    for (const [id, node] of this.lines)
      if (!Object.hasOwn(elements, id) || elements[id].type !== "edge") {
        node.ownerSVGElement?.remove();
        this.lines.delete(id);
      }
    const geo = this.geo;
    geo.clear();
    for (const n of frame.packet.nodes)
      if (n.corners) geo.set(n.id, projection(n));
    const evaluated = playback ? performance.now() : 0;
    this.capture?.(capture(frame, this.deck.width, this.deck.height));
    for (const id of order) {
      const o = elements[id],
        style = o.style ?? {},
        paint = frame.paint.get(id);
      if (o.type === "group") continue;
      if (o.type === "edge") {
        let g = this.lines.get(id);
        if (!g) {
          g = svg("g");
          g.append(svg("path"), svg("path"), svg("text"), svg("path"));
          g.dataset.id = id;
          // Each connector participates in the same stacking order as atoms.
          // Keeping all paths in one SVG would put them above every label.
          const layer = svg("svg");
          layer.classList.add("wires");
          layer.append(g);
          this.stage.append(layer);
          this.lines.set(id, g);
        }
        const link = paint?.wire;
        g.style.display = link ? "" : "none";
        if (!link) continue;
        g.ownerSVGElement!.style.zIndex = String(paint.z);
        const { alpha, width: sw } = link,
          [x, y, c, d, u, v, r] = link.path;
        g.style.opacity = String(alpha);
        const [path, tip, label, tail] = g.children;
        const route = link.route;
        const stroke = color(style.color ?? style.stroke, "#6981ab");
        attr(
          path,
          "d",
          route
            ? "M" + [x, y] + " L" + route[0] + " L" + route[1] + " L" + [u, v]
            : "M" + x + " " + y + " Q" + c + " " + d + " " + u + " " + v,
        );
        attr(path, "stroke", stroke);
        attr(path, "stroke-width", sw);
        attr(path, "stroke-linecap", "round");
        attr(path, "fill", "none");
        attr(path, "pathLength", 1);
        attr(path, "stroke-dasharray", link.draw + " 1");
        attr(tip, "d", "M6 0L-8 -6L-6 0L-8 6Z");
        attr(
          tip,
          "transform",
          "translate(" + u + " " + v + ") rotate(" + (r * 180) / Math.PI + ")",
        );
        attr(tip, "fill", stroke);
        attr(tip, "display", !link.arrow ? "none" : "inline");
        attr(tip, "opacity", Math.max(0, 10 * link.draw - 9));
        attr(tail, "display", link.arrowStart == null ? "none" : "inline");
        if (link.arrowStart != null) {
          attr(tail, "d", "M6 0L-8 -6L-6 0L-8 6Z");
          attr(
            tail,
            "transform",
            "translate(" +
              x +
              " " +
              y +
              ") rotate(" +
              (link.arrowStart * 180) / Math.PI +
              ")",
          );
          attr(tail, "fill", stroke);
          attr(tail, "opacity", Math.min(1, 10 * link.draw));
        }
        if (label.textContent !== (o.label || ""))
          label.textContent = o.label || "";
        if (o.label) {
          attr(label, "x", route ? c : (x + 2 * c + u) / 4);
          attr(label, "y", (route ? d : (y + 2 * d + v) / 4) - 12);
          attr(label, "fill", stroke);
          attr(label, "font-size", style.fontSize ?? 19);
          attr(label, "font-family", fontStack(style.fontFamily));
        }
        continue;
      }
      let node = this.nodes.get(id);
      if (!node) {
        node = document.createElement("div");
        node.className = "atom";
        node.dataset.id = id;
        const inner = document.createElement("div");
        inner.className = "face";
        node.append(inner);
        this.nodes.set(id, node);
        this.stage.append(node);
      }
      const p = geo.get(id);
      if (!p || p.alpha <= 0 || !paint) {
        this.shapes.delete(node);
        if (node.style.display !== "none") node.style.display = "none";
        continue;
      }
      const plain =
        frame.continuous &&
        o.type === "shape" &&
        !o["x-kind"] &&
        !o["x-timeFields"] &&
        !o["x-assetId"] &&
        !o["x-appearance"] &&
        !o.content &&
        !o.text &&
        !o.backContent &&
        !paint.text &&
        !paint.chart &&
        !paint.outline;
      const prior = this.shapes.get(node);
      if (plain && prior && shadows === prior.shadows) {
        const prev = prior.paint,
          el = prior.element;
        // Numeric updates preserve the style reference. Position, scale and
        // rotation are already represented by the projected CSS matrix.
        if (
          (el === o ||
            (el.style === o.style &&
              el.w === o.w &&
              el.h === o.h &&
              el.shape === o.shape &&
              el["x-master"] === o["x-master"])) &&
          prev.back === paint.back &&
          prev.flipY === paint.flipY &&
          prev.detail === paint.detail &&
          prev.blur === paint.blur
        ) {
          if (prev.transform !== paint.transform)
            node.style.transform = matrix(p.transform!);
          if (prev.alpha !== paint.alpha) node.style.opacity = String(p.alpha);
          if (prev.z !== paint.z) node.style.zIndex = String(paint.z);
          prior.paint = paint;
          prior.element = o;
          continue;
        }
      }
      if (plain) this.shapes.set(node, { element: o, paint, shadows });
      else if (prior) this.shapes.delete(node);
      const face = node.firstElementChild as HTMLElement;
      node.style.pointerEvents = o["x-master"] ? "none" : "";
      node.style.display = "";
      node.style.transform = matrix(p.transform!);
      node.style.opacity = String(p.alpha);
      const blur = paint.blur ?? 0;
      node.style.filter = blur > 0.15 ? "blur(" + blur.toFixed(2) + "px)" : "";
      node.style.zIndex = String(paint.z);
      if (paint.detail) node.dataset.detail = paint.detail;
      else if (node.dataset.detail) delete node.dataset.detail;
      let content =
        paint.text ??
        (p.back ? o.backContent || "" : (o.content ?? o.text ?? ""));
      if (
        o["x-timeFields"] === true &&
        !p.back &&
        typeof content === "string" &&
        /\{(date|time|time:seconds|datetime)\}/.test(content)
      ) {
        const template = content;
        const target = node;
        if (resolution !== 1000)
          resolution = template.includes("{time:seconds}") ? 1000 : 60000;
        this.fields.push(() => {
          const value = localFields(template),
            key = mediaKey(o, value, false);
          if (this.contents.get(target) !== key) {
            renderMedia(face, o, value, this.deck.plan.document.meta, false);
            this.contents.set(target, key);
            if (target.dataset.fit)
              fitContent(target, Number(target.dataset.fit));
          }
        });
        content = localFields(template);
      }
      const shrink =
        style.boxMode === "shrink" ||
        (!style.boxMode && o["x-autoFit"] === true);
      const token = paint.chart ?? mediaKey(o, content, p.back);
      if (this.contents.get(node) !== token) {
        renderMedia(
          face,
          o,
          content,
          this.deck.plan.document.meta,
          p.back,
          paint.chart,
        );
        this.contents.set(node, token);
      }
      const key = [
        o.type,
        quality >= 2 || settings.shadows === false,
        o.w,
        o.h,
        o.shape,
        paint.outline?.open,
        paint.outline?.insets.join(","),
        p.back,
        paint.flipY,
        shrink ? token : "",
        shrink,
        JSON.stringify(style),
        JSON.stringify(o["x-appearance"]),
      ].join("|");
      // A path can change each tick without changing the box or style.
      if (this.paintKeys.get(node) === key) {
        if (p.outline) {
          const path = node.querySelector<SVGPathElement>(
            ":scope > .shape-outline > path",
          );
          if (path) attr(path, "d", shapeD(p.outline));
        }
        continue;
      }
      this.paintKeys.set(node, key);
      face.style.lineHeight = String(style.lineHeight ?? 1.2);
      face.style.whiteSpace =
        style.noWrap || style.boxMode === "grow" ? "pre" : "";
      face.style.setProperty("--paragraph-gap", px(style.paragraphGap ?? 0));
      face.style.tabSize = String(style.tabSize ?? 4);
      face.style.transform = p.back
        ? paint.flipY
          ? "scaleY(-1)"
          : "scaleX(-1)"
        : "";
      Object.assign(node.style, {
        width: px(o.w),
        height: px(o.h),
        alignItems:
          style.verticalAlign === "top"
            ? "flex-start"
            : style.verticalAlign === "bottom"
              ? "flex-end"
              : "center",
        padding: [
          style.paddingTop ?? style.padding ?? 0,
          style.paddingRight ?? style.padding ?? 0,
          style.paddingBottom ?? style.padding ?? 0,
          style.paddingLeft ?? style.padding ?? 0,
        ]
          .map(px)
          .join(" "),
        overflow: style.clip ? "hidden" : "visible",
        borderRadius: radius(o),
        clipPath:
          o.shape === "diamond" ? "polygon(50% 0,100% 50%,50% 100%,0 50%)" : "",
        backgroundColor: color(
          style.bg ?? style.fill,
          o.type === "text" ? "transparent" : "#e6edff",
        ),
        color: color(style.color, "#17223b"),
        border: style.border
          ? px(style.borderWidth ?? 2) +
            (style.borderDash > 0
              ? style.borderDash <= 3
                ? " dotted "
                : " dashed "
              : " solid ") +
            color(style.border, "transparent")
          : "none",
        fontFamily: fontStack(style.fontFamily),
        fontSize: px(style.fontSize ?? 26),
        fontWeight: String(style.fontWeight ?? 400),
        fontStyle: style.italic ? "italic" : "normal",
        textDecoration: style.underline ? "underline" : "none",
        letterSpacing: px(style.letterSpacing ?? 0),
        textAlign: style.textAlign ?? (o.type === "shape" ? "center" : "left"),
        boxShadow:
          quality >= 2 || settings.shadows === false
            ? "none"
            : style.shadow === "lg"
              ? "0 14px 28px #1c386726"
              : style.shadow
                ? "0 5px 12px #1426461a"
                : "none",
      });
      let plate = node.querySelector<SVGSVGElement>(":scope > .shape-outline");
      const outline = p.outline;
      if (outline) {
        if (!plate) {
          plate = svg("svg");
          plate.classList.add("shape-outline");
          Object.assign(plate.style, {
            position: "absolute",
            inset: "0",
            width: "100%",
            height: "100%",
            overflow: "visible",
            pointerEvents: "none",
            zIndex: "-1",
          });
          plate.append(svg("path"));
          node.append(plate);
        }
        const layer = plate.firstElementChild!;
        const app = o["x-appearance"];
        attr(layer, "d", shapeD(outline));
        attr(layer, "fill", outline.open ? "none" : node.style.backgroundColor);
        attr(
          layer,
          "stroke",
          color(
            style.border,
            outline.open ? color(style.color, "#3870ba") : "transparent",
          ),
        );
        attr(
          layer,
          "stroke-width",
          style.borderWidth ?? (outline.open ? 3 : 2),
        );
        attr(layer, "stroke-linejoin", "round");
        if (style.borderDash > 0)
          attr(layer, "stroke-dasharray", String(style.borderDash));
        else layer.removeAttribute("stroke-dasharray");
        if (!outline.open && app?.gradient) {
          let gradient = plate.querySelector("linearGradient");
          if (!gradient) {
            gradient = svg("linearGradient");
            gradient.id = "shape-g-" + ++shapePaintID;
            gradient.append(svg("stop"), svg("stop"));
            plate.append(gradient);
          }
          attr(
            gradient,
            "gradientTransform",
            "rotate(" + ((app.angle ?? 110) - 90) + " .5 .5)",
          );
          attr(
            gradient.children[0],
            "stop-color",
            color(app.color, node.style.backgroundColor),
          );
          attr(gradient.children[1], "offset", "1");
          attr(
            gradient.children[1],
            "stop-color",
            color(app.gradient, "transparent"),
          );
          attr(layer, "fill", "url(#" + gradient.id + ")");
        }
        const [l, t, r, b] = outline.insets,
          border = style.border ? (style.borderWidth ?? 2) : 0;
        Object.assign(node.style, {
          backgroundColor: "transparent",
          border: "none",
          borderRadius: "0",
          clipPath: "",
          padding:
            !content && o.type === "shape"
              ? "0"
              : [
                  t + border + (style.paddingTop ?? style.padding ?? 0),
                  r + border + (style.paddingRight ?? style.padding ?? 0),
                  b + border + (style.paddingBottom ?? style.padding ?? 0),
                  l + border + (style.paddingLeft ?? style.padding ?? 0),
                ]
                  .map(px)
                  .join(" "),
        });
      } else plate?.remove();
      if (shrink) {
        node.dataset.minFit = String(style.minFontSize ?? 0);
        node.dataset.fit = String(style.fontSize ?? 26);
        fitContent(node, Number(node.dataset.fit));
      } else if (node.dataset.fit) {
        fitContent(node, Number(style.fontSize ?? 26), true);
        delete node.dataset.fit;
        delete node.dataset.minFit;
      }
    }
    this.layers.draw(
      this.stage,
      frame.packet.composites,
      geo,
      elements,
      this.nodes,
      this.lines,
    );
    this.syncClock(resolution);
    const hasEffects = !!frame.packet.particles?.count;
    const scale = playback?.scale ?? 1;
    const pixels = playback?.pixels ?? 0;
    const effectPixels = hasEffects ? pixels * 0.4 : 0;
    if (!frame.packet.sheet) this.sheets.reset();
    else this.dense.destroy();
    const commit = frame.packet.sheet
      ? 0
      : this.dense.draw(frame, i, scale, pixels - effectPixels);
    this.painter.draw(frame);
    const effectsCommit = this.effects.draw(
      frame,
      scale,
      effectPixels || undefined,
    );
    return { evaluated, commit: commit + effectsCommit };
  }
}

// Glyph geometry belongs to the host. Ask the core for the source at the
// track's start, including its camera, even when seeking in reverse. Once
// measured, the core projects the complete scene again with that point.
let fontEpoch = 0;
if (typeof document !== "undefined") {
  document.fonts?.addEventListener("loadingdone", () => fontEpoch++);
  document.fonts?.addEventListener("loadingerror", () => fontEpoch++);
}
type Metrics = {
  epoch: number;
  index: number;
  points: Record<string, Point>;
  count: number;
};
const metrics = new WeakMap<Deck, Metrics>();

function measure(deck: Deck, packet: Packet, origin: Obj): Point {
  const node = origin.node,
    id = node.id;
  const host = document.createElement("div");
  Object.assign(host.style, {
    visibility: "hidden",
    position: "fixed",
    left: "0",
    top: "0",
    pointerEvents: "none",
  });
  document.body.append(host);
  const scene = new Scene(deck, host);
  try {
    scene.draw(
      deck.unpack({
        scene: packet.scene,
        step: packet.step,
        time: 0,
        background: packet.background,
        state: { elements: { [id]: origin.element }, order: [id], camera: {} },
        nodes: [node],
      }),
      packet.step,
    );
    const el = scene.nodes.get(id);
    if (el) {
      const box = textRange(el, origin.range)?.getBoundingClientRect();
      const rect = box?.width ? box : el.getBoundingClientRect();
      const base = scene.stage.getBoundingClientRect();
      if (rect.width)
        return [
          rect.x + rect.width / 2 - base.x,
          rect.y + rect.height / 2 - base.y,
        ];
    }
    const [x, y, w, h] = node.box;
    return [x + w / 2, y + h / 2];
  } finally {
    scene.destroy();
    host.remove();
  }
}

export function renderWithText(
  deck: Deck,
  index: number,
  ms: number,
  options: Obj,
  previous?: Packet | null,
  sheet?: number,
) {
  let saved = metrics.get(deck);
  if (
    !saved ||
    saved.epoch !== fontEpoch ||
    saved.index !== index ||
    saved.count > 512
  ) {
    saved = { epoch: fontEpoch, index, points: Object.create(null), count: 0 };
    metrics.set(deck, saved);
  }
  const cache = saved;
  const request = (prior?: Packet | null) =>
    deck.render(
      index,
      ms,
      cache.count ? { ...options, textPoints: cache.points } : options,
      prior,
      sheet,
    );
  const packet = request(previous);
  const before = cache.count;
  function collect(d: Deck, p: Packet) {
    for (const n of p.nodes) {
      const src = n.spawn;
      if (!src?.node || cache.points[src.key]) continue;
      cache.points[src.key] = measure(d, p, src);
      cache.count++;
    }
    for (const v of p.panes ?? [])
      if (v.packet) collect(d.child(v.sceneId), v.packet);
  }
  collect(deck, packet);
  return before === cache.count
    ? packet
    : request(previous === undefined ? undefined : packet);
}

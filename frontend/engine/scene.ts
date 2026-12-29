import { BrowserLayers } from "./composites";
import { shapeD } from "./shapeGeometry";
import { constrain } from "./constraints";
import { DenseLayers } from "./denseLayers";
import { Effects } from "./motion/effects";
import { MotionPainter } from "./motion/paint";
import { countText } from "./motion/parts";
import {
  makeFrame,
  wire,
  stageFrame,
  orderKey,
  background,
  type FrameIR,
} from "./frameIR";
import { Deck, Frame, Obj, Track, emptyFrame } from "./plan";
import { geometry, Point, Projection } from "./project";
import { detailLevel, type Detail } from "./semantics";
import { textRange } from "./content";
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
const cache = new WeakMap<Track, Point>();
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
  releaseBuffers() {
    this.dense.destroy();
    this.effects.destroy();
  }
  private painter = new MotionPainter(this);
  readonly stage = document.createElement("div");
  readonly nodes = new Map<string, HTMLElement>();
  readonly lines = new Map<string, SVGGElement>();
  private paintKeys = new WeakMap<HTMLElement, string>();
  private contents = new WeakMap<HTMLElement, string>();
  private detail = new Map<string, Detail>();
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
    this.draw(
      ms === undefined
        ? this.deck.sample(i, Infinity)
        : this.deck.sample(i, ms),
      i,
    );
  }
  private origin(t: Track, i: number): Point {
    const hit = cache.get(t);
    if (hit) return hit;
    const { source } = t.anim!;
    const scratch = document.createElement("div");
    Object.assign(scratch.style, {
      visibility: "hidden",
      position: "fixed",
      left: "0",
      top: "0",
      pointerEvents: "none",
    });
    document.body.append(scratch);
    const scene = new Scene(this.deck, scratch);
    try {
      scene.draw(this.deck.sample(i, t.start, t), i);
      const n = scene.nodes.get(source.elementId);
      const range =
        n && source.range
          ? textRange(n, source.range)?.getBoundingClientRect()
          : null;
      const box = range?.width ? range : n?.getBoundingClientRect();
      const point: Point = box
        ? [box.x + box.width / 2, box.y + box.height / 2]
        : [
            scene.geo.get(source.elementId)?.box[0] ?? 0,
            scene.geo.get(source.elementId)?.box[1] ?? 0,
          ];
      if (document.fonts.status === "loaded") cache.set(t, point);
      return point;
    } finally {
      scene.destroy();
      scratch.remove();
    }
  }
  draw(frame: Frame, i: number, playback?: { scale: number; pixels: number }) {
    if (!frame.constrained)
      frame = constrain(
        frame,
        this.deck.plan.stops?.[i]?.stepIndex ?? i,
        this.deck.width,
        this.deck.height,
      );
    this.painter.clear();
    this.fields.length = 0;
    let resolution = 0;
    const { elements, order } = frame.state;
    const {
      sid,
      settings,
      quality,
      frame: staged,
    } = stageFrame(this.deck.plan, frame, i, this.flat);
    frame = staged;
    if (!frame.continuous || sid !== this.sceneKey) this.detail.clear();
    if (sid !== this.sceneKey) this.dense.resetPaths();
    this.sceneKey = sid;
    this.stage.style.backgroundColor = color(
      background(this.deck.plan, i, frame),
      "#fff",
    );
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
    const geo = (this.geo = geometry(
      frame,
      this.deck.width,
      this.deck.height,
      this.flat,
      (id) => this.origin(frame.fx.get(id)!.spawn!, i),
    ));
    let orderNo = 0;
    for (const [id, p] of geo) {
      const z = elements[id]["x-semanticZoom"];
      if (!z || this.flat) continue;
      const level = detailLevel(
        Math.max(p.box[2], p.box[3]) * (frame.viewportScale ?? 1),
        z,
        this.detail.get(id),
      );
      this.detail.set(id, level);
      if (z[level] === false) p.alpha = 0;
    }
    const evaluated = playback ? performance.now() : 0;
    if (this.capture) {
      const packet = makeFrame(
        this.deck.plan,
        i,
        frame,
        this.deck.width,
        this.deck.height,
        geo,
      );
      this.capture(packet);
    }
    for (const id of order) {
      const o = elements[id],
        style = o.style ?? {},
        f = frame.fx.get(id);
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
        const a = geo.get(o.from),
          b = geo.get(o.to);
        const link = wire(
          frame,
          o,
          a,
          b,
          this.deck.width,
          this.deck.height,
          geo.page,
        );
        g.style.display = link ? "" : "none";
        if (!link) continue;
        g.ownerSVGElement!.style.zIndex = String(orderKey(o, 0, orderNo++));
        const { alpha, x, y, c, d, u, v, r, width: sw } = link;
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
        attr(path, "stroke-dasharray", (f?.draw ?? 1) + " 1");
        attr(tip, "d", "M6 0L-8 -6L-6 0L-8 6Z");
        attr(
          tip,
          "transform",
          "translate(" + u + " " + v + ") rotate(" + (r * 180) / Math.PI + ")",
        );
        attr(tip, "fill", stroke);
        attr(tip, "display", !link.arrow ? "none" : "inline");
        attr(tip, "opacity", Math.max(0, 10 * (f?.draw ?? 1) - 9));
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
          attr(tail, "opacity", Math.min(1, 10 * (f?.draw ?? 1)));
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
      const face = node.firstElementChild as HTMLElement;
      node.style.pointerEvents = o["x-master"] ? "none" : "";
      const p = geo.get(id)!;
      node.style.display = p.alpha > 0 ? "" : "none";
      if (p.alpha <= 0) continue;
      const m = playback && p.transform;
      node.style.transform =
        m && Math.abs(m[6] * o.w) + Math.abs(m[7] * o.h) < 1e-10
          ? "matrix(" + m.slice(0, 6).join(",") + ")"
          : p.css;
      node.style.opacity = String(
        o["x-slice"]
          ? settings.transparency === false
            ? p.alpha / (o.opacity || 1)
            : p.alpha * (o.opacity === undefined ? 0.56 : 1)
          : p.alpha,
      );
      const blur =
        quality === 0 &&
        settings.depthOfField &&
        !settings.focusIds?.includes(id) &&
        !(
          o.type === "text" &&
          (!o["x-kind"] ||
            ["markdown", "equation", "code"].includes(o["x-kind"]))
        ) &&
        !this.flat &&
        !o["x-screenFixed"]
          ? Math.min(7, Math.abs(p.depth - (settings.focusZ ?? 0)) / 120)
          : 0;
      node.style.filter = blur > 0.15 ? "blur(" + blur.toFixed(2) + "px)" : "";
      node.style.zIndex = String(orderKey(o, p.depth, orderNo++));
      const level = this.detail.get(id);
      if (level) node.dataset.detail = level;
      else if (node.dataset.detail) delete node.dataset.detail;
      const override = level && o["x-semanticZoom"]?.[level];
      let content = p.back
        ? o.backContent || ""
        : typeof override === "string"
          ? override
          : (o.content ?? o.text ?? "");
      const number = frame.motion
        ?.get(id)
        ?.findLast((m) => m.a.kind === "count");
      if (number && !p.back) content = countText(content, number.r, number);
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
      const token = mediaKey(o, content, p.back);
      if (this.contents.get(node) !== token) {
        renderMedia(face, o, content, this.deck.plan.document.meta, p.back);
        this.contents.set(node, token);
      }
      const key = [
        o.type,
        quality >= 2 || settings.shadows === false,
        o.w,
        o.h,
        o.shape,
        p.back,
        p.mat.m22 < 0,
        shrink ? token : "",
        shrink,
        JSON.stringify(style),
        JSON.stringify(o["x-appearance"]),
      ].join("|");
      if (this.paintKeys.get(node) === key) continue;
      this.paintKeys.set(node, key);
      face.style.lineHeight = String(style.lineHeight ?? 1.2);
      face.style.whiteSpace =
        style.noWrap || style.boxMode === "grow" ? "pre" : "";
      face.style.setProperty("--paragraph-gap", px(style.paragraphGap ?? 0));
      face.style.tabSize = String(style.tabSize ?? 4);
      face.style.transform = p.back
        ? p.mat.m22 < 0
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
          padding: [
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
      this.deck.plan.document.meta["x-scenes"]?.[sid]?.composites,
      geo,
      elements,
      this.nodes,
      this.lines,
    );
    this.syncClock(resolution);
    const hasEffects =
      frame.motion &&
      [...frame.motion.values()].some((items) =>
        items.some((m) => m.a.kind === "particles" && m.active),
      );
    const scale = playback?.scale ?? 1;
    const pixels = playback?.pixels ?? 0;
    const effectPixels = hasEffects ? pixels * 0.4 : 0;
    const commit = this.dense.draw(frame, i, scale, pixels - effectPixels);
    this.painter.draw(frame);
    const effectsCommit = this.effects.draw(
      frame,
      scale,
      effectPixels || undefined,
    );
    return { evaluated, commit: commit + effectsCommit };
  }
}

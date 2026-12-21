import { Effects } from "./motion/effects";
import { MotionPainter } from "./motion/paint";
import { countText } from "./motion/parts";
import { getBoxToBoxArrow } from "perfect-arrows";
import { Deck, Frame, Obj, Track, emptyFrame } from "./plan";
import { boundary, geometry, Point, Projection } from "./project";
import { detailLevel, type Detail } from "./semantics";
import { textRange } from "./content";
import { ensureFonts, mediaKey, renderMedia } from "./media";
import "./scene.css";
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
function fitContent(node: HTMLElement, maximum: number) {
  if (!node.isConnected || !node.offsetWidth || !node.offsetHeight) return;
  const fits = () => {
    const v = contentSize(node);
    return v.width <= node.offsetWidth + 1 && v.height <= node.offsetHeight + 1;
  };
  node.style.fontSize = px(maximum);
  if (fits()) return;
  let low = Math.min(6, maximum),
    high = maximum;
  for (let i = 0; i < 10 && high - low > 0.05; i++) {
    const mid = (low + high) / 2;
    node.style.fontSize = px(mid);
    if (fits()) low = mid;
    else high = mid;
  }
  node.style.fontSize = px(Math.floor(low * 10) / 10);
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
  private effects = new Effects(this);
  private painter = new MotionPainter(this);
  readonly stage = document.createElement("div");
  readonly wires = svg("svg");
  private backWires?: SVGSVGElement;
  readonly nodes = new Map<string, HTMLElement>();
  readonly lines = new Map<string, SVGGElement>();
  private paintKeys = new WeakMap<HTMLElement, string>();
  private contents = new WeakMap<HTMLElement, string>();
  private detail = new Map<string, Detail>();
  private sceneKey = "";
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
    this.wires.classList.add("wires");
    this.stage.append(this.wires);
    host.append(this.stage);
  }
  destroy() {
    this.effects.destroy();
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
  draw(frame: Frame, i: number) {
    this.painter.clear();
    const { elements, order } = frame.state;
    const meta = this.deck.plan.document.meta;
    const sid = this.deck.plan.stops?.[i]?.sceneId ?? meta["x-sceneId"] ?? "";
    const config = meta["x-scenes"]?.[sid];
    const settings =
      frame.spatial ?? config?.spatial ?? meta["x-spatial"] ?? {};
    const quality = frame.quality ?? 0;
    if (settings.parallax && !frame.parallax && quality < 2 && !this.flat) {
      // Use the synchronized camera. Pointer coordinates would disagree
      // across speaker, audience and a rendered still.
      const { tiltX, tiltY } = frame.state.camera;
      if (tiltX || tiltY)
        frame = {
          ...frame,
          parallax: [(tiltY || 0) * 1.5, -(tiltX || 0) * 1.5],
        };
    }
    if (!frame.continuous || sid !== this.sceneKey) this.detail.clear();
    this.sceneKey = sid;
    const layers: Obj[] = config?.layers ?? meta["x-layers"] ?? [];
    if (layers.length) {
      frame = {
        ...frame,
        layers: {
          ...Object.fromEntries(layers.map((l) => [l.id, l.visible !== false])),
          ...frame.layers,
        },
      };
    }
    this.stage.style.backgroundColor = color(
      frame.background ??
        this.deck.plan.stops?.[i]?.background ??
        this.deck.plan.document.meta["x-background"],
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
        node.remove();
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
    for (const id of order) {
      const o = elements[id],
        style = o.style ?? {},
        f = frame.fx.get(id);
      if (o.type === "group") continue;
      if (o.type === "edge") {
        let g = this.lines.get(id);
        if (!g) {
          g = svg("g");
          g.append(svg("path"), svg("path"), svg("text"));
          g.dataset.id = id;
          this.lines.set(id, g);
        }
        const a = geo.get(o.from),
          b = geo.get(o.to);
        const anchors = o["x-anchor"];
        if (anchors?.behind && !this.backWires) {
          this.backWires = svg("svg");
          this.backWires.classList.add("wires");
          this.backWires.style.zIndex = "-1";
          this.stage.prepend(this.backWires);
        }
        const layer = anchors?.behind ? this.backWires! : this.wires;
        if (g.parentNode !== layer) layer.append(g);
        const keep = anchors?.hidden === "boundary" && (a?.alpha || b?.alpha);
        const alpha =
          o.visible === false ||
          frame.layers?.[o["x-layerId"]] === false ||
          (!keep && (!a?.alpha || !b?.alpha))
            ? 0
            : (o.opacity ?? 1) * (f?.alpha ?? 1);
        g.style.display = alpha ? "" : "none";
        if (!alpha || !a || !b) continue;
        g.style.opacity = String(alpha);
        const [path, tip, label] = g.children;
        const stroke = color(style.color ?? style.stroke, "#6981ab"),
          sw = (style.strokeWidth ?? 3) * (f?.scale ?? 1),
          curve = Number(o.curve) || 0;
        let [x, y, c, d, u, v, r] = getBoxToBoxArrow(...a.box, ...b.box, {
          bow: Math.abs(curve),
          stretch: 0,
          padStart: 5,
          padEnd: 9,
          flip: curve < 0,
        });
        if (anchors) {
          const endpoint = (p: Projection, anchor?: Obj): Point => {
            const pt = p.point(anchor?.u ?? 0.5, anchor?.v ?? 0.5);
            return p.alpha
              ? pt
              : boundary(pt, this.deck.width, this.deck.height);
          };
          [x, y] = endpoint(a, anchors.from);
          [u, v] = endpoint(b, anchors.to);
          const len = Math.max(0.001, Math.hypot(u - x, v - y));
          c = (x + u) / 2 - ((v - y) * curve) / len;
          d = (y + v) / 2 + ((u - x) * curve) / len;
          r = Math.atan2(v - d, u - c);
        } else if (o.from === o.to) {
          const [l, t, w] = a.box;
          x = l + w * 0.2;
          y = t;
          u = l + w * 0.8;
          v = t;
          c = l + w / 2;
          d = t - 100;
          r = Math.atan2(v - d, u - c);
        }
        if (!Number.isFinite(x + y + c + d + u + v + r)) {
          g.style.display = "none";
          continue;
        }
        attr(
          path,
          "d",
          "M" + x + " " + y + " Q" + c + " " + d + " " + u + " " + v,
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
        attr(
          tip,
          "display",
          (o["x-appearance"]?.arrow ?? anchors?.arrow) === false
            ? "none"
            : "inline",
        );
        attr(tip, "opacity", Math.max(0, 10 * (f?.draw ?? 1) - 9));
        if (label.textContent !== (o.label || ""))
          label.textContent = o.label || "";
        if (o.label) {
          attr(label, "x", (x + 2 * c + u) / 4);
          attr(label, "y", (y + 2 * d + v) / 4 - 12);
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
      node.style.transform = p.css;
      node.style.opacity = String(
        o["x-slice"]
          ? quality >= 3 || settings.transparency === false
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
      node.style.zIndex = String(
        o["x-screenFixed"]
          ? 2147483100 + orderNo++
          : Math.min(
              2100000000,
              Math.max(0, 1000000000 + Math.round(p.depth * 10000) + orderNo++),
            ),
      );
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
        o["x-autoFit"] ? token : "",
        !!o["x-autoFit"],
        JSON.stringify(style),
      ].join("|");
      if (this.paintKeys.get(node) === key) continue;
      this.paintKeys.set(node, key);
      face.style.lineHeight = String(style.lineHeight ?? 1.2);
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
            " solid " +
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
      if (o["x-autoFit"] === true) {
        node.dataset.fit = String(style.fontSize ?? 26);
        fitContent(node, Number(node.dataset.fit));
      } else delete node.dataset.fit;
    }
    this.painter.draw(frame);
    this.effects.draw(frame);
  }
}

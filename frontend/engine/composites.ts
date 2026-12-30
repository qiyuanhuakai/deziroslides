import type { Obj } from "./plan";
import type { Projection } from "./paintPacket";

// Keep interactive DOM nodes. SVG receives only built-in primitives and
// numeric inputs. Motion sampling and procedural texture stay native.
type Visual = HTMLElement | SVGSVGElement;
type Item = { id: string; node: Visual; group?: Obj[] };
type Box = [number, number, number, number];
let serial = 0;
const ns = "http://www.w3.org/2000/svg";
const ellipse =
  "data:image/svg+xml," +
  encodeURIComponent(
    '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 2 2" preserveAspectRatio="none"><circle cx="1" cy="1" r="1" fill="white"/></svg>',
  );
function make(tag: string, attrs: Obj = {}) {
  const node = document.createElementNS(ns, tag);
  for (const [attr, val] of Object.entries(attrs))
    node.setAttribute(attr, String(val));
  return node;
}
function union(
  items: Item[],
  geo: Map<string, Projection>,
  stage: HTMLElement,
): Box {
  let x = Infinity,
    y = Infinity,
    x2 = -Infinity,
    y2 = -Infinity;
  for (const item of items) {
    const b = geo.get(item.id)?.box;
    if (!b)
      return [
        0,
        0,
        parseFloat(stage.style.width),
        parseFloat(stage.style.height),
      ];
    x = Math.min(b[0], x);
    y = Math.min(b[1], y);
    x2 = Math.max(b[0] + b[2], x2);
    y2 = Math.max(b[1] + b[3], y2);
  }
  return [x, y, Math.max(1, x2 - x), Math.max(1, y2 - y)];
}
function region(e: Obj, b: Box, geo: Map<string, Projection>): Box {
  if (e.maskId) {
    const mask = geo.get(e.maskId);
    return mask?.alpha ? ([...mask.box] as Box) : [0, 0, 0, 0];
  }
  const r = e.region;
  return [
    b[0] + b[2] * (r?.x ?? 0),
    b[1] + b[3] * (r?.y ?? 0),
    b[2] * (r?.w ?? 1),
    b[3] * (r?.h ?? 1),
  ];
}

class Layer {
  readonly root = document.createElement("div");
  readonly id = "dz-filter-" + ++serial;
  private key = "";
  private def = make("svg", { width: 0, height: 0, "aria-hidden": "true" });
  constructor() {
    this.root.className = "dz-layer";
    this.root.append(this.def);
  }
  paint(effects: Obj[], box: Box, geo: Map<string, Projection>, elements: Obj) {
    const key = JSON.stringify([
      box,
      effects,
      effects.map((e) =>
        e.maskId ? [region(e, box, geo), elements[e.maskId]?.shape] : null,
      ),
    ]);
    if (key === this.key) return;
    this.key = key;
    const [x, y, w, h] = box;
    const radius = effects.reduce(
      (sum, n) =>
        sum + (n.kind === "blur" || n.kind === "glow" ? (n.radius ?? 8) : 0),
      0,
    );
    const pad = Math.min(256, 8 + Math.ceil(3 * radius));
    const filter = make("filter", {
      id: this.id,
      filterUnits: "userSpaceOnUse",
      x: x - pad,
      y: y - pad,
      width: w + pad * 2,
      height: h + pad * 2,
      "color-interpolation-filters": "sRGB",
    });
    let source = "SourceGraphic",
      glow = "",
      i = 0;
    const op = (tag: string, attrs: Obj) => {
      const result = "out" + ++i;
      filter.append(make(tag, { ...attrs, result }));
      return result;
    };
    const flush = () => {
      if (glow)
        source = op("feComposite", { in: source, in2: glow, operator: "over" });
      glow = "";
    };
    this.root.style.mixBlendMode = "";
    this.root.style.opacity = "";
    for (const e of effects) {
      const separate = e.scope === "effect";
      if (!separate) flush();
      if (separate && !glow) continue;
      let input = separate ? glow : source;
      if (e.kind === "glow") {
        const color = /^#[0-9a-f]{6}$/i.test(e.color) ? e.color : "#65e6f4";
        const soft = op("feGaussianBlur", {
          in: source,
          stdDeviation: e.radius ?? 8,
        });
        const rgb = [1, 3, 5].map(
          (pos) => parseInt(color.slice(pos, pos + 2), 16) / 255,
        );
        glow = op("feColorMatrix", {
          in: soft,
          type: "matrix",
          values:
            rgb.map((v) => "0 0 0 0 " + v).join(" ") +
            " 0 0 0 " +
            (e.strength ?? 1.45) +
            " 0",
        });
        continue;
      }
      if (e.kind === "blur")
        input = op("feGaussianBlur", {
          in: input,
          stdDeviation: e.radius ?? 8,
        });
      if (e.kind === "mask") {
        const [x, y, width, height] = region(e, box, geo);
        const area = { x, y, width, height };
        let mask =
          (e.maskId ? elements[e.maskId]?.shape : e.shape) === "ellipse"
            ? op("feImage", {
                ...area,
                href: ellipse,
                preserveAspectRatio: "none",
              })
            : op("feFlood", { ...area, "flood-color": "white" });
        if (e.feather)
          mask = op("feGaussianBlur", { in: mask, stdDeviation: e.feather });
        input = op("feComposite", {
          in: input,
          in2: mask,
          operator: e.invert ? "out" : "in",
        });
      }
      if (e.kind === "blend") {
        if (["screen", "multiply", "overlay"].includes(e.mode))
          this.root.style.mixBlendMode = e.mode;
        this.root.style.opacity = String(e.opacity ?? 1);
      }
      if (separate) glow = input;
      else source = input;
    }
    flush();
    this.def.replaceChildren(filter);
    this.root.style.filter = i ? "url(#" + this.id + ")" : "";
  }
}

// Split a layer when an unrelated object intervenes. Reuse the wrapper
// across frames and update the filter only when a dependency changes.
export class BrowserLayers {
  private active: Layer[] = [];
  draw(
    stage: HTMLElement,
    groups: Obj[] | undefined,
    geo: Map<string, Projection>,
    elements: Obj,
    nodes: Map<string, HTMLElement>,
    lines: Map<string, SVGGElement>,
  ) {
    if (!groups?.length && !this.active.length) return;
    const owners = new Map<string, Obj[]>();
    for (const g of groups ?? []) {
      const effects = g.effects.filter((e: Obj) => e.enabled !== false);
      if (
        effects.some((e: Obj) =>
          ["glow", "blur", "blend", "mask"].includes(e.kind),
        )
      )
        for (const id of g.targets) owners.set(id, effects);
    }
    const items: Item[] = [];
    for (const [id, node] of nodes) {
      if (node.style.display !== "none")
        items.push({ id, node, group: owners.get(id) });
    }
    for (const [id, g] of lines)
      if (g.style.display !== "none" && g.ownerSVGElement)
        items.push({ id, node: g.ownerSVGElement, group: owners.get(id) });
    items.sort(
      (a, b) => Number(a.node.style.zIndex) - Number(b.node.style.zIndex),
    );
    let offset = 0;
    const attached = new Set<Visual>();
    for (let i = 0; i < items.length;) {
      const start = items[i++],
        effects = start.group;
      if (!effects) continue;
      const run = [start];
      while (i < items.length && items[i].group === effects)
        run.push(items[i++]);
      const layer = this.active[offset++] ?? new Layer();
      this.active[offset - 1] = layer;
      if (!layer.root.parentElement) stage.append(layer.root);
      layer.root.style.zIndex = start.node.style.zIndex;
      for (const item of run) {
        attached.add(item.node);
        if (item.node.parentElement !== layer.root)
          layer.root.append(item.node);
      }
      layer.paint(effects, union(run, geo, stage), geo, elements);
    }
    for (const layer of this.active) {
      for (const child of Array.from(layer.root.children)) {
        if (
          (child.classList.contains("atom") ||
            child.classList.contains("wires")) &&
          !attached.has(child as Visual)
        )
          stage.append(child);
      }
    }
    for (const layer of this.active.splice(offset)) layer.root.remove();
  }
}

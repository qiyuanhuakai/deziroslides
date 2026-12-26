import type { PaintNode } from "./frameIR";
import type { Obj } from "./plan";
import { runStyle } from "./officeText";

// Only consume literal geometry from inert, package-local SVG data. No
// markup, style, links or scripts from the document enter the output XML.
export function officePaths(n: PaintNode, meta: Obj) {
  const asset = meta["x-assets"]?.[n.asset || ""];
  if (
    !asset?.data ||
    asset.mediaType !== "image/svg+xml" ||
    asset.data.length > 3e6 ||
    (n.mask && n.mask !== "none") ||
    n.crop ||
    n.fit === "cover"
  )
    return;
  const doc = new DOMParser().parseFromString(
    new TextDecoder().decode(
      Uint8Array.from(atob(asset.data), (c) => c.charCodeAt(0)),
    ),
    "image/svg+xml",
  );
  const root = doc.documentElement;
  if (root.localName !== "svg" || root.querySelector("parsererror")) return;
  const vb = root
    .getAttribute("viewBox")
    ?.trim()
    .split(/[\s,]+/)
    .map(Number) ?? [
    0,
    0,
    parseFloat(root.getAttribute("width") || ""),
    parseFloat(root.getAttribute("height") || ""),
  ];
  if (
    vb.length !== 4 ||
    !vb.every(Number.isFinite) ||
    vb[2] <= 0 ||
    vb[3] <= 0 ||
    !n.width ||
    !n.height
  )
    return;
  if (
    root.hasAttribute("preserveAspectRatio") &&
    !/^xMidYMid(?: meet)?$/.test(root.getAttribute("preserveAspectRatio") || "")
  )
    return;
  let sx = n.width / vb[2],
    sy = n.height / vb[3];
  if (n.fit !== "stretch") sx = sy = Math.min(sx, sy);
  const matrix = [
    sx,
    0,
    0,
    sy,
    (n.width - vb[2] * sx) / 2 - vb[0] * sx,
    (n.height - vb[3] * sy) / 2 - vb[1] * sy,
  ];
  const paths: Obj[] = [];
  const length = (e: Element, k: string) => Number(e.getAttribute(k) || "0");
  const ink = (e: Element, k: string, fallback: string) =>
    e.closest("[" + k + "]")?.getAttribute(k) ?? fallback;
  for (const el of [root, ...root.querySelectorAll("*")]) {
    if (
      Array.from(el.attributes).some(
        (a) =>
          /^(?:transform|mask|clip-path|style|filter|stroke-dasharray|fill-rule|fill-opacity|stroke-opacity|display|visibility|marker-.*)$/.test(
            a.name,
          ) || /url\(/i.test(a.value),
      )
    )
      return;
    const tag = el.localName;
    if (["title", "desc"].includes(tag)) continue;
    if (["svg", "g"].includes(tag)) {
      if (el.hasAttribute("opacity") || (tag === "svg" && el !== root)) return;
      continue;
    }
    const x = length(el, "x"),
      y = length(el, "y"),
      w = length(el, "width"),
      h = length(el, "height");
    let data = "";
    switch (tag) {
      case "path":
        data = el.getAttribute("d") || "";
        break;
      case "line":
        data =
          `M` +
          " " +
          [
            length(el, "x1"),
            length(el, "y1"),
            "L",
            length(el, "x2"),
            length(el, "y2"),
          ].join(" ");
        break;
      case "rect":
        if (el.hasAttribute("rx") || el.hasAttribute("ry")) return;
        data = ["M", x, y, "h", w, "v", h, "h", -w, "Z"].join(" ");
        break;
      case "polygon":
      case "polyline":
        data =
          "M " + el.getAttribute("points") + (tag === "polygon" ? " Z" : "");
        break;
      default:
        return;
    }
    const fill = ink(el, "fill", "black"),
      stroke = ink(el, "stroke", "none");
    const strokeWidth = Number(ink(el, "stroke-width", "1")) * Math.min(sx, sy);
    if (
      ![fill, stroke].every((c) =>
        /^(?:#[a-f0-9]{3,8}|rgba?\([0-9,. ]+\)|none|black|white|red|green|blue|transparent)$/i.test(
          c,
        ),
      ) ||
      !Number.isFinite(strokeWidth)
    )
      return;
    paths.push({
      data,
      fill,
      stroke,
      strokeWidth,
      matrix,
      alpha: Number(el.getAttribute("opacity") ?? 1),
    });
  }
  return paths;
}

export function chartParts(n: PaintNode, box: HTMLElement) {
  const svg = box.querySelector("svg");
  if (
    !svg ||
    !n.width ||
    !n.height ||
    !n.quad ||
    Math.abs(n.quad[0][1] - n.quad[1][1]) > 0.01 ||
    svg.children.length > 500
  )
    return;
  const origin = box.getBoundingClientRect(),
    sx = n.box[2] / n.width,
    sy = n.box[3] / n.height;
  const pieces: Obj[] = [];
  for (const el of svg.querySelectorAll("*")) {
    if (el.localName === "g") {
      if (
        el.hasAttribute("transform") ||
        getComputedStyle(el).transform !== "none"
      )
        return;
      continue;
    }
    if (el.localName === "title") continue;
    if (pieces.length > 1000) return;
    if (el.hasAttribute("transform")) return;
    const st = getComputedStyle(el);
    if (st.display === "none") continue;
    const b = el.getBoundingClientRect();
    const x = n.box[0] + (b.left - origin.left) * sx,
      y = n.box[1] + (b.top - origin.top) * sy;
    const w = b.width * sx,
      h = b.height * sy;
    const alpha =
      n.alpha *
      Number(st.opacity) *
      (el.parentElement?.localName === "g"
        ? Number(getComputedStyle(el.parentElement).opacity)
        : 1);
    const part: Obj = {
      node: {
        kind: "shape",
        width: b.width,
        height: b.height,
        alpha,
        style: {
          radius: 0,
          bg: st.fill,
          border: st.stroke,
          borderWidth: parseFloat(st.strokeWidth),
        },
      },
      box: [x, y, w, h],
      mapKind: "shape",
      scale: sy,
    };
    switch (el.localName) {
      case "rect":
        part.node.style.radius = Number(el.getAttribute("rx") || 0);
        break;
      case "ellipse":
      case "circle":
        part.node.shape = "ellipse";
        break;
      case "line": {
        const width = (parseFloat(st.strokeWidth) || 1) * sy;
        if (w > 0.01 && h > 0.01) return;
        part.node.style = { bg: st.stroke, radius: 0 };
        part.node.alpha *= Number(st.strokeOpacity);
        part.box = [
          x - (w ? 0.0 : width / 2),
          y - (h ? 0.0 : width / 2),
          w || width,
          h || width,
        ];
        break;
      }
      case "text": {
        const text = el.textContent || "";
        if (!text) continue;
        part.node = {
          kind: "text",
          alpha,
          text,
          width: b.width,
          height: b.height,
        };
        part.mapKind = "text";
        part.text = {
          noWrap: true,
          paragraphs: [
            {
              align: "left",
              lineHeight: 1,
              runs: [{ ...runStyle(el, text), color: st.fill }],
            },
          ],
        };
        part.box = [x, y, Math.max(1, w + 2), Math.max(1, h)];
        break;
      }
      case "polyline":
      case "polygon":
      case "path": {
        const data =
          el.localName === "path"
            ? el.getAttribute("d")
            : "M " +
              el.getAttribute("points") +
              (el.localName === "polygon" ? " Z" : "");
        if (
          !data ||
          /[aA]/.test(data) ||
          !/^M[\s\d.,+\-eElLhHvVqQtTcCsSzZmM]*$/.test(data)
        )
          return;
        const m = (el as SVGGraphicsElement).getScreenCTM();
        if (!m) return;
        part.paths = [
          {
            data,
            fill: st.fill,
            stroke: st.stroke,
            strokeWidth: parseFloat(st.strokeWidth),
            alpha: 1,
            matrix: [m.a, m.b, m.c, m.d, m.e - origin.x, m.f - origin.y],
          },
        ];
        part.mapKind = "path";
        part.box = n.box;
        part.node.width = n.width;
        part.node.height = n.height;
        break;
      }
      default:
        return;
    }
    pieces.push(part);
  }
  return pieces;
}

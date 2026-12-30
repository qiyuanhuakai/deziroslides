import type { DisplayData } from "./data";
import { mediaURL } from "./mediaSource";
export { mediaURL, clipTime } from "./mediaSource";
type SourceCrop = {
  space: "source";
  x: number;
  y: number;
  width: number;
  height: number;
};
import { math } from "./mathML";
import hljs from "highlight.js/lib/core";
import python from "highlight.js/lib/languages/python";
import javascript from "highlight.js/lib/languages/javascript";
import typescript from "highlight.js/lib/languages/typescript";
import go from "highlight.js/lib/languages/go";
import cpp from "highlight.js/lib/languages/cpp";
import r from "highlight.js/lib/languages/r";
import bash from "highlight.js/lib/languages/bash";
import sql from "highlight.js/lib/languages/sql";
import json from "highlight.js/lib/languages/json";
import rust from "highlight.js/lib/languages/rust";
import java from "highlight.js/lib/languages/java";
import { rich } from "./content";
import type { Obj } from "./plan";
import { type Dataset, renderTable } from "./data";
import "./media.css";

const grammars = {
  python,
  javascript,
  typescript,
  go,
  cpp,
  r,
  bash,
  sql,
  json,
  rust,
  java,
};
for (const [k, f] of Object.entries(grammars)) hljs.registerLanguage(k, f);
export const languages = ["text", ...Object.keys(grammars)];

export function renderFormula(
  el: HTMLElement,
  source: string,
  displayMode = true,
  typst = false,
) {
  try {
    math(el, source, displayMode, typst);
    return null;
  } catch (error) {
    const e = error as { message: string; offset?: number };
    const code = document.createElement("code");
    code.className = "equation-error";
    code.textContent = source;
    code.title = e.message;
    el.replaceChildren(code);
    return { message: e.message, position: e.offset };
  }
}
export function lineSet(
  expression: string | number[] | undefined,
  max: number,
) {
  const result = new Set<number>();
  for (const token of String(expression ?? "").split(",")) {
    if (!token.trim()) continue;
    const [a, b = a] = token.split("-").map(Number);
    for (let i = Math.max(1, a); i <= Math.min(max, b); i++) result.add(i);
  }
  return result;
}
function codeBlock(o: Obj, source: string) {
  const lang = String(o["x-language"] ?? "text").toLowerCase(),
    pre = document.createElement("pre");
  pre.className = "source-block";
  if (o.style?.noWrap === false) pre.classList.add("wrap-lines");
  if (["light", "dark", "plain"].includes(o.style?.codeTheme))
    pre.dataset.theme = o.style.codeTheme;
  const lines = source.split("\n"),
    highlight = lineSet(o["x-codeLines"], lines.length);
  lines.forEach((text, i) => {
    const row = document.createElement("span");
    row.className = "source-line";
    row.dataset.line = String(i + 1);
    if (highlight.has(i + 1)) row.classList.add("emphasized");
    if (o["x-data"]?.numbers !== false) {
      const number = document.createElement("span");
      number.className = "line-number";
      number.textContent = String(i + 1);
      row.append(number);
    }
    const code = document.createElement("code");
    if (Object.hasOwn(grammars, lang))
      code.innerHTML = hljs.highlight(text, {
        language: lang,
        ignoreIllegals: true,
      }).value;
    else code.textContent = text;
    row.append(code);
    pre.append(row);
  });
  return pre;
}

const loaded = new Map<string, Promise<boolean>>();
const faces = new Map<string, FontFace>();
export function releaseFonts(keep?: Set<string>) {
  for (const [key, face] of faces) {
    if (keep?.has(key.split("|")[0])) continue;
    document.fonts.delete(face);
    faces.delete(key);
    loaded.delete(key);
  }
}
export function ensureFonts(meta: Obj) {
  const jobs = [];
  for (const asset of Object.values(meta["x-assets"] ?? {}) as Obj[]) {
    if (!asset.mediaType?.startsWith("font/") || !asset.family) continue;
    const key = asset.id + "|" + asset.family + "|" + (asset.localURL ?? "");
    let job = loaded.get(key);
    if (!job) {
      try {
        const face = new FontFace(
          JSON.stringify(asset.family),
          "url(" + mediaURL(asset) + ")",
          {
            weight: String(asset.weight ?? 400),
            style: asset.italic ? "italic" : "normal",
          },
        );
        faces.set(key, face);
        document.fonts.add(face);
        job = face.load().then(
          () => true,
          () => false,
        );
        loaded.set(key, job);
      } catch {
        continue;
      }
    }
    jobs.push(job);
  }
  return Promise.all(jobs);
}
// Presentation and frame export both use elapsed time since activation.
function photo(o: Obj, assets: Obj) {
  const el = document.createElement("div");
  el.className = "photo";
  const asset = assets[o["x-assetId"]];
  if (!asset?.mediaType?.startsWith("image/")) {
    el.classList.add("missing");
    el.textContent = "▧  " + (o["x-alt"] || o["x-assetId"] || "");
    el.dataset.missingAsset = "1";
    return el;
  }
  const img = new Image();
  const movie = o["x-data"]?.videoAssetId;
  if (
    movie &&
    assets[movie]?.mediaType === "video/mp4" &&
    (assets[movie].data || assets[movie].relative)
  ) {
    el.dataset.movie = movie;
    const playing: DisplayData["playback"] = o["x-data"]?.playback;
    const valid = (v: unknown, fallback = 0) =>
      typeof v === "number" && Number.isFinite(v) ? v : fallback;
    const ms = (v: unknown) =>
      String(Math.trunc(Math.max(0, Math.min(86400000, valid(v)))) / 1000);
    el.dataset.clipStart = ms(playing?.startMs);
    el.dataset.clipEnd = ms(playing?.endMs);
    el.dataset.clipVolume = String(
      Math.min(1, Math.max(0, valid(playing?.volume, 1))),
    );
    if (playing?.muted === true) el.dataset.clipMuted = "true";
    if (playing?.loop === true) el.dataset.clipLoop = "true";
  }
  img.src = mediaURL(asset);
  img.alt = o["x-alt"] ?? asset.alt ?? "";
  img.draggable = false;
  const crop: Partial<SourceCrop> = o["x-crop"] ?? {};
  const source = crop.space === "source",
    low = source ? 0.00001 : 0.01;
  const x = Math.max(0, Math.min(1 - low, Number(crop.x) || 0)),
    y = Math.max(0, Math.min(1 - low, Number(crop.y) || 0));
  const width = Math.min(1 - x, Math.max(low, Number(crop.width) || 1)),
    height = Math.min(1 - y, Math.max(low, Number(crop.height) || 1));
  Object.assign(img.style, {
    width: 100 / width + "%",
    height: 100 / height + "%",
    left: (-100 * x) / width + "%",
    top: (-100 * y) / height + "%",
    objectFit:
      o["x-fit"] === "stretch"
        ? "fill"
        : o["x-fit"] === "cover"
          ? "cover"
          : "contain",
  });
  const st = o.style ?? {};
  if (st.flipX === true || st.flipY === true) {
    el.style.scale =
      (st.flipX === true ? "-1" : "1") + " " + (st.flipY === true ? "-1" : "1");
  }
  if (
    asset.mediaType !== "image/svg+xml" &&
    (st.brightness != null ||
      st.contrast != null ||
      st.saturation != null ||
      st.grayscale)
  ) {
    const amount = (k: string) => Math.min(4, Math.max(0, Number(st[k] ?? 1)));
    img.style.filter =
      "brightness(" +
      amount("brightness") +
      ") contrast(" +
      amount("contrast") +
      ") saturate(" +
      (st.grayscale ? 0 : amount("saturation")) +
      ")";
  }
  if (o["x-mask"] === "hexagon")
    el.style.clipPath = "polygon(25% 0,75% 0,100% 50%,75% 100%,25% 100%,0 50%)";
  if (o["x-mask"] === "circle") el.style.borderRadius = "50%";
  if (o["x-mask"] === "rounded")
    el.style.borderRadius = (o.style?.radius ?? 18) + "px";
  if (o["x-mask"] === "diamond")
    el.style.clipPath = "polygon(50% 0,100% 50%,50% 100%,0 50%)";
  if (source) {
    const slot = document.createElement("div");
    el.style.containerType = "size";
    slot.className = "source-window";
    Object.assign(slot.style, {
      position: "absolute",
      left: "50%",
      top: "50%",
      transform: "translate(-50%,-50%)",
      overflow: "hidden",
      width: "100%",
      height: "100%",
    });
    img.style.objectFit = "fill";
    if (o["x-fit"] !== "stretch") {
      const set = (w: number, h: number) => {
        if (!w || !h) return;
        const ar = (w * width) / (h * height);
        const fn = o["x-fit"] === "cover" ? "max" : "min";
        slot.style.width = fn + "(100cqw," + 100 * ar + "cqh)";
        slot.style.height = fn + "(100cqh," + 100 / ar + "cqw)";
      };
      set(Number(asset.width), Number(asset.height));
      if (img.complete) set(img.naturalWidth, img.naturalHeight);
      else
        img.addEventListener(
          "load",
          () => set(img.naturalWidth, img.naturalHeight),
          { once: true },
        );
    }
    slot.append(img);
    el.append(slot);
  } else el.append(img);
  return el;
}
function figure(o: Obj, assets: Obj) {
  const data = o["x-data"] ?? {},
    el = document.createElement("div");
  el.className = "figure-grid";
  const columns = Math.max(1, Math.min(12, Number(data.columns) || 2));
  el.style.gridTemplateColumns = "repeat(" + columns + ",minmax(0,1fr))";
  el.style.gap = (data.gap ?? 14) + "px";
  const items = (data.items ?? []) as Obj[];
  el.style.gridTemplateRows =
    "repeat(" + Math.ceil(items.length / columns) + ",minmax(0,1fr))";
  items.forEach((item, i) => {
    const cell = document.createElement("figure");
    cell.dataset.item = item.id;
    const label = document.createElement("strong");
    label.textContent =
      data.numbering === "number"
        ? String(i + 1)
        : String.fromCharCode(65 + (i % 26));
    if (data.numbering === "none") label.hidden = true;
    const cap = document.createElement("figcaption");
    const st = { ...o.style, ...item.style };
    if (st.captionText === item.caption && st.captionRich)
      cap.innerHTML = rich(st.captionRich);
    else cap.textContent = item.caption || "";
    cap.hidden = st.captionPosition === "hidden";
    if (st.captionPosition === "top") cap.style.order = "-1";
    if (st.captionColor) cap.style.color = st.captionColor;
    if (st.captionAlign) cap.style.textAlign = st.captionAlign;
    if (st.captionSize) cap.style.fontSize = st.captionSize + "px";
    if (st.captionGap != null) cell.style.gap = Number(st.captionGap) + "px";
    cell.append(
      photo(
        {
          "x-assetId": item.assetId,
          "x-alt": item.alt,
          "x-fit": item.fit,
          "x-crop": item.crop,
          "x-mask": item.mask,
          style: st,
        },
        assets,
      ),
      label,
      cap,
    );
    el.append(cell);
  });
  return el;
}
// Rich media have a different structure to editable TipTap text. Recreate
// the face only when the underlying content (or its dimensions) changes.
export function mediaKey(o: Obj, content: string, back: boolean) {
  if (back || !o["x-kind"]) return "text:" + content;
  return JSON.stringify([
    o["x-kind"],
    content,
    o["x-source"],
    o["x-language"],
    o["x-codeLines"],
    o["x-assetId"],
    o["x-crop"],
    o["x-fit"],
    o["x-mask"],
    o["x-alt"],
    o["x-caption"],
    o["x-data"],
    o["x-dataset"],
    o["x-chartColors"],
    o.w,
    o.h,
    o.style,
  ]);
}
export function renderMedia(
  el: HTMLElement,
  o: Obj,
  content: string,
  meta: Obj,
  back = false,
  chart?: string,
) {
  const kind = back ? "" : (o["x-kind"] ?? ""),
    source = o["x-source"] ?? content,
    dataset = o["x-dataset"] as Dataset,
    config = o["x-data"] ?? {},
    assets = meta["x-assets"] ?? {};
  el.dataset.kind = kind;
  el.style.gap = "";
  el.replaceChildren();
  switch (kind) {
    case "equation":
      renderFormula(
        el,
        source,
        config.display !== false,
        config.syntax === "typst",
      );
      if (config.display !== false && config.number) {
        const label = document.createElement("span");
        label.className = "equation-number";
        label.textContent = "(" + String(config.number) + ")";
        Object.assign(label.style, {
          float: "right",
          marginLeft: "0.7em",
          fontSize: ".72em",
        });
        el.prepend(label);
      }
      break;
    case "code":
      el.append(codeBlock(o, source));
      break;
    case "image":
    case "svg":
      el.append(photo(o, assets));
      break;
    case "figure":
      el.append(figure(o, assets));
      break;
    case "table":
      if (dataset) el.append(renderTable(dataset, config, rich));
      break;
    case "chart":
      // This SVG is serialized by the Go chart painter, never taken from
      // authored element content. Keep the text and point labels selectable.
      if (chart) {
        const svg = new DOMParser().parseFromString(
          chart,
          "image/svg+xml",
        ).documentElement;
        if (
          svg.localName !== "svg" ||
          svg.namespaceURI !== "http://www.w3.org/2000/svg"
        )
          throw Error("INVALID_CHART");
        svg.setAttribute("role", "img");
        svg.setAttribute(
          "aria-label",
          o["x-alt"] ?? o["x-dataset"]?.title ?? "Chart",
        );
        el.append(document.importNode(svg, true));
      }
      break;
    case "markdown":
      el.innerHTML = rich(source, true, o.style?.mathSyntax === "typst");
      break;
    default:
      el.innerHTML = rich(content, false, o.style?.mathSyntax === "typst");
  }
  if (o["x-caption"] && !back && o.style?.captionPosition !== "hidden") {
    const caption = document.createElement("div");
    caption.className = "media-caption";
    if (o.style?.captionRich && o.style?.captionText === o["x-caption"])
      caption.innerHTML = rich(o.style.captionRich);
    else caption.textContent = String(o["x-caption"]);
    const st = o.style ?? {};
    if (
      st.captionSize != null ||
      st.captionGap != null ||
      st.captionPosition != null ||
      st.captionColor != null ||
      kind === "image" ||
      kind === "svg"
    ) {
      const size = Number(st.captionSize ?? (st.fontSize ?? 26) * 0.89);
      const h =
        st.captionSize != null ? size * 1.55 : (st.fontSize ?? 26) * 1.85;
      Object.assign(caption.style, {
        display: "flex",
        alignItems: "center",
        justifyContent:
          st.captionAlign === "left"
            ? "flex-start"
            : st.captionAlign === "right"
              ? "flex-end"
              : "center",
        fontWeight: String(st.captionWeight ?? 400),
        paddingTop: "0px",
        fontSize: size + "px",
        color: st.captionColor ?? st.color ?? "",
        height:
          "min(" + (st.captionSize != null ? "70%" : "36%") + "," + h + "px)",
      });
      el.style.gap = Number(st.captionGap ?? 0) + "px";
    }
    if (st.captionPosition === "top") el.prepend(caption);
    else el.append(caption);
  }
}

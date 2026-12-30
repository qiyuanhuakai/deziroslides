import type { FrameIR, PaintNode } from "./frameIR";
import type { Obj } from "./plan";
import type { Scene } from "./scene";
import type { Pane } from "./display";
import {
  officeText,
  officeTable,
  withLogicalBox,
  runStyle,
} from "./officeText";
import { chartParts, officePaths } from "./officeVector";

function mapObject(n: PaintNode, scene: Scene, layout: boolean) {
  const obj: Obj = { node: { ...n }, hints: [] as string[] };
  if (n.kind === "edge") {
    const label = scene.lines.get(n.id)?.querySelector("text");
    if (n.text && label) {
      obj.text = {
        paragraphs: [
          {
            align: "center",
            runs: [
              {
                ...runStyle(label, n.text),
                color: getComputedStyle(label).fill,
              },
            ],
          },
        ],
      };
    }
    return obj;
  }
  const atom = scene.nodes.get(n.id);
  if (!atom || !atom.firstElementChild) {
    obj.reason = "PPTX_UNMEASURED";
    return obj;
  }
  const st = getComputedStyle(atom);
  obj.node.alpha = Number(st.opacity);
  const face = atom.firstElementChild;
  if (
    (atom.style.filter && atom.style.filter !== "none") ||
    face.querySelector(".media-caption,.dzs-math,.hljs") ||
    (st.overflow === "hidden" &&
      (atom.scrollWidth > atom.clientWidth + 1 ||
        atom.scrollHeight > atom.clientHeight + 1))
  ) {
    obj.reason = "PPTX_COMPLEX_" + n.kind.toUpperCase();
    return obj;
  }
  if (n.kind === "svg" || n.kind === "image") {
    if (n.kind === "svg")
      obj.paths = officePaths(n, scene.deck.plan.document.meta);
    if (atom.querySelector("[data-movie]")) obj.hints.push("PPTX_STILL_MEDIA");
    return obj;
  }
  if (
    ![
      "shape",
      "text",
      "citation",
      "reference",
      "markdown",
      "table",
      "chart",
    ].includes(n.kind)
  )
    return obj;
  withLogicalBox(atom, (box, content) => {
    if (n.kind === "table") {
      const table = content.querySelector("table");
      if (!table) return;
      obj.table = officeTable(table, layout);
      if (
        !obj.table ||
        !n.quad ||
        !n.width ||
        !n.height ||
        Math.abs(n.quad[0][1] - n.quad[1][1]) > 0.001
      )
        return;
      const a = table.getBoundingClientRect(),
        b = box.getBoundingClientRect();
      const sx = n.box[2] / n.width,
        sy = n.box[3] / n.height;
      const x = n.box[0] + (a.left - b.left) * sx,
        y = n.box[1] + (a.top - b.top) * sy,
        w = a.width * sx,
        h = a.height * sy;
      Object.assign(obj.node, {
        width: a.width,
        height: a.height,
        box: [x, y, w, h],
        quad: [
          [x, y],
          [x + w, y],
          [x + w, y + h],
          [x, y + h],
        ],
      });
    } else if (n.kind === "chart") {
      obj.parts = chartParts(n, box);
    } else {
      if (content.querySelector("img,svg,table,pre,hr,video,canvas")) {
        obj.reason = "PPTX_RICH_TEXT";
        return;
      }
      obj.node.text = content.textContent || "";
      obj.node.style = {
        ...n.style,
        bg: st.backgroundColor,
        border: parseFloat(st.borderTopWidth) > 0 ? st.borderTopColor : "none",
        borderWidth: parseFloat(st.borderTopWidth),
      };
      if (obj.node.text.length) {
        obj.text = officeText(content, box, layout);
        if (
          n.kind === "text" &&
          content.scrollWidth <= content.clientWidth + 1 &&
          content.scrollHeight <= box.clientHeight + 1
        ) {
          const range = document.createRange();
          range.selectNodeContents(content);
          const a = range.getBoundingClientRect(),
            b = box.getBoundingClientRect();
          obj.textBounds = [
            a.left - b.left,
            a.top - b.top,
            a.right - b.left,
            a.bottom - b.top,
          ];
        }
        if (
          layout &&
          obj.text.paragraphs.some((p: Obj) => p.runs.some((r: Obj) => r.break))
        )
          obj.hints.push("PPTX_MEASURED_LINES");
        if (
          content.scrollWidth > content.clientWidth + 1 ||
          content.scrollHeight > box.clientHeight + 1
        )
          obj.hints.push("CONTENT_OVERFLOW");
        if (box.dataset.fit) obj.hints.push("PPTX_AUTOFIT_MEASURED");
      }
    }
  });
  return obj;
}

export function officeSheet(
  holder: HTMLElement,
  panes: readonly Pane[],
  frames: Map<Scene, FrameIR>,
  layout: boolean,
) {
  const objects: Obj[] = [];
  const targets = new Map<string, Element>();
  const main = panes.find((p) => !p.id);
  const primary = main && frames.get(main.scene);
  const width = parseFloat(holder.style.width),
    height = parseFloat(holder.style.height);
  const background =
    primary?.background || getComputedStyle(holder).backgroundColor;
  const out: Obj = {
    version: 1,
    width,
    height,
    background,
    objects,
    sourceCount: 0,
  };
  function collect(scene: Scene, frame: FrameIR, prefix: string) {
    const collected: Obj[] = [];
    for (const n of frame.nodes) {
      const atom =
        n.kind === "edge" ? scene.lines.get(n.id) : scene.nodes.get(n.id);
      if (!atom || !atom.isConnected) continue;
      if (
        getComputedStyle(atom).mixBlendMode !== "normal" ||
        getComputedStyle(atom).backdropFilter !== "none"
      )
        out.fallback = "PPTX_BACKDROP_DEPENDENCY";
      targets.set(prefix + n.id, atom);
      try {
        collected.push(mapObject(n, scene, layout));
      } catch {
        collected.push({ node: n, reason: "PPTX_MEASUREMENT_FAILED" });
      }
    }
    return collected;
  }
  if (main && !primary) out.fallback = "PPTX_UNMEASURED";
  if (primary && main) objects.push(...collect(main.scene, primary, ""));
  const holderBox = holder.getBoundingClientRect(),
    k = holderBox.width / width;
  const box = (el: Element) => {
    const r = el.getBoundingClientRect();
    return [
      (r.left - holderBox.left) / k,
      (r.top - holderBox.top) / k,
      r.width / k,
      r.height / k,
    ];
  };
  const panels = panes
    .filter((p) => p.id)
    .map((p) => {
      const cell = p.scene.stage.closest<HTMLElement>(".compare-cell");
      return { cell, p, z: cell ? Number(cell.style.zIndex) || 0 : 0 };
    })
    .sort((a, b) => a.z - b.z);
  out.panes = [];
  for (const { cell, p } of panels) {
    if (!cell) {
      out.fallback = "PPTX_VIEW_DEPENDENCY";
      continue;
    }
    const style = getComputedStyle(cell);
    const opacity = Number(style.opacity);
    if (cell.hidden || !cell.getBoundingClientRect().width || !opacity)
      continue;
    const frame = frames.get(p.scene);
    const gap = !!p.missing && !p.missing.hidden;
    const canvas = p.scene.stage.parentElement;
    if ((!frame && !gap) || !canvas) {
      out.fallback = "PPTX_VIEW_DEPENDENCY";
      continue;
    }
    const pos = box(p.scene.stage),
      bounds = box(cell);
    const bar = cell.querySelector<HTMLElement>(".compare-head");
    const visible = (el?: HTMLElement) =>
      el &&
      !el.hidden &&
      el.offsetWidth &&
      Number(getComputedStyle(el).opacity) > 0 &&
      getComputedStyle(el).visibility !== "hidden"
        ? el.textContent || ""
        : "";
    const roles: string[][] = [];
    for (const [role, cls] of [
      ["Heading", "topic"],
      ["Title", "title"],
      ["Body", "line"],
      ["Caption", "caption"],
    ]) {
      for (const node of cell.querySelectorAll<HTMLElement>(".column-" + cls)) {
        const text = visible(node);
        if (text) roles.push([role, text]);
      }
    }
    out.panes.push({
      pane: {
        id: p.id,
        sceneId: p.sid,
        title: p.name?.textContent || p.id,
        caption: visible(p.caption),
        accent: style.getPropertyValue("--lane").trim(),
        description: visible(p.dynamic?.line),
        box: bounds,
        clip: box(canvas),
        pose: [pos[0], pos[1], pos[2] / p.scene.deck.width],
        head: bar && !bar.classList.contains("custom-head") ? box(bar)[3] : 0,
        fontSize: parseFloat(style.fontSize),
        opacity,
        summary: p.dynamic?.line && visible(p.dynamic.line) ? 1 : 0,
        missing: gap,
        roles,
      },
      step: frame?.step ?? 0,
      background: frame?.background || style.backgroundColor,
      objects:
        frame && !gap
          ? collect(p.scene, frame, "view/" + p.id + "/object/")
          : [],
    });
  }
  // Switch visibility only. Removing siblings would change responsive layout
  // or cause image/font reflow while we isolate a transparent dependency.
  const sheet = document.createElement("style");
  sheet.textContent =
    "html[data-dzs-isolate],html[data-dzs-isolate] body.delivery,html[data-dzs-isolate] .delivery #app,html[data-dzs-isolate] .delivery .sheet{background:transparent!important}html[data-dzs-isolate] .sheet,html[data-dzs-isolate] .sheet *{visibility:hidden!important}html[data-dzs-isolate] .sheet [data-dzs-paint],html[data-dzs-isolate] .sheet [data-dzs-paint] *{visibility:visible!important}";
  holder.append(sheet);
  let last: Element | undefined;
  Object.assign(window, {
    dzsIsolate: async (id: string) => {
      last?.removeAttribute("data-dzs-paint");
      last = targets.get(id);
      if (id && !last) return false;
      last?.setAttribute("data-dzs-paint", "");
      document.documentElement.toggleAttribute("data-dzs-isolate", !!id);
      void holder.offsetWidth;
      await new Promise<void>((resolve) =>
        requestAnimationFrame(() => resolve()),
      );
      return true;
    },
  });
  return out;
}

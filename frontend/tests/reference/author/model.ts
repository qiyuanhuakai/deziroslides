import type { Obj } from "../plan";
import {
  actions,
  styles,
  type Kind,
  type MotionAction as Action,
  type Style,
} from "../../../engine/motion/types";

import { planSteps, type Row } from "./stops";
export { planSteps, type Row };
// The VM is per request. The host supplies the ID namespace and the
// paragraph keys computed by the native rich-text layout.
let namespace = "",
  serial = 0;
export function beginBuild(value: string) {
  namespace = value;
  serial = 0;
}
function uid(kind: string) {
  return kind + "_" + namespace + "_" + ++serial;
}
function paragraphKeys(o: Obj, levels: boolean): string[] {
  return levels ? o.nativeLevels : o.nativeParagraphs;
}

export const kinds = Object.keys(actions) as Kind[];
export const label = (k: Kind, lang: string) =>
  actions[k]?.[lang === "en" ? "en" : "zh"] ?? k;
export const desc = (o?: Obj) =>
  String(
    o?.name ||
      o?.title ||
      o?.content ||
      o?.text ||
      o?.label ||
      o?.alt ||
      o?.caption ||
      o?.id ||
      "",
  )
    .replace(/<[^>]*>/g, " ")
    .trim()
    .slice(0, 52);
export const simple = (k: Kind) =>
  ["entry", "exit", "emphasis"].includes(actions[k].group) ||
  [
    "count",
    "rows",
    "columns",
    "rowHighlight",
    "grow",
    "line",
    "trace",
    "write",
  ].includes(k);
export const suitable = (o: Obj | undefined, k: Kind) => {
  const type = o?.type ?? "";
  if (k.startsWith("camera.") || k === "layout" || k === "keyframes")
    return true;
  if (!o) return false;
  if (["rows", "columns", "rowHighlight"].includes(k))
    return ["table", "chart"].includes(type);
  if (["grow", "line", "max", "dataMorph"].includes(k))
    return type === "chart" || (type === "table" && k === "dataMorph");
  if (["levels", "paragraphs", "dim", "count", "underline"].includes(k))
    return ["text", "markdown", "shape", "equation", "code"].includes(type);
  if (["magnify", "compare"].includes(k))
    return ["image", "svg", "figure"].includes(type);
  if (k === "shapePath")
    return type === "shape" && ["freeform", "polyline"].includes(o.shape);
  if (k === "flow") return type === "edge";
  if (type === "edge")
    return ["trace", "fade", "fadeOut", "particles", "glow", "color"].includes(
      k,
    );
  if (type === "group")
    return [
      "unfold",
      "reflow",
      "float",
      "fade",
      "fadeOut",
      "pulse",
      "collapse",
      "path",
      "follow",
    ].includes(k);
  return true;
};
export function rows(scene: Obj): Row[] {
  return scene.steps.flatMap((s: Obj) =>
    (s.motion ?? []).map((a: Action, i: number) => ({
      step: s.id,
      name: s.title || s.id,
      fixed:
        !s.autoMotion ||
        s.ops.length > 0 ||
        !!s.note ||
        s.advanceMs != null ||
        s.minDurationMs != null ||
        Object.keys(s).some((k) => k.startsWith("x-")) ||
        scene.stages?.some((st: Obj) => st.stepId === s.id) ||
        scene.events?.some((e: Obj) => e.on?.stepId === s.id),
      action: {
        ...a,
        trigger:
          a.trigger ??
          (i
            ? a.at === "<<"
              ? "with"
              : "after"
            : s.enter
              ? "enter"
              : "click"),
      },
    })),
  );
}
export const command = (scene: string, list: Row[]) => ({
  type: "set_motion",
  scene_id: scene,
  replace: true,
  steps: planSteps(list),
});
export function defaults(doc: Obj, object: Obj | undefined, action: Obj): Obj {
  const slide = doc.slides.find((s: Obj) => s.sceneId === doc.scene.id);
  const data: Obj = {};
  for (const v of [
    doc.meta.motionStyle,
    slide?.motionStyle,
    doc.scene.motionStyle,
    object?.motionStyle,
    action,
  ]) {
    if (!v) continue;
    if (v.locked) for (const k of Object.keys(data)) delete data[k];
    for (const [key, value] of Object.entries(v))
      if (value !== undefined) data[key] = value;
  }
  const style = (data.style ?? "Academic") as Style;
  return { ...styles[style], style, ...data };
}
export function makeRows(
  kind: Kind,
  ids: string[],
  objects: Obj[],
  lang: string,
  auto: boolean,
  previous: Row[],
  scene: Obj,
  doc: Obj,
): Row[] {
  const targets = ids.filter((id) => objects.some((o) => o.id === id));
  const o = objects.find((o) => o.id === targets[0]);
  const others = objects.filter(
    (o) => !targets.includes(o.id) && o.type !== "edge",
  );
  const name = label(kind, lang);
  const create = (extra: Obj = {}): Row => ({
    step: uid("anim"),
    name,
    action: {
      kind,
      targets: [...targets],
      version: 1,
      trigger: "click",
      id: uid("fx"),
      ...extra,
    },
  });
  const v = doc.meta.viewport ?? { width: 1280, height: 720 };
  const x = o?.x ?? 0,
    y = o?.y ?? 0;
  const result: Obj = {};
  if (["levels", "paragraphs"].includes(kind) && o && !auto)
    return paragraphKeys(o, kind === "levels").map((partKey) =>
      create({ partKey }),
    );
  if (["rows", "columns"].includes(kind) && o && !auto) {
    const d = doc.datasets?.find((d: Obj) => d.id === o.datasetId);
    const records: Obj[] = kind === "rows" ? d?.rows : d?.columns;
    if (records?.length)
      return records.map((p) =>
        create({ [kind === "rows" ? "rowId" : "columnId"]: p.id }),
      );
  }
  if (["rows", "columns", "paragraphs", "levels"].includes(kind))
    Object.assign(result, { durationMs: 1000, staggerMs: 130 });
  if (
    [
      "magnify",
      "compare",
      "spotlight",
      "pulse",
      "glow",
      "indicate",
      "surround",
      "rowHighlight",
      "underline",
      "color",
      "dim",
    ].includes(kind)
  )
    result.durationMs = 580;
  if (kind === "compare" && ids.length > 1) {
    result.to = ids[1];
    result.targets = [ids[0]];
  }
  if ((kind === "spotlight" && o?.type === "image") || kind === "magnify") {
    result.rect = {
      x: (o?.w ?? 1) * 0.25,
      y: (o?.h ?? 1) * 0.25,
      w: (o?.w ?? 1) * 0.5,
      h: (o?.h ?? 1) * 0.5,
    };
    result.durationMs = 1400;
  }
  if (kind === "count") {
    const text = desc({ ...o, name: "" }).match(/-?\d+(?:\.\d+)?/);
    if (text)
      Object.assign(result, {
        value: Number(text[0]),
        precision: text[0].split(".")[1]?.length ?? 0,
      });
  }
  if (kind === "dataMorph") {
    const last = previous
      .filter(
        (r) =>
          r.action.kind === "dataMorph" && r.action.targets.includes(o?.id),
      )
      .at(-1);
    const from = last?.action.form ?? (o?.type === "table" ? "table" : "cards");
    Object.assign(result, {
      fromForm: from,
      form: from === "bars" ? "radial" : "bars",
      durationMs: 1000,
      ease: "smoother",
    });
  }
  if (
    ["transform", "match", "split", "merge", "copyTransform"].includes(kind)
  ) {
    const dest =
      targets.length > 1 && kind !== "merge"
        ? targets.slice(1)
        : others.slice(0, kind === "split" ? 2 : 1).map((o) => o.id);
    if (kind === "merge" && targets.length > 2) {
      result.to = targets.at(-1);
      result.targets = targets.slice(0, -1);
    } else if (dest.length) {
      result.targets = kind === "merge" ? targets : [targets[0]];
      result.to = kind === "split" ? dest : dest[0];
    } else result.rect = { x: x + 80, y: y + 40, w: o?.w ?? 1, h: o?.h ?? 1 };
    result.match = kind === "match" && o?.type === "text" ? "word" : "identity";
    result.durationMs = 700;
  }
  if (kind === "follow") {
    result.followId = targets[1] ?? others[0]?.id;
    const dest = objects.find((o) => o.id === result.followId);
    result.targets = [targets[0]];
    result.origin = { x: x - (dest?.x ?? 0), y: y - (dest?.y ?? 0) };
  }
  if (kind === "keyframes") {
    const start = targets.length
      ? (o?.opacity ?? 1)
      : (scene.base?.camera?.zoom ?? 1);
    const peak = targets.length
      ? start > 0.5
        ? 0.25
        : 1
      : Math.min(128, start * 1.4);
    return [
      create({
        property: targets.length ? "opacity" : "camera.zoom",
        ease: "linear",
        durationMs: 800,
        keys: [
          { t: 0, value: start, ease: "smooth" },
          { t: 0.5, value: peak, ease: "smooth" },
          { t: 1, value: start },
        ],
      }),
    ];
  }
  if (kind === "shapePath") {
    const raw = o?.appearance?.geometry ?? o?.["x-appearance"]?.geometry;
    const points =
      raw?.points ??
      (o?.shape === "polyline"
        ? [
            { x: 0, y: 0.85 },
            { x: 0.26, y: 0.19 },
            { x: 0.65, y: 0.78 },
            { x: 1, y: 0.15 },
          ]
        : [
            { x: 0, y: 0.85, outX: 0.07, outY: 0.15 },
            { x: 0.48, y: 0.5, inX: 0.32, inY: 0, outX: 0.65, outY: 1 },
            { x: 1, y: 0.15, inX: 0.9, inY: 0.8 },
          ]);
    const closed = !!raw?.closed;
    const next = points.map((p: Obj) => {
      const q = { ...p };
      for (const key of ["x", "inX", "outX"])
        if (typeof q[key] === "number") q[key] = 0.5 + (q[key] - 0.5) * 0.72;
      return q;
    });
    return [
      create({
        targets: [targets[0]],
        ease: "linear",
        durationMs: 1200,
        shapeKeys: [
          { t: 0, points, closed },
          { t: 1, points: next, closed },
        ],
      }),
    ];
  }
  if (kind === "path")
    Object.assign(result, {
      path: [
        { x, y },
        { x: x + 80, y: y - 52 },
        { x: x + 160, y: y + 52 },
        { x: x + 240, y },
      ],
      durationMs: 800,
    });
  if (["unfold", "reflow"].includes(kind)) {
    if (o?.type === "group" && targets.length === 1)
      result.targets = objects
        .filter((el) => el.parentId === o.id)
        .map((el) => el.id);
    result.axis = kind === "unfold" ? "z" : "x";
    result.spacing = 96;
  }
  if (kind === "mask") result.effect = "ellipse";
  if (kind === "layout") {
    const last = previous.filter((r) => r.action.kind === "layout").at(-1);
    Object.assign(result, {
      targets: [],
      fromLayout: last?.action.layout ?? scene.viewLayout?.layout ?? "grid",
      layout: "focus",
      viewIds: scene.views?.map((v: Obj) => v.id),
      durationMs: 740,
      ease: "smoother",
    });
  }
  if (kind.startsWith("camera.")) {
    if (
      ![
        "camera.focus",
        "camera.track",
        "camera.orbit",
        "camera.depth",
      ].includes(kind)
    )
      result.targets = [];
    if (
      kind === "camera.move" ||
      (!targets.length && ["camera.focus", "camera.track"].includes(kind))
    )
      result.camera = { x: v.width / 2, y: v.height / 2, zoom: 1.32 };
    result.durationMs = 760;
    result.ease = "smoother";
  }
  if (kind === "particles")
    Object.assign(result, {
      seed: 1,
      count: 48,
      trail: 0.06,
      rate: 1,
      durationMs: 1600,
    });
  if (kind === "flow")
    Object.assign(result, { dash: 8, rate: 1, durationMs: 1300 });
  return [create(result)];
}
export function amend(list: Row[], ids: string[], data: Obj) {
  return list.map((r) =>
    ids.includes(r.action.id) && (!r.action.locked || data.locked === false)
      ? { ...r, action: { ...r.action, ...data } }
      : r,
  );
}
export function orderByReading(objects: Obj[]) {
  return objects
    .filter(
      (o) =>
        !o.parentId &&
        o.visible !== false &&
        !o.locked &&
        !o.meta?.lockedLayout,
    )
    .sort(
      (a, b) =>
        (a.readingOrder ?? Infinity) - (b.readingOrder ?? Infinity) ||
        (a.type === "edge" ? 1 : 0) - (b.type === "edge" ? 1 : 0) ||
        (Math.abs(a.y - b.y) < 16 ? a.x - b.x : a.y - b.y) ||
        0,
    );
}
export function arrange(
  type: string,
  objects: Obj[],
  doc: Obj,
  lang: string,
  auto: boolean,
) {
  const scene = doc.scene;
  const result: Row[] = [];
  for (const o of orderByReading(objects)) {
    const kind: Kind =
      o.type === "edge"
        ? "trace"
        : o.type === "chart"
          ? o.data?.chartType === "line"
            ? "line"
            : "grow"
          : o.type === "table"
            ? "rows"
            : ["image", "svg", "figure"].includes(o.type)
              ? type === "visual"
                ? "reveal"
                : "fade"
              : ["text", "markdown"].includes(o.type)
                ? o.role === "title" || !result.length
                  ? "float"
                  : type === "points"
                    ? "paragraphs"
                    : "fade"
                : type === "flow"
                  ? "wipe"
                  : "fade";
    result.push(...makeRows(kind, [o.id], objects, lang, auto, [], scene, doc));
    if (
      type === "data" &&
      ["text", "markdown"].includes(o.type) &&
      o.role !== "title" &&
      o.content
    )
      result.push(
        ...makeRows("underline", [o.id], objects, lang, auto, [], scene, doc),
      );
  }
  return result;
}

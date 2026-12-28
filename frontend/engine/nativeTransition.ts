import type { Frame, Obj, Plan } from "./plan";
import type { Projection } from "./project";
import type { FrameIR } from "./frameIR";

// Built once by the same Deck that resolved IDs, group membership, cues,
// matching and cameras. The native loop only interpolates these resolved
// corners and values. Keep interactive, moving routes and generated geometry on
// the full evaluator.
export type TransitionEnds = {
  from?: Map<string, Projection>;
  to?: Map<string, Projection>;
};

function pairValues(a: Obj, b: Obj) {
  const numbers = [],
    colors = [];
  for (const key of Object.keys(b)) {
    const from = a[key],
      to = b[key];
    if (from === to) continue;
    if (typeof from === "number" && typeof to === "number")
      numbers.push({ key, from, to });
    else if (
      typeof from === "string" &&
      from.startsWith("#") &&
      typeof to === "string" &&
      to.startsWith("#")
    )
      colors.push({ key, from, to });
  }
  return { numbers, colors };
}

export function transitionRecipe(
  plan: Plan,
  i: number,
  frame: Frame,
  result: FrameIR,
  ends: TransitionEnds,
) {
  const m = frame.mix;
  if (
    !m ||
    !ends.from ||
    !ends.to ||
    m.ratio !== 0.5 ||
    (m.mode !== "morph" && m.mode !== "fade") ||
    m.dx ||
    m.dy ||
    frame.parallax ||
    [...frame.fx.keys()].some(
      (id) => frame.state.elements[id]?.type !== "edge",
    ) ||
    !plan.stops
  )
    return;
  const indices = new Map<string, number>();
  const wires = new Set(
    result.nodes.filter((n) => n.kind === "edge").map((n) => n.id),
  );
  for (const id of frame.state.order) {
    const o = frame.state.elements[id];
    if (o.type === "group") continue;
    // An unmatched endpoint has constant corners throughout a fade or
    // morph. Reuse the midpoint route only if neither end is moving.
    // The engine omits invisible wires (e.g. a hidden endpoint).
    if (o.type === "edge") {
      if (
        m.pairs.has(id) ||
        m.pairs.has(o.from) ||
        m.pairs.has(o.to) ||
        !frame.fx.has(id) ||
        frame.motion?.has(id)
      )
        return;
      if (wires.has(id)) indices.set(id, indices.size);
      continue;
    }
    // crossPage carries an unmatched table's motion from a fixed
    // endpoint. Preserve its exact cells and any dataset presentation.
    const table = o["x-kind"] === "table" && !m.pairs.has(id);
    if (
      (o.type !== "shape" && o.type !== "text") ||
      (o["x-kind"] && o["x-kind"] !== "image" && !table) ||
      o["x-crop"] ||
      o["x-appearance"] ||
      o["x-slice"] ||
      o["x-semanticZoom"] ||
      (o["x-dataset"] && !table) ||
      (o["x-data"] && !table) ||
      o["x-anchor"] ||
      o["x-mask"] ||
      o.backContent ||
      o["x-timeFields"]
    )
      return;
    const a = ends.from.get(m.pairs.get(id) ?? m.prev.get(id) ?? "");
    const b = ends.to.get(id);
    if ((!a && !b) || (a?.alpha ?? 0) < 0 || (b?.alpha ?? 0) < 0) return;
    if ((a?.alpha ?? 0) > 0 || (b?.alpha ?? 0) > 0)
      indices.set(id, indices.size);
  }
  if (indices.size !== result.nodes.length) return;
  // Matching depths can become exactly equal between the two endpoints.
  // Stable sorts must break those ties by paint order, not midpoint depth.
  result.nodes.sort((a, b) => indices.get(a.id)! - indices.get(b.id)!);
  const rows = [];
  for (const n of result.nodes) {
    const old = m.pairs.get(n.id);
    const a = ends.from.get(old ?? m.prev.get(n.id) ?? "");
    const b = ends.to.get(n.id);
    if (!indices.has(n.id) || n.back || n.geometry) return;
    if (n.kind === "edge") {
      const opacity = frame.state.elements[n.id].opacity ?? 1;
      rows.push({ alphas: m.prev.has(n.id) ? [opacity, 0] : [0, opacity] });
      continue;
    }
    const alphas = [a?.alpha ?? 0, b?.alpha ?? 0];
    if (!old) {
      rows.push({ alphas });
      continue;
    }
    const from = m.from.elements[old],
      to = m.to.elements[n.id];
    if (
      !a ||
      !b ||
      !from ||
      !to ||
      !(from.w > 0 && from.h > 0 && to.w > 0 && to.h > 0)
    )
      return;
    rows.push({
      alphas,
      pair: {
        order: indices.get(n.id),
        fixed: !!to["x-screenFixed"],
        from: { corners: a.corners, depth: a.depth, w: from.w, h: from.h },
        to: { corners: b.corners, depth: b.depth, w: to.w, h: to.h },
        ...pairValues(from.style ?? {}, to.style ?? {}),
        match:
          from.type === "text" &&
          !from["x-kind"] &&
          (from.content !== to.content || from.text !== to.text),
      },
    });
  }
  return {
    rows,
    from: plan.stops[i - 1]?.background || "#ffffff",
    to: plan.stops[i]?.background || "#ffffff",
  };
}

import type { Deck, Obj } from "./plan";

// Match metadata and camera validation belong to the scene, regardless
// of which rendering target the inspector requested.
export function frameMatches(deck: Deck, step: number) {
  const matches: Obj[] = [];
  const trans = deck.plan.steps[step - 1]?.transition;
  if (trans?.type === "morph" && step > 0) {
    const { pairKeys } = deck.boundary(step, trans);
    for (const [to, from] of pairKeys)
      matches.push({ from, to, kind: "morph" });
  }
  for (const track of deck.plan.steps[step - 1]?.motion ?? []) {
    const { id, kind, targets, to, match, pairs } = track.spec;
    if (to)
      matches.push({
        id,
        kind,
        targets,
        to,
        match,
        pairs,
        start: track.start,
        end: track.end,
      });
  }

  return matches;
}

export function checkCamera(deck: Deck, options: Obj) {
  if (options.camera) {
    const camera = { ...deck.plan.base.camera };
    for (const [k, v] of Object.entries(options.camera)) {
      if (
        !Object.hasOwn(camera, k) ||
        typeof v !== "number" ||
        !Number.isFinite(v)
      )
        throw Error("INVALID_CAMERA");
      camera[k] = v;
    }
    if (camera.zoom <= 0 || camera.perspective < 100)
      throw Error("INVALID_CAMERA");
  }
}

import type { Obj } from "../../engine/plan";
export type Pair = {
  slideId: string;
  from: string;
  to: string;
  disabled?: boolean;
};
export type Suggestion = {
  from: string;
  to: string;
  score: number;
  stable: boolean;
  ambiguous: boolean;
};
const key = (s: Obj) => s.continuityId ?? s["x-continuityId"];
const count = (items: Obj[], value: string) =>
  items.filter((o) => key(o) === value).length;
export const compatible = (a: Obj, b: Obj) =>
  a.type === b.type &&
  a.type !== "edge" &&
  a.shape === b.shape &&
  (a.type !== "image" || a.assetId === b.assetId);
function confidence(a: Obj, b: Obj) {
  // Human-readable names only label the UI. They never imply identity.
  const text = (v: Obj) =>
    String(v.text ?? v.content ?? "")
      .replace(/\s+/g, " ")
      .trim();
  const same =
    (!!text(a) && text(a) === text(b)) ||
    (a.assetId && a.assetId === b.assetId);
  const width = Math.max(1, a.w || 0, b.w || 0),
    height = Math.max(1, a.h || 0, b.h || 0);
  const distance = Math.hypot((a.x - b.x) / 1280, (a.y - b.y) / 720);
  const dimensions = Math.min(
    1,
    Math.abs((a.w ?? 0) - (b.w ?? 0)) / width +
      Math.abs((a.h ?? 0) - (b.h ?? 0)) / height,
  );
  return Math.round(
    100 *
      (0.18 +
        0.43 * Number(!!same) +
        0.2 * (1 - dimensions) +
        0.18 * (1 - Math.min(1, distance || 0))),
  );
}
export function suggestions(source: Obj[], dest: Obj[]): Suggestion[] {
  return source.flatMap((a) => {
    const candidates = dest
      .filter((b) => compatible(a, b))
      .map((b) => {
        const stable =
          !!key(a) &&
          key(a) === key(b) &&
          count(source, key(a)) === 1 &&
          count(dest, key(a)) === 1;
        return {
          from: a.id,
          to: b.id,
          stable,
          score: stable ? 100 : confidence(a, b),
          ambiguous: false,
        };
      })
      .sort((a, b) => b.score - a.score);
    if (!candidates.length) return [];
    const first = candidates[0];
    first.ambiguous =
      !!candidates[1] && !first.stable && first.score - candidates[1].score < 8;
    return [first];
  });
}
export function resolved(
  raw: Pair[],
  offers: Suggestion[],
  source: Obj[],
  dest: Obj[],
) {
  const chosen = new Map<string, string>(),
    taken = new Set<string>();
  for (const p of raw) {
    const a = source.find((o) => o.id === p.from),
      b = dest.find((o) => o.id === p.to);
    if (!a || !b || p.disabled || !compatible(a, b) || taken.has(p.to))
      continue;
    chosen.set(p.from, p.to);
    taken.add(p.to);
  }
  for (const s of offers)
    if (s.stable && !raw.some((p) => p.from === s.from) && !taken.has(s.to)) {
      chosen.set(s.from, s.to);
      taken.add(s.to);
    }
  return chosen;
}

import type { Obj } from "../engine/plan";

export function atMode(at: number | string | undefined): [string, number] {
  if (at === undefined) return ["atEnd", 0];
  if (typeof at === "number") return ["at", at];
  if (at === "<") return ["afterPrev", 0];
  if (at === "<<") return ["withPrev", 0];
  return [
    at.startsWith("<<") ? "delayStart" : "delayEnd",
    Number(at.split("+=")[1]),
  ];
}
export function timing(mode: string, delay: number) {
  switch (mode) {
    case "at":
      return delay;
    case "afterPrev":
      return "<";
    case "withPrev":
      return "<<";
    case "delayStart":
      return "<<+=" + delay;
    case "delayEnd":
      return "+=" + delay;
  }
}
export function sequenceMove(ops: Obj[], from: number, to: number) {
  if (
    from < 0 ||
    from >= ops.length ||
    to < 0 ||
    to >= ops.length ||
    from === to
  )
    return ops;
  const rows = ops.slice();
  rows.splice(to, 0, rows.splice(from, 1)[0]);
  if (rows === ops || !String(rows[0].at).startsWith("<")) return rows;
  // The first action has no preceding track. Anchor its retained delay at 0.
  rows[0] = { ...rows[0], at: atMode(rows[0].at)[1] };
  return rows;
}

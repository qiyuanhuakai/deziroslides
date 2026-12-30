import type {
  MotionAction as Action,
  MotionStep,
} from "../../../engine/motion/types";
export type Row = {
  step: string;
  name: string;
  fixed?: boolean;
  action: Action;
};
export function planSteps(rows: Row[]): MotionStep[] {
  const groups: MotionStep[] = [],
    seen = new Set<string>();
  let last: MotionStep | undefined;
  for (const row of rows) {
    const a = { ...row.action },
      enter = a.trigger === "enter";
    const fixed = row.fixed && groups.find((s) => s.id === row.step);
    const chain =
      !row.fixed &&
      last &&
      ["with", "after"].includes(a.trigger ?? "") &&
      (!row.step ||
        !last.id ||
        !rows.some((v) => v.fixed && v.step === last?.id));
    let g =
      fixed || (chain ? last : enter ? groups.find((s) => s.enter) : undefined);
    if (!g) {
      let id = row.step || "stop_" + a.id;
      if (seen.has(id)) id = "stop_" + a.id;
      if (!row.fixed && a.trigger !== "enter") a.trigger = "click";
      if (a.at === "<" || a.at === "<<") delete a.at;
      seen.add(id);
      g = { id, title: row.name, actions: [], enter };
      if (enter) groups.unshift(g);
      else groups.push(g);
    } else if (enter) a.trigger = "with";
    g.actions.push(a);
    last = g;
  }
  return groups;
}

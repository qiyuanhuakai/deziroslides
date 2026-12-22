import type { Plan } from "../engine/plan";

// A step without its own note inherits only the base note of this slide.
export function noteAt(plan: Plan, index: number): string | undefined {
  const read = (i: number) =>
    i === 0
      ? plan.document.meta["x-baseNote"]
      : plan.document.steps[i - 1]?.note;
  const step = read(index);
  if (step?.trim()) return step;
  const base = index - (plan.stops?.[index]?.stepIndex ?? index);
  return read(base) ?? step;
}

import type { Obj, Plan, State, Timeline } from "./plan";

export type Formula = {
  source: string;
  display: boolean;
  typst: boolean;
};

// Both the inline renderer and the first-use preparation must interpret a
// syntax override the same way. The caller supplies one delimited token.
export function inlineFormula(token: string, typst: boolean): Formula {
  const display = token.startsWith("$$");
  const body = display ? token.slice(2, -2) : token.slice(1, -1);
  const prefix = /^\s*(typst|latex)\s*:/i.exec(body);
  return {
    source: prefix ? body.slice(prefix[0].length) : body,
    display,
    typst: prefix ? prefix[1].toLowerCase() === "typst" : typst,
  };
}

function candidate(o: Obj | undefined): Formula | undefined {
  if (!o) return;
  const kind = o["x-kind"];
  if (kind === "equation") {
    const source = o["x-source"] ?? o.content;
    if (
      typeof source === "string" &&
      source.length > 0 &&
      source.length <= 1024
    )
      return {
        source,
        typst: o["x-data"]?.syntax === "typst",
        display: o["x-data"]?.display !== false,
      };
  } else if ((!kind || kind === "markdown") && typeof o.content === "string") {
    // Inline markup still goes through the normal sanitizer and rendering
    // path. This hint is optional, and never reads tables, notes or scripts.
    const token = /\$\$[^$]+\$\$|\$[^$\n]+\$/.exec(
      o.content.slice(0, 1024),
    )?.[0];
    if (token && !token.includes("<"))
      return inlineFormula(token, o.style?.mathSyntax === "typst");
  }
}

// Look only at public projected objects. Numeric motion tracks and media
// can account for most bytes in a presentation. Never walk their contents.
export function firstFormula(plan: Plan): Formula | undefined {
  function state(base?: State): Formula | undefined {
    if (!base) return;
    for (const id of base.order ?? []) {
      const f = candidate(base.elements[id]);
      if (f) return f;
    }
  }
  function steps(list: Timeline[]): Formula | undefined {
    for (const step of list) {
      const f = state(step.transition?.base);
      if (f) return f;
      for (const track of step.tracks ?? []) {
        const item = candidate(track.patch);
        if (item) return item;
      }
      if (step.span) {
        const nested = steps(step.span);
        if (nested) return nested;
      }
    }
  }
  return state(plan.base) ?? steps(plan.steps);
}

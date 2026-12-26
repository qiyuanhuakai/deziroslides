import phrases from "../internal/ui/strings.json" with { type: "json" };
import type { CanvasTheme } from "./engine/protocol";
import type { Obj } from "./engine/plan";
export const translate = (lang: string) => (key: string) =>
  (phrases as Obj)[key]?.[lang === "en" ? 1 : 0] ?? key;

export function theme(palette: CanvasTheme) {
  return {
    "--bg": palette.background,
    "--panel": palette.surface,
    "--ink": palette.text,
    "--muted": palette.muted,
    "--accent": palette.accent,
    "--selected": palette.selected,
    "--border": palette.border,
    "--radius": palette.radius + "px",
    "--blur": palette.blur + "px",
    ...palette.tools,
  };
}

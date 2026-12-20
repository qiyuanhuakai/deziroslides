import phrases from "../internal/ui/strings.json";
import palettes from "../internal/ui/themes.json";
import { Obj } from "./engine/plan";
export const translate = (lang: string) => (key: string) =>
  (phrases as Obj)[key]?.[lang === "en" ? 1 : 0] ?? key;
export function theme({ material, dark }: Obj) {
  const [bg, panel, accent, selected, radius, opacity] =
    (palettes as Obj)[material] ?? palettes.flat;
  return {
    "--bg": dark ? "#171c28" : bg,
    "--panel": dark ? "#222939" : panel,
    "--ink": dark ? "#e8ecf8" : "#263754",
    "--accent": dark ? "#93acff" : accent,
    "--selected": dark ? "#304264" : selected,
    "--radius": radius + "px",
    "--alpha": opacity / 255,
  };
}

// Slide geometry and document styles stay in CSS pixels regardless of DPI.
export function fontUnits(preference?: string) {
  const unit = preference === "pt" ? "pt" : "px";
  const fromPx = (px: number) =>
    unit === "pt" ? Math.round(px * 0.75 * 1e6) / 1e6 : px;
  const toPx = (value: number) =>
    unit === "pt" ? Math.round(((value * 4) / 3) * 1e6) / 1e6 : value;
  return { unit, fromPx, toPx };
}

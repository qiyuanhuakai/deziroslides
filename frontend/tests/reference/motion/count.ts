import type { MotionFrame } from "../../../engine/motion/types";

export function countText(text: string, r: number, m: MotionFrame) {
  return text.replace(
    /(<[^>]*>)|([-+−]?\d[\d,]*(?:\.\d+)?)/g,
    (original, tag, number) => {
      if (tag || r >= 1) return original;
      const value = Number(number.replace("−", "-").replaceAll(",", ""));
      if (!Number.isFinite(value)) return original;
      const digits = m.a.precision ?? number.split(".")[1]?.length ?? 0;
      const v = (m.a.fromValue ?? 0) * (1 - r) + value * r;
      return number.includes(",")
        ? v.toLocaleString("en-US", {
            minimumFractionDigits: digits,
            maximumFractionDigits: digits,
          })
        : v.toFixed(Math.min(18, digits));
    },
  );
}

import { useEffect, useRef, useState, type PointerEvent } from "react";
import { Check } from "./dataset";
import { Dialog } from "./dialog";
import { translate } from "../i18n";
import type { View } from "../bridge";
import "./guides.css";
type Guide = { axis: "x" | "y"; value: number };
export function useGuides(view: View) {
  const local = useRef(new Map<string, Guide[]>()).current;
  const pages = (scene: string) => local.get(scene) ?? [];
  const id = view.navigator?.scene ?? "";
  const [lines, set] = useState<Guide[]>(() => pages(id)),
    [show, visible] = useState(true),
    [snap, enable] = useState(true),
    [alt, bypass] = useState(false),
    [shift, holding] = useState(false),
    [open, edit] = useState(false);
  function change(guides: Guide[]) {
    local.set(id, guides);
    set(guides);
  }
  useEffect(() => {
    set(pages(id));
  }, [id]);
  useEffect(() => {
    const control = () => edit(true),
      handle = (e: KeyboardEvent) => {
        bypass(e.altKey);
        holding(e.shiftKey);
      },
      clear = () => {
        bypass(false);
        holding(false);
      };
    window.addEventListener("edit-guide", control);
    window.addEventListener("keydown", handle, true);
    window.addEventListener("keyup", handle, true);
    window.addEventListener("blur", clear);
    return () => {
      window.removeEventListener("edit-guide", control);
      window.removeEventListener("keydown", handle, true);
      window.removeEventListener("keyup", handle, true);
      window.removeEventListener("blur", clear);
    };
  }, []);
  const t = translate(view.prefs.language);
  return {
    lines: show ? lines : [],
    show,
    snap: snap && !alt,
    shift,
    change,
    dialog: open ? (
      <Dialog view={view} title={t("editGuide")} close={() => edit(false)}>
        <Check value={show} change={visible} label={t("useGuides")} />
        <Check value={snap} change={enable} label={t("showSnap")} />
        <p className="hint">{t("rulerHint")}</p>
        <button disabled={!lines.length} onClick={() => change([])}>
          {t("removeGuides")}
        </button>
      </Dialog>
    ) : null,
  };
}
export function Guides({
  x,
  y,
  width,
  height,
  scale,
  guides,
  hint,
}: {
  x: number;
  y: number;
  width: number;
  height: number;
  scale: number;
  guides: ReturnType<typeof useGuides>;
  hint: string;
}) {
  const { lines, change } = guides;
  const [draft, set] = useState<Guide>();
  const frame = useRef<HTMLDivElement>(null);
  const dragging = useRef<{ index: number; guide: Guide } | undefined>(
    undefined,
  );
  const lineAt = (axis: Guide["axis"], e: PointerEvent) => {
    const rect = frame.current!.getBoundingClientRect();
    return {
      axis,
      value:
        Math.round(
          ((axis === "x"
            ? e.clientX - rect.left - x
            : e.clientY - rect.top - y) /
            scale) *
            10,
        ) / 10,
    };
  };
  function start(e: PointerEvent, axis: Guide["axis"], index = -1) {
    e.stopPropagation();
    if (e.button !== 0) return;
    const guide = lineAt(axis, e);
    dragging.current = { guide, index };
    (e.target as HTMLElement).setPointerCapture(e.pointerId);
  }
  function move(e: PointerEvent) {
    if (!dragging.current) return;
    const line = lineAt(dragging.current.guide.axis, e);
    if (Math.abs(line.value - dragging.current.guide.value) * scale > 2)
      set(line);
  }
  function finish() {
    if (draft && dragging.current) {
      const { index } = dragging.current;
      const next = lines.filter((_, i) => i !== index);
      if (
        draft.value >= 0 &&
        draft.value <= (draft.axis === "x" ? width : height)
      )
        next.push(draft);
      change(next);
    }
    dragging.current = undefined;
    set(undefined);
  }
  function marks(dim: number) {
    const ideal = 64 / scale,
      power = Math.pow(10, Math.floor(Math.log10(ideal)));
    const step = power * ([1, 2, 5, 10].find((n) => n * power >= ideal) ?? 10);
    const max = Math.min(1000, Math.floor((dim / step) * 5));
    return Array.from({ length: max + 1 }, (_, i) => (
      <span
        className={i % 5 ? "tick" : "tick big"}
        key={i}
        style={{ left: (i * step * scale) / 5 }}
      >
        {i % 5 ? "" : Math.round((i * step) / 5)}
      </span>
    ));
  }
  return (
    <div
      className="rulers"
      ref={frame}
      title={hint}
      onMouseDown={(e) => e.stopPropagation()}
      onPointerMove={move}
      onPointerUp={finish}
      onPointerCancel={() => {
        dragging.current = undefined;
        set(undefined);
      }}
    >
      <div className="ruler across" onPointerDown={(e) => start(e, "y")}>
        <div style={{ left: x, width: width * scale }}>{marks(width)}</div>
      </div>
      <div className="ruler down" onPointerDown={(e) => start(e, "x")}>
        <div style={{ left: y, width: height * scale }}>{marks(height)}</div>
      </div>
      {[...lines, ...(draft ? [draft] : [])].map((line, i) => (
        <div
          key={i}
          className={"guide " + line.axis}
          style={
            line.axis === "x"
              ? { left: x + line.value * scale }
              : { top: y + line.value * scale }
          }
          onPointerDown={(e) => start(e, line.axis, i)}
          onDoubleClick={() => change(lines.filter((_, j) => i !== j))}
        >
          {i === lines.length && <span>{line.value}</span>}
        </div>
      ))}
    </div>
  );
}

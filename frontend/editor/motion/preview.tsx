import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Pause, Play, RotateCcw, SkipForward } from "lucide-react";
import { Deck, type Plan, type Obj } from "../../engine/plan";
import { Scene } from "../../engine/scene";
import { Display, replay } from "../../engine/display";
import { pathAt } from "../../engine/motion/math";
import {
  clamp,
  type MotionPoint,
  type MotionAction,
} from "../../engine/motion/types";
import { IconButton } from "../toolbar";
import type { ToolProps } from "../authoring";

export type Segment = { step: number; start: number; end: number; key: string };
export function segment(
  plan: Plan,
  id: string | undefined,
  step: number,
): Segment {
  const i = id
    ? plan.steps.findIndex((s) => s.motion?.some((c) => c.spec.id === id))
    : -1;
  const index = i >= 0 ? i + 1 : Math.min(plan.steps.length, step);
  const st = plan.steps[index - 1],
    track = st?.motion?.find((t) => t.spec.id === id);
  return {
    step: index,
    start: track?.start ?? 0,
    end: track?.end ?? st?.durationMs ?? 0,
    key: id ?? "",
  };
}
export function Preview({
  tool,
  plan,
  span,
  sequence = 0,
  auto = false,
  path,
  change,
  pointKey = "path",
  onCamera,
  onTime,
}: {
  tool: ToolProps;
  plan: Plan;
  span: Segment;
  sequence?: number;
  auto?: boolean;
  path?: MotionAction;
  change?: (v: Obj) => void;
  pointKey?: string;
  onCamera?: (c: Obj) => void;
  onTime?: (ms: number) => void;
}) {
  const { t } = tool;
  const deck = useMemo(() => new Deck(plan), [plan]);
  const host = useRef<HTMLDivElement>(null),
    display = useRef<Display | undefined>(undefined);
  const box = useRef<SVGSVGElement>(null);
  const [clock, seek] = useState(span.end),
    [playing, play] = useState(false);
  const [cycle, restart] = useState(0);
  const [rect, focus] = useState<Obj | undefined>();
  const drag = useRef<{
    start: MotionPoint;
    i: number;
    pts: MotionPoint[];
  } | null>(null);
  const [ghost, edit] = useState<MotionPoint[]>();
  const w = deck.width,
    h = deck.height,
    p = ghost ?? path?.[pointKey] ?? [];
  const target = path?.targets[0] ?? "";
  const coords = () => {
    const b = display.current?.scene.geo.get(target)?.box;
    const o =
      deck.states[Math.min(span.step, deck.states.length - 1)].S.elements[
        target
      ];
    if (!o || !b || !b[2] || !b[3] || path?.kind.startsWith("camera."))
      return { x: 0, y: 0, sx: 1, sy: 1 };
    return { x: b[0], y: b[1], sx: b[2] / o.w, sy: b[3] / o.h };
  };
  const [origin, setOrigin] = useState({ x: 0, y: 0, sx: 1, sy: 1 });
  useLayoutEffect(() => {
    const root = host.current!;
    const d = new Display(new Scene(deck, root), tool.view.prefs.language);
    display.current = d;
    const size = () => d.resize(root.clientWidth / w);
    const watcher = new ResizeObserver(size);
    watcher.observe(root);
    size();
    return () => {
      watcher.disconnect();
      d.destroy();
      display.current = undefined;
    };
  }, [deck, w, tool.view.prefs.language]);
  const update = useRef(onCamera);
  update.current = onCamera;
  const position = useRef(onTime);
  position.current = onTime;
  useLayoutEffect(() => {
    const d = display.current!,
      i = span.step,
      ms = clamp(clock, 0, plan.steps[i - 1]?.durationMs ?? 0);
    let active;
    try {
      active = replay(deck, i, ms)?.explore;
    } catch {
      active = undefined;
    }
    const result = d.draw(i, ms, active);
    d.resize(host.current!.clientWidth / w);
    const value = coords();
    setOrigin((old) =>
      value.x === old.x &&
      value.y === old.y &&
      value.sx === old.sx &&
      value.sy === old.sy
        ? old
        : value,
    );
    if (result[0]) update.current?.(result[0].state.camera);
    position.current?.(ms);
  }, [deck, plan, span.step, clock, target]);
  useEffect(() => {
    const run = auto && span.end > span.start;
    seek(run ? span.start : span.end);
    play(run);
    restart((c) => c + 1);
  }, [span.key, span.start, span.end, span.step, sequence, auto]);
  useEffect(() => {
    if (!playing) return;
    let frame = 0;
    const start = performance.now(),
      offset = clock >= span.end || clock < span.start ? span.start : clock;
    const tick = (now: number) => {
      const ms = Math.min(span.end, offset + now - start);
      seek(ms);
      if (ms < span.end) frame = requestAnimationFrame(tick);
      else play(false);
    };
    frame = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(frame);
  }, [cycle, playing, span.start, span.end]);
  const range =
    path &&
    ["magnify", "spotlight", "mask", "camera.focus", "camera.track"].includes(
      path.kind,
    );
  const active = !!change && !!path && (p.length > 0 || range);
  function pt(e: React.PointerEvent) {
    const b = box.current!.getBoundingClientRect();
    return {
      x: Math.round(clamp((e.clientX - b.left) / b.width) * w),
      y: Math.round(clamp((e.clientY - b.top) / b.height) * h),
    };
  }
  function down(e: React.PointerEvent<SVGSVGElement>) {
    const node = (e.target as Element).closest("[data-handle]");
    if (!node && !range) return;
    e.currentTarget.setPointerCapture(e.pointerId);
    play(false);
    drag.current = {
      start: pt(e),
      i: Number(node?.getAttribute("data-handle") ?? -1),
      pts: p,
    };
  }
  function move(e: React.PointerEvent) {
    const g = drag.current;
    if (!g) return;
    const q = pt(e);
    if (g.i >= 0) edit(g.pts.map((v, i) => (i === g.i ? { ...v, ...q } : v)));
    else {
      const x = Math.min(g.start.x, q.x),
        y = Math.min(g.start.y, q.y);
      focus({
        x: Math.round((x - origin.x) / origin.sx),
        y: Math.round((y - origin.y) / origin.sy),
        w: Math.round(Math.abs(q.x - g.start.x) / origin.sx),
        h: Math.round(Math.abs(q.y - g.start.y) / origin.sy),
      });
    }
  }
  function done(e: React.PointerEvent) {
    if (!drag.current) return;
    drag.current = null;
    if (e.type === "pointerup") {
      if (ghost) change?.({ [pointKey]: ghost });
      if (rect && rect.w >= 3 && rect.h >= 3) change?.({ rect });
    }
    focus(undefined);
    edit(undefined);
  }
  const shown = rect ?? path?.rect;
  const line = p.length
    ? Array.from({ length: 100 }, (_, i) => {
        const v = pathAt(p, i / 99, path?.curve);
        return v.x + "," + v.y;
      }).join(" ")
    : "";
  const shownTime = clamp(clock, 0, plan.steps[span.step - 1]?.durationMs ?? 0);
  const jump = (ms: number) => {
    play(false);
    seek(ms);
  };
  return (
    <section className="motion-preview">
      <div className="motion-film" style={{ aspectRatio: w + "/" + h }}>
        <div className="motion-output" ref={host} />
        {active && (
          <svg
            ref={box}
            className="motion-guides"
            viewBox={"0 0 " + w + " " + h}
            onPointerDown={down}
            onPointerMove={move}
            onPointerUp={done}
            onPointerCancel={done}
          >
            <rect
              x={0.05 * w}
              y={0.05 * h}
              width={w * 0.9}
              height={h * 0.9}
              stroke="#95abcc"
              strokeDasharray="10 10"
              fill="none"
              strokeWidth={2}
            />
            {!!p.length && (
              <>
                <polyline
                  points={p
                    .map((pt: MotionPoint) => pt.x + "," + pt.y)
                    .join(" ")}
                  fill="none"
                  stroke="#355cd8"
                  strokeDasharray="9 6"
                  strokeWidth="3"
                />
                <polyline
                  points={line}
                  stroke="#40c9b9"
                  strokeWidth="5"
                  fill="none"
                />
                {p.map((v: MotionPoint, i: number) => (
                  <circle
                    key={i}
                    data-handle={i}
                    cx={v.x}
                    cy={v.y}
                    r={w * 0.012}
                    fill="#fff"
                    stroke={
                      i === 0
                        ? "#07836e"
                        : i === p.length - 1
                          ? "#de7137"
                          : "#355cd8"
                    }
                    strokeWidth={w * 0.004}
                  />
                ))}
              </>
            )}
            {shown && range && (
              <rect
                x={origin.x + shown.x * origin.sx}
                y={origin.y + shown.y * origin.sy}
                width={(shown.w ?? 0) * origin.sx}
                height={(shown.h ?? 0) * origin.sy}
                fill="#109aee25"
                strokeWidth="5"
                stroke="#31adfa"
              />
            )}
          </svg>
        )}
      </div>
      <div className="float motion-transport">
        <IconButton label={t("motionStart")} onClick={() => jump(span.start)}>
          <RotateCcw />
        </IconButton>
        <IconButton
          label={t(playing ? "pause" : "motionPreview")}
          disabled={span.end <= span.start}
          onClick={() => play((b) => !b)}
        >
          {playing ? <Pause /> : <Play />}
        </IconButton>
        <input
          aria-label={t("motionScrub")}
          type="range"
          min={0}
          max={plan.steps[span.step - 1]?.durationMs ?? 0}
          value={shownTime}
          onChange={(e) => jump(+e.target.value)}
        />
        <IconButton label={t("motionEnd")} onClick={() => jump(span.end)}>
          <SkipForward />
        </IconButton>
        <output>{Math.round(shownTime)} ms</output>
      </div>
      {range && <small>{t("motionFocus")}</small>}
    </section>
  );
}

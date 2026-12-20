import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { Pause, Play, StepBack, StepForward } from "lucide-react";
import { Deck, size, type Plan } from "../engine/plan";
import { Scene } from "../engine/scene";
import { IconButton } from "./toolbar";
import type { Translate } from "./controls";
import "./timeline.css";

// A transient playhead owns its own Scene. Seeking or reversing an unapplied
// draft never moves the document's active stop or records an undo command.
export function Scrubber({
  plan,
  index,
  t,
  seek,
  jump,
  initial = 1,
  autoPlay = false,
}: {
  plan: Plan;
  index: number;
  t: Translate;
  seek?: (value: number) => void;
  jump?: { ms: number };
  initial?: number;
  autoPlay?: boolean;
}) {
  const host = useRef<HTMLDivElement>(null);
  const renderer = useRef<Scene | null>(null);
  const i = Math.min(plan.steps.length, Math.max(0, index));
  const max = plan.steps[i - 1]?.durationMs || 0;
  const { width, height } = size(plan);
  const [progress, set] = useState(initial);
  const [direction, play] = useState(autoPlay ? 1 : 0);
  const cursor = useRef(progress);
  const ms = Math.round(progress * max);
  useLayoutEffect(() => {
    const node = host.current!;
    const scene = new Scene(new Deck(plan), node);
    renderer.current = scene;
    const fit = () => {
      const scale = Math.min(
        node.clientWidth / width,
        node.clientHeight / height,
      );
      scene.stage.style.transform =
        "translate(" +
        (node.clientWidth - width * scale) / 2 +
        "px," +
        (node.clientHeight - height * scale) / 2 +
        "px) scale(" +
        scale +
        ")";
    };
    const obs = new ResizeObserver(fit);
    obs.observe(node);
    fit();
    return () => {
      obs.disconnect();
      scene.destroy();
      renderer.current = null;
    };
  }, [plan, width, height]);
  useLayoutEffect(() => {
    cursor.current = progress;
    // An exact zero is the previous stop, including after an instant operation.
    if (!progress && i) renderer.current!.show(i - 1);
    else renderer.current!.show(i, i && progress < 1 && max ? ms : undefined);
  }, [progress, i, plan, max, ms]);
  useEffect(() => {
    if (!direction) return;
    const start = performance.now(),
      base = cursor.current;
    let raf = 0;
    const tick = (now: number) => {
      // A frame's timestamp can precede a click dispatched in the same frame.
      const p = max
        ? base + (Math.max(0, now - start) * direction) / max
        : direction;
      set(Math.min(1, Math.max(0, p)));
      if (direction > 0 ? p >= 1 : p <= 0) play(0);
      else raf = requestAnimationFrame(tick);
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [direction, max, i, plan]);
  useEffect(() => {
    if (jump) {
      play(0);
      set(max ? Math.max(0, Math.min(1, jump.ms / max)) : 1);
    }
  }, [jump]);
  function toggle(d: number) {
    if (direction === d) {
      play(0);
      return;
    }
    if (d === 1 && progress === 1) set(0);
    if (d === -1 && progress === 0) set(1);
    play(d);
  }
  return (
    <div className="fields motion-preview">
      <div
        className="preview-card"
        ref={host}
        style={{ aspectRatio: width + "/" + height, maxHeight: "42vh" }}
        aria-hidden
      />
      <div className="float playback-buttons">
        {seek && (
          <IconButton
            label={t("prev")}
            disabled={!i}
            onClick={() => {
              play(0);
              set(1);
              seek(i - 1);
            }}
          >
            <StepBack />
          </IconButton>
        )}
        {[-1, 1].map((d) => (
          <IconButton
            key={d}
            active={direction === d}
            disabled={!i}
            label={t(
              direction === d
                ? "pauseMotion"
                : d > 0
                  ? "forwardMotion"
                  : "reverseMotion",
            )}
            onClick={() => toggle(d)}
          >
            {direction === d ? (
              <Pause />
            ) : (
              <Play
                style={d < 0 ? { transform: "rotate(180deg)" } : undefined}
              />
            )}
          </IconButton>
        ))}
        {seek && (
          <IconButton
            label={t("next")}
            disabled={i >= plan.steps.length}
            onClick={() => {
              play(0);
              set(1);
              seek(i + 1);
            }}
          >
            <StepForward />
          </IconButton>
        )}
        <output>
          {ms} / {max} ms
        </output>
      </div>
      <input
        type="range"
        className="playhead"
        min={0}
        step={1}
        max={max || 1}
        value={max ? ms : progress}
        disabled={!i}
        aria-label={t("seekMotion")}
        onChange={(e) => {
          play(0);
          set(Number(e.target.value) / (max || 1));
        }}
      />
    </div>
  );
}

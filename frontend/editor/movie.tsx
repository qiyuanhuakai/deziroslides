import type { Obj } from "../engine/plan";
import type { ToolProps } from "./authoring";
import { Check } from "./dataset";

export function movieOptions(p: ToolProps, state: Obj, format: string): Obj {
  const sequence = format === "sequence",
    timing = state.timing || "animation";
  const alpha = sequence && state.background === "transparent";
  const base: Obj = {
    sequence,
    timing,
    resolution: state.resolution || "1080p",
    fps: state.fps || 30,
    language: p.view.prefs.language === "en" ? "en" : "zh",
    quality: sequence ? undefined : state.quality || "standard",
    transparent: alpha,
    background:
      state.background === "solid" ? state.color || "#ffffff" : "source",
  };
  if (alpha) delete base.background;
  if (timing === "recording") {
    return {
      ...base,
      recording_id: state.recording || p.doc.takes?.[0]?.id,
      visits: state.visits || undefined,
      narration: !sequence && !!state.narration,
      annotations: !!state.ink,
      laser: !!state.laser,
    };
  }
  if (timing !== "animation") base.hold_ms = state.hold ?? 2000;
  base.route = state.route || undefined;
  switch (state.scope) {
    case "current":
      base.scene_id = p.request.scene;
      break;
    case "scene":
      base.scene_id = state.scene || p.request.scene;
      break;
    case "pages":
      base.pages = state.pages;
      break;
    case "steps":
      base.from = state.from;
      base.to = state.to;
      break;
  }
  return base;
}

export function MovieControls({
  p,
  format,
  state,
  change,
}: {
  p: ToolProps;
  format: string;
  state: Obj;
  change: (a: Obj) => void;
}) {
  const { doc, t, request } = p,
    sequence = format === "sequence";
  const recs: Obj[] = doc.takes || [],
    timing = state.timing || "animation";
  const rec = recs.find((v) => v.id === state.recording) ?? recs[0];
  const scope = state.scope || "route";
  return (
    <>
      <div className="pair">
        <label>
          {t("movieTiming")}
          <select
            value={timing}
            onChange={(e) => change({ timing: e.target.value })}
          >
            {["animation", "fixed", "rehearsal", "recording"].map((x) => (
              <option
                key={x}
                value={x}
                disabled={x === "recording" && !recs.length}
              >
                {t("movieTiming_" + x)}
              </option>
            ))}
          </select>
        </label>
        {(timing === "fixed" || timing === "rehearsal") && (
          <label>
            {t(timing === "fixed" ? "movieHold" : "movieFallback")} (ms)
            <input
              type="number"
              min={0}
              step={100}
              value={state.hold ?? 2000}
              onChange={(e) => change({ hold: +e.target.value })}
            />
          </label>
        )}
        {timing === "recording" ? (
          <>
            <label>
              {t("movieTake")}
              <select
                value={rec?.id || ""}
                onChange={(e) =>
                  change({
                    recording: e.target.value,
                    visits: "",
                    narration: false,
                  })
                }
              >
                {recs.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.title || r.id} · {Math.round(r.durationMs / 1000)} s
                  </option>
                ))}
              </select>
            </label>
            <label>
              {t("movieVisits")}
              <input
                placeholder={"1–" + rec?.visits?.length}
                value={state.visits || ""}
                onChange={(e) =>
                  change({ visits: e.target.value.replaceAll("–", "-") })
                }
              />
            </label>
            {!sequence && rec?.voice && (
              <Check
                label={t("movieNarration")}
                value={!!state.narration}
                change={(narration) => change({ narration })}
              />
            )}
            <Check
              label={t("movieInk")}
              value={!!state.ink}
              change={(ink) => change({ ink })}
            />
            <Check
              label={t("movieLaser")}
              value={!!state.laser}
              change={(laser) => change({ laser })}
            />
          </>
        ) : (
          <>
            <label>
              {t("movieRange")}
              <select
                value={scope}
                onChange={(e) => change({ scope: e.target.value })}
              >
                {["route", "current", "scene", "pages", "steps"].map((k) => (
                  <option key={k} value={k}>
                    {t("movieRange_" + k)}
                  </option>
                ))}
              </select>
            </label>
            <label>
              {t("exportRoute")}
              <select
                value={state.route || ""}
                onChange={(e) => change({ route: e.target.value })}
              >
                <option value="">{t("selectDefault")}</option>
                {doc.routes?.map((r: Obj) => (
                  <option key={r.id} value={r.id}>
                    {r.title || r.id}
                  </option>
                ))}
              </select>
            </label>
            {scope === "scene" && (
              <label>
                {t("frameSource")}
                <select
                  value={state.scene || request.scene}
                  onChange={(e) => change({ scene: e.target.value })}
                >
                  {doc.scenes
                    .filter((s: Obj) => s.slideId || s.supplement)
                    .map((s: Obj) => (
                      <option key={s.id} value={s.id}>
                        {s.title || s.id}
                      </option>
                    ))}
                </select>
              </label>
            )}
            {scope === "pages" && (
              <label>
                {t("pageRanges")}
                <input
                  value={state.pages || ""}
                  placeholder="1,3-5"
                  onChange={(e) => change({ pages: e.target.value })}
                />
              </label>
            )}
            {scope === "steps" &&
              ["from", "to"].map((x, i) => (
                <label key={x}>
                  {t(i ? "movieTo" : "movieFrom")}
                  <input
                    value={state[x] || ""}
                    placeholder={i ? "2.2" : "1.0"}
                    onChange={(e) => change({ [x]: e.target.value })}
                  />
                </label>
              ))}
          </>
        )}
      </div>
      <div className="pair">
        <label>
          {t("movieResolution")}
          <select
            value={state.resolution || "1080p"}
            onChange={(e) => change({ resolution: e.target.value })}
          >
            {["720p", "1080p", "4k"].map((x) => (
              <option key={x} value={x}>
                {x === "4k" ? "4K" : x}
              </option>
            ))}
          </select>
        </label>
        <label>
          {t("movieFps")}
          <select
            value={state.fps || 30}
            onChange={(e) => change({ fps: +e.target.value })}
          >
            <option value="30">30 fps</option>
            <option value="60">60 fps</option>
          </select>
        </label>
        {!sequence && (
          <label>
            {t("movieQuality")}
            <select
              value={state.quality || "standard"}
              onChange={(e) => change({ quality: e.target.value })}
            >
              <option value="standard">{t("movieStandard")}</option>
              <option value="high">{t("movieHigh")}</option>
            </select>
          </label>
        )}
        <label>
          {t("movieBackground")}
          <select
            value={
              state.background === "transparent" && !sequence
                ? "source"
                : state.background || "source"
            }
            onChange={(e) => change({ background: e.target.value })}
          >
            <option value="source">{t("movieSource")}</option>
            <option value="solid">{t("movieSolid")}</option>
            {sequence && <option value="transparent">{t("movieAlpha")}</option>}
          </select>
        </label>
        {state.background === "solid" && (
          <input
            type="color"
            aria-label={t("movieSolid")}
            value={state.color || "#ffffff"}
            onChange={(e) => change({ color: e.target.value })}
          />
        )}
      </div>
      <p className="hint">
        {t(sequence ? "movieSequenceHint" : "movieMp4Hint")}
      </p>
    </>
  );
}
export function MovieReport({ p, info }: { p: ToolProps; info: Obj }) {
  const { t } = p;
  const m = info.timeline;
  const codes: string[] = Array.from(
    new Set<string>(
      (info.warnings || []).map((w: Obj) => w.code).filter(Boolean),
    ),
  );
  return (
    <>
      <strong>
        {(m.durationMs / 1000).toFixed(2)} s · {m.frames} {t("movieFrames")} ·{" "}
        {m.width} × {m.height} · {m.fps} fps
      </strong>
      <p>
        {t(info.bytes ? "movieSize" : "movieEstimatedSize")}{" "}
        {((info.bytes || m.estimatedBytes) / 1048576).toFixed(1)} MiB ·{" "}
        {t(m.narration ? "movieHasVoice" : "movieSilent")}{" "}
        {m.laser ? " · " + t("movieLaser") : ""}{" "}
        {m.annotations ? " · " + t("movieInk") : ""}
      </p>
      {info.encoderIssue && <p role="alert">{t(info.encoderIssue)}</p>}
      {codes.map((key) => (
        <p className="hint" key={key}>
          {t(key)}
        </p>
      ))}
      <details>
        <summary>
          {t("movieOrder")} · {m.segments.length}
        </summary>
        <div className="office-list">
          {m.segments.map((s: Obj, i: number) => (
            <span key={i}>
              {i + 1} · {s.page ? s.page + "." + s.step : s.scene} ·{" "}
              {(s.startMs / 1000).toFixed(2)} – {(s.endMs / 1000).toFixed(2)} s{" "}
              {s.stops?.map((a: Obj) => a.step).join(" → ")}
            </span>
          ))}
        </div>
      </details>
    </>
  );
}

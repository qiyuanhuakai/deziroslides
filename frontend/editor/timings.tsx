import { useState, useRef } from "react";
import { Download, FileUp, TimerReset } from "lucide-react";
import type { Stop } from "../generated";
import type { Obj } from "../engine/plan";
import { call } from "../bridge";
import {
  type Visit,
  combineVisits,
  distinctStops,
  readTimings,
  timingKey,
  proposedHold,
  seconds,
  totalTime,
  maxHold,
} from "../engine/timing";
import { submit, type ToolProps } from "./authoring";
import { ToolDialog, message } from "./toolDialog";
import { IconButton } from "./toolbar";

type Edit = Record<string, { active: boolean; value: string }>;
function measurements(visits: Visit[]): Edit {
  return Object.fromEntries(
    visits
      .filter((v) => v.visits > 0)
      .map((v) => [
        timingKey(v),
        { active: true, value: String(proposedHold(v) / 1000) },
      ]),
  );
}
export function Timings(tool: ToolProps) {
  const { t, request, doc, view } = tool,
    extra = request.extra ?? {};
  const stops: Stop[] = distinctStops(extra.stops ?? []);
  const [visits, replace] = useState<Visit[]>(() =>
      combineVisits(extra.visits ?? []),
    ),
    [edits, update] = useState<Edit>(() => measurements(visits));
  const [all, setAll] = useState("5"),
    [problem, fail] = useState("");
  const file = useRef<HTMLInputElement>(null);
  const changed = extra.revision !== view.revision;
  const seen = new Map(visits.map((v) => [timingKey(v), v]));
  const timed = visits.some((v) => v.visits > 0);
  const commands: Obj[] = [];
  const slides = new Map<string, Obj>(doc.slides.map((s: Obj) => [s.id, s]));
  const scenes = new Map<string, Obj>(doc.scenes.map((s: Obj) => [s.id, s]));
  const delay = (v: string) => Math.round(Number(v) * 1000);
  const valid = (v: string) =>
    v !== "" &&
    Number.isFinite(Number(v)) &&
    Number(v) >= 0 &&
    Number(v) * 1000 <= maxHold;
  const set = (value: string) =>
    update(
      Object.fromEntries(
        stops.map((s) => [timingKey(s), { active: true, value }]),
      ),
    );
  let bad = false;
  const groups = new Map<
    string,
    { title: string; section: string; total: number; rows: React.ReactNode[] }
  >();
  for (const stop of stops) {
    const key = timingKey(stop),
      meas = seen.get(key),
      edit = edits[key];
    let group = groups.get(stop.slideId);
    if (!group) {
      group = {
        title: stop.number + " · " + stop.title,
        section: stop.section,
        total: 0,
        rows: [],
      };
      groups.set(stop.slideId, group);
    }
    const step = scenes.get(stop.sceneId)?.steps?.[stop.stepIndex - 1];
    const source = stop.stepId ? step : slides.get(stop.slideId);
    const current = source?.advanceMs ?? 0;
    const title = stop.stepId
      ? stop.stepIndex + " · " + (step?.title || stop.stepId)
      : t("base");
    const value = edit?.value ?? String(current / 1000);
    if (meas) group.total += meas.elapsedMs;
    const advanceMs = delay(value),
      active = !!edit?.active;
    if (active && !valid(value)) bad = true;
    if (active && advanceMs !== current) {
      commands.push(
        stop.stepId
          ? {
              type: "update_step_meta",
              scene_id: stop.sceneId,
              step_id: stop.stepId,
              patch: { advanceMs: advanceMs || null },
            }
          : {
              type: "update_slide",
              slide_id: stop.slideId,
              ...(advanceMs
                ? { patch: { advanceMs } }
                : { unset: ["advanceMs"] }),
            },
      );
    }
    const change = (active: boolean, value: string) =>
      update({ ...edits, [key]: { active, value } });
    group.rows.push(
      <div className="timing-item" key={key} data-stop={stop.key}>
        <label className="check" title={title}>
          <input
            type="checkbox"
            aria-label={t("timingOne") + " · " + title}
            checked={active}
            onChange={(e) => change(e.target.checked, value)}
          />
          <span>{title}</span>
        </label>
        {timed && (
          <>
            <span>
              {meas?.visits ? seconds(meas.elapsedMs) : "—"}
              {meas && meas.visits > 1 && (
                <small>
                  {" "}
                  · {meas.visits} {t("timingRuns")}
                </small>
              )}
            </span>
            <span>{meas?.visits ? seconds(meas.motionMs) : "—"}</span>
          </>
        )}
        <input
          type="number"
          min={0}
          step=".1"
          max={maxHold / 1000}
          aria-label={title + " · " + t("timingHold")}
          value={value}
          aria-invalid={active && !valid(value)}
          onChange={(e) => change(true, e.target.value)}
        />
      </div>,
    );
  }
  async function load(f?: File) {
    if (!f) return;
    try {
      const v = readTimings(await f.text(), stops);
      replace(v);
      update(measurements(v));
      fail("");
    } catch (e) {
      fail(message(t, e));
    }
  }
  const warning = changed
    ? t("timingChanged")
    : !stops.length
      ? t("timingEmpty")
      : bad
        ? t("timingValue")
        : problem;

  return (
    <ToolDialog
      tool={tool}
      wide
      title={timed ? "timingOverview" : "timings"}
      reason={warning}
      disabled={changed || bad || !stops.length}
      action={commands.length ? "apply" : "close"}
      apply={() => (commands.length ? submit(tool, commands) : tool.close())}
    >
      <div className={"fields timing-form" + (timed ? " measured" : "")}>
        <div className="panel-line">
          {timed && (
            <strong>
              {t("timingAll")} · {seconds(totalTime(visits))}{" "}
              {t("timingSeconds")}
            </strong>
          )}
          <div className="float">
            {timed && (
              <IconButton
                label={t("timingSave")}
                onClick={() =>
                  call("SaveTimings", visits).catch((e) => fail(message(t, e)))
                }
              >
                <Download />
              </IconButton>
            )}
            <input
              ref={file}
              type="file"
              hidden
              accept=".json"
              onChange={(e) => {
                void load(e.target.files?.[0]);
                e.target.value = "";
              }}
            />
            <IconButton
              label={t("timingImport")}
              onClick={() => file.current?.click()}
            >
              <FileUp />
            </IconButton>
            {timed && (
              <IconButton
                label={t("timingMeasured")}
                onClick={() => update(measurements(visits))}
              >
                <TimerReset />
              </IconButton>
            )}
          </div>
        </div>
        <p className="hint">
          {t("timingDesc")}
          {timed ? " " + t("timingResultDesc") : ""}
        </p>
        <div className="panel-line timing-bulk">
          <input
            type="number"
            value={all}
            step=".1"
            aria-label={t("timingHold")}
            min={0}
            max={maxHold / 1000}
            onChange={(e) => setAll(e.target.value)}
          />
          <button disabled={!valid(all)} onClick={() => set(all)}>
            {t("timingAllHold")}
          </button>
          <button onClick={() => set("0")}>{t("timingReset")}</button>
        </div>
        <div className="timing-list">
          <div className="timing-item timing-head">
            <div>{t("step")}</div>
            {timed && (
              <>
                <span>{t("timingActual")}</span>
                <span>{t("timingMotion")}</span>
              </>
            )}
            <span>{t("timingHold")}</span>
          </div>
          {[...groups].map(([key, g]) => (
            <div key={key}>
              <div className="timing-group">
                <strong>{g.title}</strong>
                {timed && (
                  <span>
                    {g.total
                      ? seconds(g.total) + " " + t("timingSeconds")
                      : t("timingSkipped")}
                  </span>
                )}
              </div>
              {g.rows}
            </div>
          ))}
        </div>
      </div>
    </ToolDialog>
  );
}

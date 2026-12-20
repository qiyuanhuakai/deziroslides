import { useState, useEffect } from "react";
import {
  FileText,
  FileImage,
  Globe,
  Download,
  AlertTriangle,
} from "lucide-react";
import { Dialog } from "./dialog";
import { Check } from "./dataset";
import type { ToolProps } from "./authoring";
import { call } from "../bridge";
import type { Obj } from "../engine/plan";

export function Deliver({ view, doc, t, request, close }: ToolProps) {
  const [format, pick] = useState("html");
  const [options, set] = useState<Obj>({
    notes: view.prefs.strip === false,
    scale: 1,
  });
  const [states, mode] = useState("final");
  const [custom, choose] = useState("");
  const [compare, pickScene] = useState("");
  const [stage, pickStage] = useState("");
  const [fraction, progress] = useState(1);
  const available: Obj[] = (doc.scenes ?? []).filter(
    (s: Obj) => s.slideId && s.stages?.length && s.views?.length,
  );
  const chosen = available.find((s) => s.id === compare);
  const [head, preview] = useState<Obj>();
  const [done, result] = useState<Obj>();
  const [err, report] = useState("");
  const [busy, block] = useState(false);
  const html = format === "html",
    png = format === "png";
  const change = (patch: Obj) => set((o) => ({ ...o, ...patch }));
  const payload = JSON.stringify({
    ...options,
    notes: html && options.notes,
    scale: png ? options.scale : 1,
    states: html ? "final" : states === "custom" ? custom : states,
    supplements: !html && !chosen && options.supplements,
    ...(!html && chosen
      ? {
          scene_id: compare,
          stage: stage || chosen.stages[0].id,
          progress: fraction,
        }
      : {}),
  });
  const disabled = states === "custom" && !html && !custom;
  function message(err: unknown) {
    const text = String(err instanceof Error ? err.message : err);
    return text.replace(/[A-Z]+(?:_[A-Z]+)+/, (key) => t(key));
  }
  useEffect(() => {
    let cancel = false;
    preview(undefined);
    report("");
    const timer = window.setTimeout(() => {
      if (disabled) return;
      call<Obj>("Delivery", request.revision, format, payload, false).then(
        (d) => {
          if (!cancel) preview(d);
        },
        (e) => {
          if (!cancel) report(message(e));
        },
      );
    }, 135);
    return () => {
      cancel = true;
      clearTimeout(timer);
    };
  }, [request.revision, format, payload, disabled]);
  async function save() {
    report("");
    block(true);
    try {
      const v = await call<Obj>(
        "Delivery",
        request.revision,
        format,
        payload,
        true,
      );
      if (v) result(v);
    } catch (e) {
      report(message(e));
    } finally {
      block(false);
    }
  }
  const affected = (code: string) => [
    ...new Set<string>(
      (head?.warnings ?? [])
        .filter((w: Obj) => w.code === code)
        .map((w: Obj) => w.ids?.[2])
        .filter(Boolean),
    ),
  ];
  const missing = affected("FONT_MISSING"),
    glyphs = affected("GLYPH_MISSING");
  return (
    <Dialog
      view={view}
      title={t("export")}
      close={() => {
        if (!busy) close();
      }}
      footer={
        done ? (
          <button onClick={close} className="primary">
            {t("close")}
          </button>
        ) : (
          <>
            <button disabled={busy} onClick={close}>
              {t("cancel")}
            </button>
            <button
              className="primary"
              disabled={!head || busy || disabled}
              onClick={save}
            >
              <Download />
              {busy ? t("exporting") : t("chooseOutput")}
            </button>
          </>
        )
      }
    >
      {done ? (
        <>
          <strong>
            {t("exported")} · {done.files.length} {t("filesSaved")}
          </strong>
          <p>
            {done.files.slice(0, 6).join(" · ")}
            {done.files.length > 6 ? " …" : ""}
          </p>
          {done.warnings?.length > 0 && (
            <details>
              <summary>
                {t("exportIssue")} ({done.warnings.length})
              </summary>
              {done.warnings.map((w: Obj, i: number) => (
                <p key={i}>
                  {w.page}.{w.step} · {w.id} · {t(w.code)}
                </p>
              ))}
            </details>
          )}
        </>
      ) : (
        <fieldset disabled={busy} className="fields">
          <div className="float file-types">
            {["html", "pdf", "png"].map((x, i) => {
              const Icon = [Globe, FileText, FileImage][i];
              return (
                <button
                  key={x}
                  aria-pressed={x === format}
                  onClick={() => pick(x)}
                >
                  <Icon /> {x.toUpperCase()}
                </button>
              );
            })}
          </div>
          <div className="pair">
            <label>
              {t("pageRanges")}
              <input
                value={options.pages ?? ""}
                placeholder={t("rangeHint")}
                onChange={(e) => change({ pages: e.target.value })}
              />
            </label>
            <label>
              {t("exportRoute")}
              <select
                value={options.route ?? ""}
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
          </div>
          {!html && (
            <div className="pair">
              <label>
                {t("stateChoice")}
                <select value={states} onChange={(e) => mode(e.target.value)}>
                  {Object.entries({
                    final: "finalState",
                    base: "baseState",
                    all: "allStates",
                    custom: "chosenState",
                  }).map(([k, label]) => (
                    <option key={k} value={k}>
                      {t(label)}
                    </option>
                  ))}
                </select>
              </label>
              {png && (
                <label>
                  {t("scaleOutput")}
                  <input
                    type="number"
                    step=".25"
                    min=".25"
                    max="8"
                    value={options.scale}
                    onChange={(e) => change({ scale: +e.target.value })}
                  />
                </label>
              )}
              {states === "custom" && (
                <label>
                  {t("stopInput")}
                  <input
                    value={custom}
                    onChange={(e) => choose(e.target.value)}
                    placeholder="1.0, 2.1"
                  />
                </label>
              )}
            </div>
          )}
          <div className="pair">
            <Check
              label={t("exportHidden")}
              value={options.include_hidden}
              change={(include_hidden) => change({ include_hidden })}
            />
            {html ? (
              <Check
                label={t("exportNotes")}
                value={options.notes}
                change={(notes) => change({ notes })}
              />
            ) : (
              <Check
                label={t("extraScenes")}
                value={options.supplements}
                change={(supplements) => change({ supplements })}
              />
            )}
          </div>
          {!html && available.length > 0 && (
            <>
              <label>
                {t("specificStage")}
                <select
                  value={compare}
                  onChange={(e) => {
                    pickScene(e.target.value);
                    pickStage("");
                    progress(1);
                  }}
                >
                  <option value="">{t("followRoute")}</option>
                  {available.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.title || s.id}
                    </option>
                  ))}
                </select>
              </label>
              {chosen && (
                <div className="pair">
                  <label>
                    {t("phaseLabel")}
                    <select
                      value={stage || chosen.stages[0].id}
                      onChange={(e) => pickStage(e.target.value)}
                    >
                      {chosen.stages.map((s: Obj) => (
                        <option key={s.id} value={s.id}>
                          {s.title || s.id}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label>
                    {t("phaseProgress")} · {Math.round(fraction * 100)}%
                    <input
                      type="range"
                      min={0}
                      max={1}
                      step={0.01}
                      value={fraction}
                      onChange={(e) => progress(Number(e.target.value))}
                    />
                  </label>
                </div>
              )}
            </>
          )}
          {html && options.notes && (
            <p className="hint">{t("exportPrivate")}</p>
          )}
          {!html && (
            <p className="hint">
              {t("staticNotes")} {png && t("routeHint")}
            </p>
          )}
          {head && (
            <>
              <strong>
                {t("outputPreview")} · {head.pages} {t("pagesUnit")} ·{" "}
                {head.width} × {head.height}
              </strong>
              <div className="stop-strip">
                {head.states.slice(0, 60).map((s: Obj, i: number) => (
                  <span key={i}>
                    {s.subplan
                      ? s.scene
                      : html
                        ? s.page
                        : s.page + "." + s.step}
                  </span>
                ))}
                {head.states.length > 60 && "…"}
              </div>
              {missing.length > 0 && (
                <p>
                  <AlertTriangle size={14} /> {t("fontSubstitution")} ·{" "}
                  {missing.join(", ")}
                </p>
              )}
              {glyphs.length > 0 && (
                <p className="hint">
                  {t("GLYPH_MISSING")} · {glyphs.join(", ")}
                </p>
              )}
              {head.warnings?.some(
                (x: Obj) => x.code === "PROJECTED_EFFECT",
              ) && <p>{t("projectedEffect")}</p>}
            </>
          )}
          {!!err && (
            <p role="alert" className="problem">
              {err}
            </p>
          )}
        </fieldset>
      )}
    </Dialog>
  );
}

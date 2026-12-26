import { useState, useEffect } from "react";
import {
  Film,
  Images,
  FileText,
  Presentation,
  FileImage,
  Globe,
  Download,
  AlertTriangle,
} from "lucide-react";
import { MovieControls, MovieReport, movieOptions } from "./movie";
import { OfficeControls, officeOptions, OfficeReport } from "./office";
import { Dialog } from "./dialog";
import { Check } from "./dataset";
import type { ToolProps } from "./authoring";
import { call } from "../bridge";
import type { Obj } from "../engine/plan";

export function Deliver(p: ToolProps) {
  const { view, doc, t, request, close } = p;
  const [office, editOffice] = useState<Obj>({});
  const [manual, explicit] = useState(false);
  const [status, track] = useState<Obj>();
  const [measuring, measure] = useState(false);
  const [format, pick] = useState(request.extra?.format || "html");
  const [movie, changeMovie] = useState<Obj>({
    route: doc.activeRoute || "",
    ...request.extra?.movie,
  });
  const video = format === "mp4" || format === "sequence";
  const [options, set] = useState<Obj>({
    notes: view.prefs.strip === false,
    scale: 1,
  });
  const [states, mode] = useState("final");
  const [custom, choose] = useState("");
  const [compare, pickScene] = useState("");
  const [stage, pickStage] = useState("");
  const [fraction, progress] = useState(1);
  const [exact, setExact] = useState(false);
  const [scene, setScene] = useState(request.scene);
  const [step, setStep] = useState(view.index);
  const [ms, setMS] = useState("");
  const [named, setNamed] = useState("");
  const [layout, setLayout] = useState("");
  const [ids, setIDs] = useState<string[]>([]);
  const scenes: Obj[] = (doc.scenes ?? []).filter((s: Obj) => s.slideId);
  const target = scenes.find((s) => s.id === scene) ?? scenes[0];
  const choices: Obj[] = target?.views ?? [];
  const first = ids[0] || choices[0]?.id;
  const second = ids[1] || choices.find((v) => v.id !== first)?.id;
  const duration = target?.steps[step - 1]?.durationMs ?? 0;
  const available: Obj[] = (doc.scenes ?? []).filter(
    (s: Obj) => s.slideId && s.stages?.length && s.views?.length,
  );
  const chosen = available.find((s) => s.id === compare);
  const [head, preview] = useState<Obj>();
  const [done, result] = useState<Obj>();
  const [err, report] = useState("");
  const [busy, block] = useState(false);
  const html = format === "html",
    png = format === "png",
    precise = png && exact && !!target;
  const change = (patch: Obj) => set((o) => ({ ...o, ...patch }));
  const payload = JSON.stringify(
    video
      ? movieOptions(p, movie, format)
      : {
          ...options,
          ...(format === "pptx"
            ? officeOptions({ ...office, video: !chosen && office.video })
            : {}),
          notes: html && options.notes,
          folder: html && options.folder,
          reading: html && options.reading,
          language: view.prefs.language === "en" ? "en" : "zh",
          scale: png || format === "pptx" ? options.scale : 1,
          states: precise
            ? String(step)
            : html
              ? "final"
              : format === "pptx" && !manual && office.mode === "motion"
                ? "all"
                : states === "custom"
                  ? custom
                  : states,
          supplements: !html && !chosen && !precise && options.supplements,
          ...(precise
            ? {
                pages: "",
                scene_id: target.id,
                position_ms: ms !== "" && duration ? Number(ms) : undefined,
                named_view: named || undefined,
                mode: layout || undefined,
                view_ids:
                  layout === "pair"
                    ? [first, second]
                    : layout === "single" || layout === "focus"
                      ? [first]
                      : undefined,
              }
            : !html && chosen
              ? {
                  scene_id: compare,
                  stage: stage || chosen.stages[0].id,
                  progress: fraction,
                }
              : {}),
        },
  );
  const disabled = video
    ? movie.timing !== "recording" &&
      ((movie.scope === "pages" && !movie.pages) ||
        (movie.scope === "steps" && !movie.from && !movie.to))
    : precise
      ? !!duration &&
        ms !== "" &&
        (!Number.isFinite(+ms) || +ms < 0 || +ms > duration)
      : states === "custom" && !html && !custom;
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
  useEffect(() => {
    if (!busy) {
      track(undefined);
      return;
    }
    const timer = window.setInterval(
      () => void call<Obj>("DeliveryProgress").then(track, () => {}),
      300,
    );
    return () => clearInterval(timer);
  }, [busy]);
  async function details() {
    measure(true);
    block(true);
    report("");
    try {
      preview(
        await call<Obj>(
          "Delivery",
          request.revision,
          format,
          JSON.stringify({ ...JSON.parse(payload), detailed: true }),
          false,
        ),
      );
    } catch (e) {
      report(message(e));
    } finally {
      measure(false);
      block(false);
    }
  }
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
          <>
            <button onClick={() => void call("RevealDelivery")}>
              {t("revealDelivery")}
            </button>
            <button onClick={close} className="primary">
              {t("close")}
            </button>
          </>
        ) : (
          <>
            {busy && (status?.total ?? 0) > 0 && (
              <span>
                {t(status?.phase || "exporting")} {status?.done}/{status?.total}
              </span>
            )}
            <button
              onClick={() => (busy ? void call("CancelDelivery") : close())}
            >
              {t("cancel")}
            </button>
            {format === "pptx" && office.mode && office.mode !== "image" && (
              <button disabled={busy || !head || disabled} onClick={details}>
                {t(measuring ? "pptxChecking" : "pptxDetails")}
              </button>
            )}
            <button
              className="primary"
              disabled={
                !head || busy || disabled || head?.encoderAvailable === false
              }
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
          {done.timeline && <MovieReport p={p} info={done} />}
          {done.delivery && <DeliveryReport info={done.delivery} t={t} />}
          {done.pptx && <OfficeReport p={p} info={done.pptx} />}
          {!done.timeline && done.warnings?.length > 0 && (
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
            {["html", "pdf", "png", "pptx", "mp4", "sequence"].map((x, i) => {
              const Icon = [
                Globe,
                FileText,
                FileImage,
                Presentation,
                Film,
                Images,
              ][i];
              return (
                <button
                  key={x}
                  aria-pressed={x === format}
                  onClick={() => pick(x)}
                >
                  <Icon />{" "}
                  {x === "sequence" ? t("movieSequence") : x.toUpperCase()}
                </button>
              );
            })}
          </div>
          {video ? (
            <>
              <MovieControls
                p={p}
                format={format}
                state={movie}
                change={(patch) => changeMovie((s) => ({ ...s, ...patch }))}
              />
              {head?.timeline && <MovieReport p={p} info={head} />}
            </>
          ) : (
            <>
              {format === "pptx" && (
                <>
                  <strong>{t("experimentalPptx")}</strong>
                  <OfficeControls
                    p={p}
                    locked={!!chosen}
                    settings={office}
                    change={(patch) => editOffice((s) => ({ ...s, ...patch }))}
                    forecast={head?.pptx}
                  />
                </>
              )}
              {png && target && (
                <Check
                  label={t("exactFrame")}
                  value={exact}
                  change={setExact}
                />
              )}
              {precise && (
                <>
                  <div className="pair">
                    <label>
                      {t("frameSource")}
                      <select
                        value={target.id}
                        onChange={(e) => {
                          setScene(e.target.value);
                          setStep(0);
                          setMS("");
                          setNamed("");
                          setLayout("");
                          setIDs([]);
                        }}
                      >
                        {scenes.map((s) => (
                          <option key={s.id} value={s.id}>
                            {s.title || s.id}
                          </option>
                        ))}
                      </select>
                    </label>
                    <label>
                      {t("stateChoice")}
                      <select
                        value={step}
                        onChange={(e) => {
                          setStep(+e.target.value);
                          setMS("");
                        }}
                      >
                        <option value={0}>{t("baseState")}</option>
                        {target.steps.map((s: Obj, i: number) => (
                          <option key={s.id} value={i + 1}>
                            {i + 1} · {s.title || s.id}
                          </option>
                        ))}
                      </select>
                    </label>
                    {duration > 0 && (
                      <label>
                        {t("frameTime")} · 0–{duration} ms
                        <input
                          type="number"
                          value={ms}
                          placeholder={String(duration)}
                          min={0}
                          max={duration}
                          step="any"
                          aria-invalid={disabled}
                          onChange={(e) => setMS(e.target.value)}
                        />
                      </label>
                    )}
                  </div>
                  {target.namedViews?.length > 0 && (
                    <label>
                      {t("frameCamera")}
                      <select
                        value={named}
                        onChange={(e) => setNamed(e.target.value)}
                      >
                        <option value="">{t("selectDefault")}</option>
                        {target.namedViews
                          .filter((v: Obj) => !v.private && !v["x-private"])
                          .map((v: Obj) => (
                            <option key={v.id} value={v.id}>
                              {v.title || v.id}
                            </option>
                          ))}
                      </select>
                    </label>
                  )}
                  {choices.length > 0 && (
                    <div className="pair">
                      <label>
                        {t("frameLayout")}
                        <select
                          value={layout}
                          onChange={(e) => setLayout(e.target.value)}
                        >
                          <option value="">{t("selectDefault")}</option>
                          {["single", "pair", "focus", "four", "row", "summary"]
                            .filter((k) => choices.length > 1 || k === "single")
                            .map((k) => (
                              <option key={k} value={k}>
                                {t("fx." + (k === "four" ? "grid" : k))}
                              </option>
                            ))}
                        </select>
                      </label>
                      {["single", "pair", "focus"].includes(layout) &&
                        [0, ...(layout === "pair" ? [1] : [])].map((i) => (
                          <label key={i}>
                            {t("frameView")} {i + 1}
                            <select
                              value={i ? second : first}
                              onChange={(e) =>
                                setIDs(
                                  i
                                    ? [first, e.target.value]
                                    : [
                                        e.target.value,
                                        second === e.target.value
                                          ? first
                                          : second,
                                      ],
                                )
                              }
                            >
                              {choices
                                .filter((v) => !i || first !== v.id)
                                .map((v) => (
                                  <option key={v.id} value={v.id}>
                                    {v.title || v.id}
                                  </option>
                                ))}
                            </select>
                          </label>
                        ))}
                    </div>
                  )}
                </>
              )}
              <div className="pair">
                {!precise && (
                  <label>
                    {t("pageRanges")}
                    <input
                      value={options.pages ?? ""}
                      placeholder={t("rangeHint")}
                      onChange={(e) => change({ pages: e.target.value })}
                    />
                  </label>
                )}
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
                  {!precise && (
                    <label>
                      {t("stateChoice")}
                      <select
                        value={
                          format === "pptx" &&
                          !manual &&
                          office.mode === "motion"
                            ? "all"
                            : states
                        }
                        onChange={(e) => {
                          explicit(true);
                          mode(e.target.value);
                        }}
                      >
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
                  )}
                  {(png || format === "pptx") && (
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
                  {!precise && states === "custom" && (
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
                  <>
                    <Check
                      label={t("deliveryReading")}
                      value={!!options.reading}
                      change={(reading) => change({ reading })}
                    />
                    <Check
                      label={t("deliveryFolder")}
                      value={!!options.folder}
                      change={(folder) => change({ folder })}
                    />
                    {options.folder && (
                      <p className="hint">{t("deliveryOffline")}</p>
                    )}
                    <Check
                      label={t("exportNotes")}
                      value={options.notes}
                      change={(notes) => change({ notes })}
                    />
                  </>
                ) : (
                  !precise &&
                  !chosen && (
                    <Check
                      label={t("extraScenes")}
                      value={options.supplements}
                      change={(supplements) => change({ supplements })}
                    />
                  )
                )}
              </div>
              {!html && !precise && available.length > 0 && (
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
              {html && head?.delivery && (
                <DeliveryReport info={head.delivery} t={t} />
              )}
              {format === "pptx" && head?.pptx && (
                <OfficeReport p={p} info={head.pptx} />
              )}
              {!html && format !== "pptx" && (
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
                    (x: Obj) => x.code === "STATIC_INTERACTION",
                  ) && <p className="hint">{t("STATIC_INTERACTION")}</p>}
                  {head.warnings?.some(
                    (x: Obj) => x.code === "PROJECTED_EFFECT",
                  ) && <p>{t("projectedEffect")}</p>}
                </>
              )}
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

function DeliveryReport({
  info,
  t,
}: {
  info: Obj;
  t: (key: string) => string;
}) {
  const size = (n: number) =>
    n > 1048576
      ? (n / 1048576).toFixed(2) + " MiB"
      : Math.ceil(n / 1024) + " KiB";
  const sizes = info.sizes;
  return (
    <div className="sem-impact">
      <strong>
        {info.smoke
          ? t(
              info.smoke.status === "passed"
                ? "deliveryChecked"
                : "deliveryMissing",
            )
          : t("deliveryNoNetwork")}{" "}
        · {size(info.bytes)}
      </strong>
      <div>
        <span>
          {t("deliveryPlayer")} <b>{size(sizes.player)}</b>
        </span>
        <span>
          {t("deliveryMemory")} <b>{size(sizes.document)}</b>
        </span>
        <span>
          {t("deliveryMedia")} ({info.uniqueMedia}){" "}
          <b>{size(sizes.video + sizes.images)}</b>
        </span>
        <span>
          {t("deliveryFont")} <b>{size(sizes.fonts)}</b>
        </span>
      </div>
      <small>
        {t("deliveryRevision")} {info.revision} · {t("deliveryPlayer")} v
        {info.playerVersion}
      </small>
      <small>{t(info.notes ? "deliveryNotes" : "deliveryPublic")}</small>
      {sizes.fonts > 0 && <small>{t("deliveryPermission")}</small>}
      {!!info.unembedded?.length && (
        <small>
          {t("deliveryLocal")} · {info.unembedded.join(", ")}
        </small>
      )}
      <small>{t("deliveryDifference")}</small>
    </div>
  );
}

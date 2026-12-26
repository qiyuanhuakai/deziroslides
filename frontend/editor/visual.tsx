import { useState, useEffect } from "react";
import { call } from "../bridge";
import { type Obj } from "../engine/plan";
import { submit, type ToolProps } from "./authoring";
import { Field, Pick, items, options } from "./controls";
import { message } from "./toolDialog";
import { Dialog } from "./dialog";
import "./semantic.css";

const address = (x: Obj) =>
  [
    x.page + "." + x.step,
    Math.round(x.position_ms) + " ms",
    x.id,
    x.other,
    x.variant,
  ]
    .filter(Boolean)
    .join(" · ");
export function VisualEditor(p: ToolProps) {
  const { view, t, request, close, doc } = p;
  const [scope, scopeTo] = useState("visualPage");
  const [target, prefer] = useState("auto");
  const [route, choose] = useState(
    doc.activeRoute || doc.routes?.[0]?.id || "",
  );
  const [min, adjust] = useState(16);
  const [busy, working] = useState(false);
  const [measuring, measure] = useState(false);
  const [progress, track] = useState<Obj>();
  useEffect(() => {
    if (!measuring) return;
    let here = true;
    const poll = () =>
      call<Obj>("VisualProgress")
        .then((v) => {
          if (here && v.active) track(v);
        })
        .catch(() => {});
    const id = setInterval(poll, 180);
    return () => {
      here = false;
      clearInterval(id);
    };
  }, [measuring]);
  const [failure, warn] = useState("");
  const [report, set] = useState<Obj>();
  const [active, select] = useState<Obj>();
  const [packet, preview] = useState<Obj>();
  const [status, narrow] = useState("visualAll");
  const [batch, limit] = useState(100);
  const ignored = status === "visualIgnored";
  const rows: Obj[] = ignored
    ? (report?.ignored ?? [])
    : (report?.issues ?? []).filter(
        (x: Obj) => status === "visualAll" || "visual" + x.severity === status,
      );
  const only = scope === "visualPage" || scope === "visualSelection";
  const optionsForCheck = {
    scene_id: only ? request.scene : undefined,
    include_hidden: only,
    supplements: !!doc.scene.supplement || undefined,
    element_ids: scope === "visualSelection" ? request.ids : undefined,
    route: scope === "route" ? route : undefined,
    target,
    min_projected_px: min,
    language: view.prefs.language === "en" ? "en" : "zh",
  };
  const issueLabel = (x: Obj) => t(x.cameraCrop ? "visualCamera" : x.code);
  function update(change: () => void) {
    if (busy) return;
    change();
    set(undefined);
    select(undefined);
    preview(undefined);
    warn("");
  }
  async function inspect(x?: Obj, fix = false) {
    if (busy) return;
    warn("");
    working(true);
    measure(true);
    track(undefined);
    select(x);
    preview(undefined);
    try {
      const data = await call<Obj>(
        "Visual",
        JSON.stringify({
          revision: request.revision,
          options: optionsForCheck,
          sample: x?.sample,
          commands: fix ? x?.suggested_operations : undefined,
        }),
      );
      if (!x) {
        set(data);
        narrow("visualAll");
        limit(100);
      } else preview(data);
    } catch (e) {
      warn(message(t, e));
    } finally {
      measure(false);
      working(false);
    }
  }
  async function apply(commands: Obj[]) {
    if (!active || busy) return;
    working(true);
    warn("");
    try {
      await submit(
        p,
        commands,
        active.id ? [active.id] : [],
        active.slideId,
        active.stepId ?? "",
      );
    } catch (e) {
      warn(message(t, e));
    } finally {
      working(false);
    }
  }
  const remain =
    active &&
    packet?.remaining?.some(
      (x: Obj) =>
        x.code === active.code &&
        x.scene === active.scene &&
        x.step === active.step &&
        x.id === active.id,
    );
  const blocked = !!packet?.newBlocks?.length;
  const exception = active && {
    type: "visual_intent",
    element_id: active.id,
    scene_id: active.scene,
    step: active.step,
    other: active.other,
    code: active.code,
    signature: active.signature,
    clear: ignored,
  };
  return (
    <Dialog
      title={t("visualEditor")}
      view={view}
      close={() => {
        if (measuring) void call("CancelVisual");
        close();
      }}
      wide
      footer={
        <>
          {!!failure && (
            <span className="problem" role="alert">
              {failure}
            </span>
          )}
          {measuring && (
            <>
              <span role="status">
                {t("visualBusy")}{" "}
                {progress?.total > 0
                  ? progress?.done + " / " + progress?.total
                  : ""}
              </span>
              <progress
                aria-label={t("visualBusy")}
                value={progress?.total ? progress?.done : undefined}
                max={progress?.total || 1}
              />
              <button onClick={() => call("CancelVisual")}>
                {t("cancel")}
              </button>
            </>
          )}
          {active?.slideId && (
            <button disabled={busy} onClick={() => apply([])}>
              {t("visualJump")}
            </button>
          )}
          {active?.signature && (
            <button
              disabled={busy || view.readOnly}
              onClick={() => apply([exception!])}
            >
              {t(ignored ? "visualRestore" : "visualIntent")}
            </button>
          )}
          {!ignored &&
            active?.suggested_operations?.length > 0 &&
            !packet?.after && (
              <button
                className="primary"
                disabled={busy}
                onClick={() => inspect(active, true)}
              >
                {t("visualFix")}
              </button>
            )}
          {packet?.after && (
            <button
              className="primary"
              disabled={busy || blocked || remain || view.readOnly}
              onClick={() => apply(active!.suggested_operations)}
            >
              {t("semApply")}
            </button>
          )}
          <button onClick={close}>{t("close")}</button>
        </>
      }
    >
      <div className="author-grid sem-work visual-work">
        <div className="fields">
          <Pick
            label={t("semScope")}
            value={scope}
            change={(v) => update(() => scopeTo(v))}
            options={options(t, [
              "visualPage",
              ...(request.ids?.length ? ["visualSelection"] : []),
              "visualBook",
              ...(doc.routes?.length ? ["route"] : []),
            ])}
          />
          {scope === "route" && (
            <Pick
              label={t("route")}
              value={route}
              change={(v) => update(() => choose(v))}
              options={items(doc.routes)}
            />
          )}
          <Pick
            label={t("visualTarget")}
            value={target}
            change={(v) => update(() => prefer(v))}
            options={[
              ["auto", t("visualAuto")],
              ["native", t("visualNative")],
              ["html", "HTML"],
            ]}
          />
          <Field
            label={t("visualReading")}
            value={min}
            type="number"
            min={1}
            max={512}
            step={1}
            change={(v) => update(() => adjust(v))}
          />
          <button
            className="primary"
            onClick={() => inspect()}
            disabled={busy || !(min >= 1 && min <= 512)}
          >
            {t("visualStart")}
          </button>
          {report && (
            <>
              <small>
                {t("visualChecked")}　{report.stopsChecked} /{" "}
                {report.statesChecked} · {report.renderer}
              </small>
              <div className="sem-switch">
                {[
                  "visualAll",
                  "visualblock",
                  "visualreview",
                  "visualadvice",
                  "visualIgnored",
                ].map((k) => (
                  <button
                    key={k}
                    disabled={busy}
                    aria-pressed={status === k}
                    onClick={() => {
                      narrow(k);
                      limit(100);
                      select(undefined);
                      preview(undefined);
                    }}
                  >
                    {t(k)}{" "}
                    {k === "visualAll"
                      ? report.issues.length
                      : k === "visualIgnored"
                        ? report.ignored.length
                        : (report.severity[k.slice(6)] ?? 0)}
                  </button>
                ))}
              </div>
              <div className="sem-items">
                {rows.slice(0, batch).map((x, i) => (
                  <button
                    className="visual-issue"
                    aria-pressed={x === active}
                    key={i}
                    disabled={busy}
                    onClick={() => inspect(x)}
                  >
                    <small>{address(x)}</small>
                    <b>{issueLabel(x)}</b>
                  </button>
                ))}
                {rows.length > batch && (
                  <button onClick={() => limit(batch + 100)}>
                    + {Math.min(100, rows.length - batch)}
                  </button>
                )}
                {!rows.length && <p>{t("visualClear")}</p>}
              </div>
            </>
          )}
        </div>
        <div className="fields preview-field">
          {!report && <p>{t("visualStandby")}</p>}
          {report && (
            <>
              <p>{t("visualNotice")}</p>
              {report.samplingLimited && <p>{t("visualLimited")}</p>}
              {!!report.fallback?.length && (
                <small>
                  {report.fallback.map((v: Obj) => t(v.code)).join(" · ")}
                </small>
              )}
            </>
          )}
          {active && report && (
            <>
              <strong>{address(active)}</strong>
              <span>
                {issueLabel(active)}　{active.family}{" "}
                {active.projectedPx ? active.projectedPx + " px" : ""}
              </span>
              {packet && (
                <div
                  className={packet.after ? "review-pair" : "visual-original"}
                >
                  {["before", "after"].map(
                    (k, i) =>
                      packet[k] && (
                        <div key={k}>
                          {packet.after && (
                            <small>
                              {t(i ? "visualAfter" : "visualBefore")}
                            </small>
                          )}
                          <div className="visual-image">
                            <img src={packet[k]} alt={t("visualFrame")} />
                            {i === 0 &&
                              active.bounds &&
                              !active.variant &&
                              !active.view_id && (
                                <span
                                  style={{
                                    left:
                                      (100 * active.bounds[0]) /
                                        report.viewport[0] +
                                      "%",
                                    top:
                                      (100 * active.bounds[1]) /
                                        report.viewport[1] +
                                      "%",
                                    width:
                                      (100 * active.bounds[2]) /
                                        report.viewport[0] +
                                      "%",
                                    height:
                                      (100 * active.bounds[3]) /
                                        report.viewport[1] +
                                      "%",
                                  }}
                                />
                              )}
                          </div>
                        </div>
                      ),
                  )}
                </div>
              )}
              {packet?.after && (
                <>
                  <span>
                    {t("visualAffected")}　
                    {[
                      ...new Set([
                        active.id,
                        ...(packet.summary.affected ?? []),
                      ]),
                    ]
                      .filter(Boolean)
                      .join(", ")}
                  </span>
                  {!!packet.summary.preferred?.length && (
                    <span>
                      {t("visualPrefer")}　
                      {packet.summary.preferred
                        .map((x: Obj) => x.path)
                        .join(", ")}
                    </span>
                  )}
                  <strong>
                    {t(
                      blocked
                        ? "visualConflict"
                        : remain
                          ? "visualNoChange"
                          : "visualRechecked",
                    )}
                  </strong>
                  {packet.newBlocks?.slice(0, 4).map((x: Obj, i: number) => (
                    <p key={i}>
                      {address(x)} · {issueLabel(x)}
                    </p>
                  ))}
                </>
              )}
              <details>
                <summary>
                  {t("visualFrame")} · {Math.round(active.confidence * 100)}%
                </summary>
                <pre>{JSON.stringify(active.evidence, null, 2)}</pre>
              </details>
            </>
          )}
        </div>
      </div>
    </Dialog>
  );
}

import { useState } from "react";
import { Check } from "./dataset";
import { submit, type ToolProps } from "./authoring";
import type { Obj } from "../engine/plan";

const classes = [
  "text",
  "shape",
  "group",
  "table",
  "connector",
  "path",
  "image",
];
export function officeOptions(state: Obj) {
  const mode = state.mode || "image";
  if (mode === "image") return { pptx_mode: mode };
  const enabled = classes.filter((c) => state[c] !== false);
  return {
    pptx_mode: mode,
    pptx_text: state.layout || "editable",
    pptx_native: enabled.length ? enabled : ["none"],
    pptx_raster: state.raster?.length ? state.raster : undefined,
    ...(mode === "motion"
      ? { pptx_morph: state.morph === false ? "off" : "auto" }
      : state.video
        ? {
            pptx_video: true,
            pptx_play: state.play || "click",
            pptx_clips: state.clips?.trim()
              ? state.clips.split(/[,，\s]+/).filter(Boolean)
              : undefined,
          }
        : {}),
  };
}
export function OfficeControls({
  p,
  settings,
  change,
  forecast,
  locked,
}: {
  p: ToolProps;
  settings: Obj;
  change: (a: Obj) => void;
  forecast?: Obj;
  locked: boolean;
}) {
  const { t, doc, request } = p;
  const mode = settings.mode || "image";
  const [scene, choose] = useState(request.scene);
  const scopes = doc.scenes.filter(
    (s: Obj) =>
      !forecast || forecast.pages.some((page: Obj) => page.scene === s.id),
  );
  const active = scopes.find((s: Obj) => s.id === scene) ?? scopes[0];
  const items = active?.elements || [];
  const raster: string[] = settings.raster || [];
  const [filter, search] = useState("");
  return (
    <>
      <div className="pair">
        <label>
          {t("pptxConversion")}
          <select
            value={mode}
            onChange={(e) => change({ mode: e.target.value })}
          >
            {["image", "editable", "motion"].map((key) => (
              <option key={key} value={key}>
                {t("pptxMode_" + key)}
              </option>
            ))}
          </select>
        </label>
        {mode !== "image" && (
          <label>
            {t("pptxText")}
            <select
              value={settings.layout || "editable"}
              onChange={(e) => change({ layout: e.target.value })}
            >
              <option value="editable">{t("pptxParagraph")}</option>
              <option value="layout">{t("pptxLines")}</option>
            </select>
          </label>
        )}
      </div>
      {mode !== "image" && (
        <>
          {mode === "motion" ? (
            <Check
              label={t("pptxMorph")}
              value={settings.morph !== false}
              change={(morph) => change({ morph })}
            />
          ) : (
            !locked && (
              <>
                <Check
                  label={t("pptxVideo")}
                  value={!!settings.video}
                  change={(video) => change({ video })}
                />
                {settings.video && (
                  <>
                    <div className="pair">
                      <label>
                        {t("pptxClipRange")}
                        <input
                          placeholder="1.2, 2.3"
                          value={settings.clips || ""}
                          onChange={(e) => change({ clips: e.target.value })}
                        />
                      </label>
                      <label>
                        {t("pptxPlay")}
                        <select
                          value={settings.play || "click"}
                          onChange={(e) => change({ play: e.target.value })}
                        >
                          <option value="click">{t("pptxClick")}</option>
                          <option value="auto">{t("pptxAuto")}</option>
                        </select>
                      </label>
                    </div>
                    <p className="hint">{t("pptxClipNotice")}</p>
                  </>
                )}
              </>
            )
          )}
          <details>
            <summary>
              {t("pptxNative")} ·{" "}
              {classes.filter((c) => settings[c] !== false).length}/
              {classes.length}
            </summary>
            <div className="pair">
              {classes.map((key) => (
                <Check
                  key={key}
                  label={t("pptxClass_" + key)}
                  value={settings[key] !== false}
                  change={(v) => change({ [key]: v })}
                />
              ))}
            </div>
          </details>
          <details>
            <summary>
              {t("pptxAppearance")} · {raster.length}
            </summary>
            <div className="pair">
              <select
                aria-label={t("frameSource")}
                value={active?.id || ""}
                onChange={(e) => choose(e.target.value)}
              >
                {scopes.map((s: Obj) => (
                  <option key={s.id} value={s.id}>
                    {s.title || s.id}
                  </option>
                ))}
              </select>
              <input
                placeholder={t("pptxFilter")}
                value={filter}
                onChange={(e) => search(e.target.value)}
              />
            </div>
            <div className="office-list">
              {items
                .filter((x: Obj) =>
                  [x.text, x.name, x.id, x.type]
                    .join(" ")
                    .toLowerCase()
                    .includes(filter.toLowerCase()),
                )
                .map((x: Obj) => {
                  const id = active.id + "/" + x.id;
                  return (
                    <Check
                      key={id}
                      label={(x.name || x.text || x.type) + " · " + x.id}
                      value={raster.includes(id)}
                      change={(v) =>
                        change({
                          raster: v
                            ? [...raster, id]
                            : raster.filter((k) => k !== id),
                        })
                      }
                    />
                  );
                })}
            </div>
            {!!raster.length && (
              <button onClick={() => change({ raster: [] })}>
                {t("pptxClear")}
              </button>
            )}
          </details>
        </>
      )}
    </>
  );
}

export function OfficeReport({ p, info }: { p: ToolProps; info: Obj }) {
  const { t, doc } = p;
  const pages: Obj[] = info.pages || [];
  const sum = (key: string) => pages.reduce((n, x) => n + (x[key] || 0), 0);
  const image = info.mode === "image";
  if (image) return <p className="hint">{t("pptxInfo")}</p>;
  return (
    <section className="office-report">
      <strong>
        {t(
          info.estimated
            ? "pptxEstimate"
            : info.verified
              ? "pptxVerified"
              : "pptxMeasured",
        )}
      </strong>
      {!info.estimated && (
        <p>
          {t("pptxOriginal")} {sum("nativeSources")} / {sum("visible")} ·{" "}
          {t("pptxClass_text")} {sum("nativeText")} · {t("pptxClass_table")}{" "}
          {sum("tables")} · {t("pptxRaster")} {sum("rasterized")} · MP4{" "}
          {sum("embeddedVideos")}
        </p>
      )}
      <p className="hint">{t("pptxWarning")}</p>
      <div className="office-list">
        {pages.map((page, i) => {
          const scene = doc.scenes.find((x: Obj) => x.id === page.scene);
          const go = (id: string) =>
            submit(
              p,
              [],
              id ? [id] : [],
              scene?.slideId,
              scene?.steps?.[page.step - 1]?.id || "",
            );
          return (
            <details key={i}>
              <summary>
                {page.page}.{page.step} · {scene?.title || page.scene} ·{" "}
                {page.visible} {t("pptxObjects")} {page.morph ? " · Morph" : ""}
                {page.wholePage ? " · " + t("pptxFullFallback") : ""}
              </summary>
              {page.reason && <p>{t(page.reason)}</p>}
              {page.clips?.map((clip: Obj, index: number) => (
                <p key={index}>
                  MP4 · {clip.durationMs} ms · {clip.includes.join(", ")}
                </p>
              ))}
              {page.warnings?.map((key: string, index: number) => (
                <p key={index}>{t(key)}</p>
              ))}
              {page.objects?.map((obj: Obj, j: number) => (
                <div className="office-entry" key={j}>
                  <button
                    type="button"
                    disabled={!scene?.slideId}
                    title={t("pptxLocate")}
                    onClick={() =>
                      go(
                        scene?.elements.some((x: Obj) => x.id === obj.id)
                          ? obj.id
                          : "",
                      )
                    }
                  >
                    {obj.name || obj.id}
                  </button>
                  <span>
                    {obj.output ? t("pptxClass_" + obj.output) : obj.kind}{" "}
                    {obj.reason ? " · " + t(obj.reason) : ""}{" "}
                    {obj.warnings?.map((v: string) => t(v)).join(" · ")}{" "}
                    {obj.includes?.join(", ")}
                  </span>
                </div>
              ))}
            </details>
          );
        })}
      </div>
    </section>
  );
}

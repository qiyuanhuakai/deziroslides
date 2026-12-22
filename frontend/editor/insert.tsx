import { useState, useMemo } from "react";
import { call } from "../bridge";
import { message } from "./toolDialog";
import {
  Deck,
  type Obj,
  type Plan,
  type ElementData,
  size,
} from "../engine/plan";
import { renderFormula, languages } from "../engine/media";
import { datasetFrom, type Dataset } from "../engine/data";
import { fromMarkdown } from "../engine/content";
import {
  type ToolProps,
  createOrEdit,
  record,
  uid,
  submit,
  definitions,
  encodeBytes,
} from "./authoring";
import { Picture, assetItem } from "./picture";
import { Sheet, Check } from "./dataset";
import { Card } from "./recovery";
import { Dialog } from "./dialog";

function newElement(kind: string, id: string, plan: Plan, zh: boolean): Obj {
  const { width, height } = size(plan);
  const [w, h] = (
    {
      image: [630, 430],
      figure: [842, 490],
      chart: [768, 390],
      table: [740, 326],
      code: [754, 285],
      equation: [810, 148],
      markdown: [855, 330],
    } as Obj
  )[kind] ?? [628, 360];
  const role =
    kind === "code"
      ? "Code"
      : kind === "equation"
        ? "Equation"
        : kind === "markdown"
          ? "Body"
          : "Caption";
  const k = Math.min(width / 1280, height / 720);
  const el: Obj = {
    id,
    type: kind,
    role,
    x: (width - w * k) / 2,
    y: (height - h * k) / 2,
    w: w * k,
    h: h * k,
  };
  switch (kind) {
    case "equation":
      el.source = "\\sum_{i=1}^{n} i = \\frac{n(n+1)}{2}";
      el.style = { textAlign: "center" };
      break;
    case "code":
      el.language = "python";
      el.source = "def square(x):\n    return x * x\n\nprint(square(3))";
      el.style = {
        fontFamily: "monospace",
        color: "#172544",
        bg: "#f2f5fa",
        padding: 20,
        radius: 12,
      };
      break;
    case "markdown":
      el.source = zh
        ? "## 研究问题\n\n- **观察**\n- 解释\n- 结论"
        : "## Research question\n\n- **Observation**\n- Interpretation\n- Conclusion";
      break;
    case "figure":
      el.data = { columns: 2, gap: 14, items: [] };
      break;
    case "chart":
      el.data = { chartType: "bar" };
      break;
    case "table":
      el.data = { threeLine: true, header: true };
      break;
  }
  return el;
}
function rawObject(doc: Obj, state: Obj, target: string): Obj {
  const source = definitions(doc.scene).find((o) => o.id === target);
  if (!source) return {};
  const obj = { ...source };
  for (const k of [
    "assetId",
    "alt",
    "caption",
    "mask",
    "source",
    "data",
    "fit",
    "crop",
    "language",
    "codeLines",
    "datasetId",
  ]) {
    if (state[target]?.["x-" + k] !== undefined)
      obj[k] = state[target]["x-" + k];
  }
  return obj;
}
const isPicture = (kind: string) => ["image", "svg", "figure"].includes(kind);
function sizePicture(o: Obj, asset: Obj, plan: Plan) {
  if (!asset?.width || !asset?.height) return o;
  const { width, height } = size(plan);
  const k = Math.min(
    (width * 0.72) / asset.width,
    (height * 0.72) / asset.height,
    1,
  );
  const w = Math.max(1, asset.width * k),
    h = Math.max(1, asset.height * k);
  return { ...o, w, h, x: (width - w) / 2, y: (height - h) / 2 };
}
export function Insert(props: ToolProps) {
  const { view, doc, request, close, t } = props;
  const { plan } = view;
  const id = request.target;
  const state = useMemo(
    () => new Deck(plan).states[view.index].S.elements,
    [plan, view.index],
  );
  const selected = (request.ids ?? [])
    .map((id) => state[id])
    .filter((o) => o?.["x-assetId"]);
  const kind = request.kind === "svg" ? "image" : request.kind;
  const edit = !!id,
    original = edit ? rawObject(doc, state, id) : {};
  const replace = !!id && !state[id]?.["x-kind"];
  const multi = kind === "figure";
  const tabular = kind === "chart" || kind === "table";
  const [current, set] = useState<Obj>(() => {
    let obj = edit
      ? original
      : newElement(kind, uid(kind), plan, view.prefs.language === "zh");
    if (replace) obj = { ...obj, type: kind, content: "" };
    if (request.extra?.source) obj.source = request.extra.source;
    if (multi && !edit)
      obj.data.items = selected.map((o) => ({
        id: o.id,
        assetId: o["x-assetId"],
        alt: o["x-alt"],
        caption: o["x-caption"] ?? "",
        crop: o["x-crop"],
        fit: o["x-fit"],
      }));
    const initial = request.extra?.assets as Obj[] | undefined;
    if (initial?.length) {
      if (multi) obj.data.items = initial.map(assetItem);
      else
        obj = sizePicture({ ...obj, assetId: initial[0].id }, initial[0], plan);
    }
    return obj;
  });
  const [dataset, setData] = useState<Dataset>(() => {
    const source = (doc.datasets ?? []).find(
      (d: Obj) => d.id === current.datasetId,
    );
    if (source) return structuredClone(source);
    const cells = request.extra?.cells || [
      [t("dataCategory"), t("dataValue")],
      ["A", "15"],
      ["B", "26"],
      ["C", "19"],
      ["D", "34"],
    ];
    return { ...datasetFrom(cells, uid("data")), title: t("defaultDataName") };
  });
  const [newFiles, files] = useState<Obj[]>(request.extra?.assets ?? []);
  const [error, warn] = useState("");
  const [convert, toggle] = useState(false);
  const [saving, lock] = useState(false);
  const assets = useMemo(() => {
    const result = Object.assign(
      Object.create(null),
      plan.document.meta["x-assets"],
    );
    for (const asset of newFiles) result[asset.id] = asset;
    return result;
  }, [newFiles, plan]);
  const change = (patch: Obj) => set((o) => ({ ...o, ...patch }));
  const update = (p: Obj) => change({ data: { ...current.data, ...p } });
  const media = multi
    ? "figure"
    : assets[current.assetId]?.mediaType === "image/svg+xml"
      ? "svg"
      : "image";
  const obj: Obj = {
    ...current,
    type: isPicture(kind) ? media : kind,
    ...(tabular ? { datasetId: dataset.id } : {}),
  };
  const grid = (
    <Sheet
      fontUnit={view.prefs.fontUnit}
      kind={kind}
      data={dataset}
      sources={doc.datasets ?? []}
      setData={setData}
      update={update}
      config={current.data ?? {}}
      t={t}
    />
  );
  function add(a: Obj[]) {
    files((old) => [...old, ...a]);
    if (multi)
      update({ items: [...(current.data?.items ?? []), ...a.map(assetItem)] });
    else if (a.length) {
      const next = { ...current, assetId: a[0].id };
      set(edit ? next : sizePicture(next, a[0], plan));
    }
  }
  const example = useMemo(() => {
    const el: ElementData = {
      id: "sample",
      type: "text",
      x: 0,
      y: 0,
      w: obj.w,
      h: obj.h,
      content: obj.content ?? "",
      style: {
        fontFamily:
          kind === "code"
            ? "monospace"
            : doc.meta["x-defaultFont"] || "Segoe UI",
        fontSize: ({ equation: 33, code: 22, markdown: 28 } as Obj)[kind] ?? 21,
        ...state[obj.id]?.style,
        ...obj.style,
      },
      "x-kind": obj.type,
    };
    for (const field of [
      "source",
      "data",
      "language",
      "codeLines",
      "assetId",
      "alt",
      "crop",
      "fit",
      "mask",
      "caption",
    ])
      el["x-" + field] = obj[field];
    if (tabular) el["x-dataset"] = dataset;
    const meta = {
      "x-assets": assets,
      viewport: { width: obj.w, height: obj.h },
      "x-background": plan.document.meta["x-background"],
    };
    const camera = {
      x: obj.w / 2,
      y: obj.h / 2,
      zoom: 1,
      tiltX: 0,
      tiltY: 0,
      roll: 0,
      perspective: 1500,
    };
    return {
      document: { meta, steps: [] },
      steps: [],
      base: { elements: { sample: el }, camera, order: ["sample"] },
    } as Plan;
  }, [current, assets, dataset, plan, state]);
  const mathError = useMemo(
    () =>
      kind === "equation"
        ? renderFormula(
            document.createElement("span"),
            current.source ?? "",
            current.data?.display !== false,
          )
        : null,
    [kind, current.source, current.data?.display],
  );
  async function save() {
    lock(true);
    warn("");
    try {
      if (kind === "image" && !obj.assetId) throw Error(t("pickImage"));
      if (multi && !obj.data?.items?.length) throw Error(t("figureHint"));
      if (tabular && (!dataset.rows.length || !dataset.columns.length))
        throw Error(t("missingCell"));
      if (
        kind === "chart" &&
        !(obj.data?.series ?? dataset.columns.slice(1)).length
      )
        throw Error(t("noDataset"));
      if (kind === "markdown" && convert) {
        obj.content = fromMarkdown(current.source);
        obj.type = "text";
      }
      const commands: Obj[] = [];
      const used = new Set([
        obj.assetId,
        obj.data?.videoAssetId,
        ...(obj.data?.items ?? []).map((item: Obj) => item.assetId),
      ]);
      const known = new Set((doc.assets ?? []).map((a: Obj) => a.id));
      for (const a of newFiles)
        if (used.has(a.id) && !known.has(a.id)) {
          commands.push(record("assets", a));
          known.add(a.id);
        }
      if (tabular) commands.push(record("datasets", dataset));
      if (multi && !edit && selected.length) {
        // Retain original IDs (including existing step and link targets).
        // Their individual faces are hidden by the composite until ungrouped.
        for (const el of selected)
          commands.push({
            type: "update_content",
            scene_id: request.scene,
            element_id: el.id,
            patch: { visible: false },
          });
      }
      if (edit) {
        for (const key of Object.keys(obj))
          if (
            !["id", "type"].includes(key) &&
            JSON.stringify(obj[key]) === JSON.stringify(original[key])
          )
            delete obj[key];
      }
      commands.push(createOrEdit(props, obj, edit));
      await submit(props, commands, [obj.id]);
    } catch (e) {
      const message = e instanceof Error ? e.message : String(e);
      warn(message === "tempCreate" ? t(message) : message);
      lock(false);
    }
  }
  return (
    <Dialog
      view={view}
      title={t(kind)}
      close={close}
      wide
      footer={
        <>
          {error && <span className="problem">{error}</span>}
          <button onClick={close}>{t("cancel")}</button>
          <button
            className="primary"
            disabled={!!mathError || saving}
            onClick={save}
          >
            {t(edit ? "apply" : "addContent")}
          </button>
        </>
      }
    >
      <div className="author-grid">
        <div className="fields">
          {tabular ? (
            grid
          ) : isPicture(kind) ? (
            <>
              <Picture
                obj={obj}
                assets={assets}
                t={t}
                multiple={multi}
                change={change}
                add={add}
              />
              {!multi && obj.assetId && (
                <details open={!!obj.data?.videoAssetId}>
                  <summary>{t("attachMovie")}</summary>
                  <p className="hint">{t("attachMovieHint")}</p>
                  <label>
                    {t("movieFile")}
                    <input
                      type="file"
                      accept="video/mp4,.mp4"
                      disabled={saving}
                      onChange={async (e) => {
                        const file = e.currentTarget.files?.[0];
                        e.currentTarget.value = "";
                        if (!file) return;
                        lock(true);
                        warn("");
                        try {
                          const movie = await call<Obj>(
                            "ImportAsset",
                            file.name,
                            "video/mp4",
                            "",
                            encodeBytes(
                              new Uint8Array(await file.arrayBuffer()),
                            ),
                          );
                          files((p) => [...p, movie]);
                          update({ videoAssetId: movie.id });
                        } catch (err) {
                          warn(message(t, err));
                        } finally {
                          lock(false);
                        }
                      }}
                    />
                  </label>
                  {obj.data?.videoAssetId && (
                    <div className="panel-line">
                      <span className="file-name">
                        {[...newFiles, ...doc.assets].find(
                          (a) => a.id === obj.data.videoAssetId,
                        )?.filename || "MP4"}
                      </span>
                      <button onClick={() => update({ videoAssetId: "" })}>
                        {t("detachMovie")}
                      </button>
                    </div>
                  )}
                </details>
              )}
            </>
          ) : (
            <>
              {kind === "code" && (
                <div className="pair">
                  <label>
                    {t("language")}
                    <select
                      value={obj.language ?? "text"}
                      onChange={(e) => change({ language: e.target.value })}
                    >
                      {languages.map((k) => (
                        <option key={k} value={k}>
                          {k}
                        </option>
                      ))}
                    </select>
                  </label>
                  <Check
                    label={t("lineNumbers")}
                    value={obj.data?.numbers !== false}
                    change={(numbers) => update({ numbers })}
                  />
                </div>
              )}
              <label>
                {t(
                  kind === "equation"
                    ? "equationSource"
                    : kind === "code"
                      ? "source"
                      : "editMarkdown",
                )}
                <textarea
                  spellCheck={false}
                  className="code-source"
                  rows={kind === "equation" ? 5 : 10}
                  value={obj.source ?? obj.content ?? ""}
                  onChange={(e) => change({ source: e.target.value })}
                />
              </label>
              {kind === "equation" && (
                <>
                  <Check
                    label={t("blockMath")}
                    value={obj.data?.display !== false}
                    change={(display) => update({ display })}
                  />
                  {mathError && <p className="problem">{mathError.message}</p>}
                </>
              )}
              {kind === "markdown" && (
                <Check label={t("toRich")} value={convert} change={toggle} />
              )}
              {kind === "code" && (
                <label>
                  {t("highlightLines")}
                  <input
                    placeholder="2, 4-6"
                    value={obj.codeLines ?? ""}
                    onChange={(e) => change({ codeLines: e.target.value })}
                  />
                </label>
              )}
            </>
          )}
        </div>
        <div className="fields preview-field">
          <strong>{t("sourcePreview")}</strong>
          <Card plan={example} />
          <span className="hint">
            {Math.round(obj.w)} × {Math.round(obj.h)}
          </span>
        </div>
      </div>
    </Dialog>
  );
}

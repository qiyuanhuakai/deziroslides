import { placementOffset, freezeLabel } from "../engine/constraints";
import { useState, useMemo } from "react";
import { size, type Obj } from "../engine/plan";
import { type ToolProps, definitions, uid, record, patch } from "./authoring";
import { shortName } from "./children";
import {
  Commands,
  Impact,
  setScene,
  currentFrame,
  fieldLabel,
  stepItems,
} from "./semanticTools";
import { Field, Pick, items, options } from "./controls";
import { Check } from "./dataset";

const kinds = [
  "follow",
  "align",
  "arrange",
  "distribute",
  "connect",
  "anchor",
  "fit",
  "data",
  "visible",
];
const fields = (o?: Obj) => [
  o?.type === "text" ? "content" : o?.type === "edge" ? "label" : "text",
  "x",
  "y",
  "w",
  "h",
  "opacity",
  "style.fontSize",
  "style.color",
  "style.bg",
  "visible",
];
export function Relations(p: ToolProps) {
  const { doc, t, request } = p,
    sc = doc.scene,
    sid = sc.id;
  const nodes = definitions(sc),
    attached: Obj[] = sc.relations ?? [];
  const selected = request.ids ?? [];
  const { width, height } = size(p.view.plan);
  const frame = useMemo(() => currentFrame(p), [p.view.plan, p.view.index]);
  const offset = (
    kind: string,
    id: string,
    source: string,
    params: Obj = {},
  ) =>
    ["follow", "anchor"].includes(kind)
      ? placementOffset(
          frame,
          id,
          source,
          kind === "anchor",
          width,
          height,
          params,
        )
      : {};
  const [key, setKey] = useState(
    attached.find((v) => v.targetId === selected[0])?.id ?? "",
  );
  const existing = attached.find((v) => v.id === key);
  const [fresh] = useState(() => uid("relation"));
  const start = (kind: string, target?: string): Obj => {
    const id =
      kind === "fit"
        ? "camera"
        : kind === "connect"
          ? nodes.find((o) => o.type === "edge")?.id
          : (target ?? selected[0] ?? nodes.at(-1)?.id);
    const available = nodes
      .filter(
        (o) =>
          o.id !== id &&
          o.type !== "edge" &&
          (kind !== "anchor" || o.type !== "group"),
      )
      .map((o) => o.id);
    const others = [
      ...new Set([
        ...selected.filter((k) => available.includes(k)),
        ...available,
      ]),
    ];
    const dataset = doc.datasets?.[0];
    const params =
      kind === "data"
        ? {
            datasetId: dataset?.id,
            rowId: dataset?.rows[0]?.id,
            columnId: dataset?.columns[0]?.id,
            format: "text",
            property: fields(nodes.find((o) => o.id === id))[0],
          }
        : kind === "align"
          ? { axis: "x" }
          : kind === "arrange"
            ? { axis: "x", gap: 16, index: 1 }
            : offset(kind, id, others[0]);
    return {
      id: existing?.id ?? fresh,
      type: kind,
      targetId: id,
      params,
      sourceIds:
        kind === "data"
          ? []
          : kind === "fit" && selected.length
            ? selected
            : others.slice(0, ["distribute", "connect"].includes(kind) ? 2 : 1),
    };
  };
  const [edit, change] = useState<Obj>(() => existing ?? start("follow"));
  const [freeze, hold] = useState(true),
    [remove, drop] = useState(false);
  const [dataset, modify] = useState<Obj>();
  const { type, targetId } = edit;
  const params = edit.params ?? {},
    src: string[] = [
      ...(edit.sourceId ? [edit.sourceId] : []),
      ...(edit.sourceIds ?? []),
    ];
  const sources = nodes.filter(
    (o) =>
      o.type !== "edge" &&
      o.id !== targetId &&
      (type !== "anchor" || o.type !== "group"),
  );
  const target = nodes.find((o) => o.id === targetId);
  const set = (v: Obj) => change({ ...edit, ...v });
  const value = (key: string, v: any) =>
    set({ params: { ...params, [key]: v } });
  const num = (
    k: string,
    label: string,
    initial: number,
    min?: number,
    max?: number,
  ) => (
    <Field
      key={k}
      label={t(label)}
      value={params[k] ?? initial}
      type="number"
      min={min}
      max={max}
      change={(n) => value(k, n)}
    />
  );
  const data =
    dataset?.id === params.datasetId
      ? dataset
      : doc.datasets?.find((x: Obj) => x.id === params.datasetId);
  const cell = data?.rows.find((o: Obj) => o.id === params.rowId);
  const stepOpts = stepItems(sc);
  const groups = attached.filter((r) => r.id !== edit.id);
  if (!remove) groups.push(edit);
  const commands: Obj[] = [
    ...(dataset ? [record("datasets", dataset)] : []),
    setScene(sid, { relations: groups }),
  ];
  if (remove && freeze && existing && !existing.disabled) {
    const o = frame.elements[existing.targetId];
    const q = existing.params ?? {};
    const preserve: Obj = {};
    if (existing.type === "fit") {
      const { x, y, zoom } = frame.camera;
      commands.push({
        type: "set_camera",
        target: "base",
        scene_id: sid,
        patch: { x, y, zoom },
      });
    } else if (o) {
      if (existing.type === "anchor")
        Object.assign(preserve, freezeLabel(frame, o.id, width, height));
      else if (existing.type === "visible")
        preserve.visible = o.visible !== false;
      else if (existing.type === "connect")
        Object.assign(preserve, { from: o.from, to: o.to });
      else if (existing.type === "data") {
        const [field, sub] = (q.property ?? "content").split(".");
        if (sub && o[field]?.[sub] !== undefined)
          preserve[field] = { [sub]: o[field][sub] };
        else if (!sub && o[field] !== undefined) preserve[field] = o[field];
      } else {
        if (q.axis !== "y") preserve.x = o.x;
        if (q.axis !== "x") preserve.y = o.y;
      }
      if (Object.keys(preserve).length)
        commands.push({
          ...patch(sid, o.id, preserve),
          ...(existing.type === "anchor" ? { unset: ["anchor"] } : {}),
        });
    }
  }
  const updateSource = (i: number, id: string) => {
    const a = [...src];
    a[i] = id;
    set({
      sourceId: undefined,
      sourceIds: a,
      params: { ...params, ...offset(type, targetId, a[0], params) },
    });
  };
  const choose = (id: string) => {
    setKey(id);
    hold(true);
    drop(false);
    modify(undefined);
    change(
      attached.find((o) => o.id === id) ?? { ...start("follow"), id: fresh },
    );
  };
  const needs = ["connect", "distribute"].includes(type)
    ? 2
    : type === "data"
      ? 0
      : 1;
  const invalid =
    !remove &&
    (!targetId ||
      src.length < needs ||
      new Set(src).size !== src.length ||
      src.includes(targetId) ||
      (type === "data" && !data));
  return (
    <Commands
      p={p}
      commands={commands}
      disabled={invalid}
      extra={
        <>
          <Impact p={p} objects={[targetId, ...src]} />
          {invalid && <p className="hint">{t("semNoSource")}</p>}
          {!!existing && (
            <>
              <Check label={t("semUnbind")} value={remove} change={drop} />
              {remove && (target || type === "fit") && (
                <Check
                  label={t("semRemoveKeep")}
                  value={freeze}
                  change={hold}
                />
              )}
            </>
          )}
        </>
      }
    >
      <Pick
        label={t("semRuler")}
        options={[
          ["", t("semNewLink")],
          ...items(
            attached,
            (o) =>
              t("semKinds." + o.type) +
              " · " +
              shortName(
                nodes.find((v) => v.id === o.targetId) ?? { name: t("camera") },
              ),
          ),
        ]}
        value={key}
        change={choose}
      />
      {!remove && (
        <>
          <Pick
            label={t("semType")}
            options={options(t, kinds, "semKinds.")}
            value={type}
            change={(k) => {
              change({ ...start(k, target?.id), id: edit.id });
              modify(undefined);
            }}
          />
          {type !== "fit" && (
            <Pick
              label={t("semTargetNode")}
              options={items(
                nodes.filter(
                  (o) => (type === "connect") === (o.type === "edge"),
                ),
                shortName,
              )}
              value={targetId}
              change={(id) => {
                const newSources = src.includes(id)
                  ? start(type, id).sourceIds
                  : src;
                set({
                  targetId: id,
                  sourceId: undefined,
                  sourceIds: newSources,
                  params: {
                    ...params,
                    ...offset(type, id, newSources[0], params),
                  },
                });
              }}
            />
          )}
          {type === "fit" ? (
            <div className="slide-checks">
              {sources.map((o) => (
                <Check
                  key={o.id}
                  label={shortName(o)}
                  value={src.includes(o.id)}
                  change={(v) =>
                    set({
                      sourceId: undefined,
                      sourceIds: v
                        ? [...src, o.id]
                        : src.filter((k) => k !== o.id),
                    })
                  }
                />
              ))}
            </div>
          ) : (
            Array.from({ length: needs }, (_, i) => (
              <Pick
                key={i}
                label={t(i ? "semEndNode" : "semSourceNode")}
                options={items(sources, shortName)}
                value={src[i]}
                change={(id) => updateSource(i, id)}
              />
            ))
          )}
          {["follow", "align", "arrange", "distribute"].includes(type) && (
            <Pick
              label={t("semAxis")}
              value={params.axis ?? "both"}
              options={options(t, ["both", "x", "y"], "semAxis.")}
              change={(k) => value("axis", k)}
            />
          )}
          {["follow", "align", "anchor", "arrange", "distribute"].includes(
            type,
          ) && (
            <>
              <div className="pair">
                {num("dx", "semOffsetX", 0)}
                {num("dy", "semOffsetY", 0)}
              </div>
              <div className="pair">
                {num("u", "semU", type === "anchor" ? 0.5 : 0, 0, 1)}
                {num("v", "semV", type === "anchor" ? 0.5 : 0, 0, 1)}
              </div>
            </>
          )}
          {type === "arrange" && (
            <div className="pair">
              {num("index", "semN", 1, 0)}
              {num("gap", "semGap", 16)}
              {num("columns", "semColumns", params.axis === "y" ? 1 : 2, 1)}
            </div>
          )}
          {type === "distribute" && num("fraction", "semFraction", 0.5, 0, 1)}
          {type === "fit" && num("padding", "semFit", 40, 0)}
          {type === "visible" && (
            <Check
              label={t("semOpposite")}
              value={!!params.invert}
              change={(v) => value("invert", v)}
            />
          )}
          {type === "data" && (
            <>
              <Pick
                label={t("semDataset")}
                value={params.datasetId}
                options={items(doc.datasets)}
                change={(id) => {
                  const d = doc.datasets.find((x: Obj) => x.id === id);
                  modify(undefined);
                  set({
                    params: {
                      ...params,
                      datasetId: id,
                      columnId: d.columns[0]?.id,
                      rowId: d.rows[0]?.id,
                    },
                  });
                }}
              />
              {data && (
                <>
                  <div className="pair">
                    <Pick
                      label={t("semRow")}
                      value={params.rowId}
                      options={items(data.rows, (r: Obj) =>
                        String(r.values[data.columns[0]?.id] ?? r.id),
                      )}
                      change={(v) => value("rowId", v)}
                    />
                    <Pick
                      label={t("semColumn")}
                      options={items(data.columns)}
                      value={params.columnId}
                      change={(v) => value("columnId", v)}
                    />
                  </div>
                  {cell && (
                    <Field
                      label={t("semChangeSource")}
                      value={cell.values[params.columnId]}
                      change={(v) =>
                        modify({
                          ...data,
                          rows: data.rows.map((o: Obj) =>
                            o.id === cell.id
                              ? {
                                  ...o,
                                  values: {
                                    ...o.values,
                                    [params.columnId]:
                                      typeof o.values[params.columnId] ===
                                        "number" && v !== ""
                                        ? Number(v)
                                        : v,
                                  },
                                }
                              : o,
                          ),
                        })
                      }
                    />
                  )}
                  <div className="pair">
                    <Pick
                      label={t("semProperty")}
                      options={fields(target).map((k) => [k, fieldLabel(t, k)])}
                      value={params.property}
                      change={(v) => value("property", v)}
                    />
                    <Pick
                      label={t("semFormat")}
                      options={options(t, ["text", "number", "percent"])}
                      value={params.format ?? "text"}
                      change={(v) => value("format", v)}
                    />
                  </div>
                  <div className="pair">
                    {["missing", "null"].map((k) => (
                      <Pick
                        key={k}
                        label={t(k === "missing" ? "semMissing" : "semNull")}
                        options={[
                          ["error", t("semFail")],
                          ["hide", t("semHide")],
                          ["empty", t("semEmpty")],
                          ["fallback", t("semFallback")],
                        ]}
                        value={params[k] ?? "error"}
                        change={(v) => value(k, v)}
                      />
                    ))}
                  </div>
                  {[params.missing, params.null].includes("fallback") && (
                    <Field
                      label={t("semFallback")}
                      value={params.fallback}
                      change={(v) => value("fallback", v)}
                    />
                  )}
                  <p className="hint">{t("semWithSource")}</p>
                </>
              )}
            </>
          )}
          {!!stepOpts.length && (
            <div className="pair">
              <Pick
                label={t("semFrom")}
                options={[["", t("base")], ...stepOpts]}
                value={edit.fromStep}
                change={(id) => set({ fromStep: id || undefined })}
              />
              <Pick
                label={t("semTo")}
                options={[["", t("semUntilEnd")], ...stepOpts]}
                value={edit.toStep}
                change={(id) => set({ toStep: id || undefined })}
              />
            </div>
          )}
          <div className="pair">
            <Check
              label={t("semDisabled")}
              value={edit.disabled}
              change={(disabled) => set({ disabled })}
            />
            <Check
              label={t("semSoft")}
              value={edit.strength === "soft"}
              change={(v) => set({ strength: v ? "soft" : "hard" })}
            />
          </div>
          {edit.strength === "soft" && (
            <Field
              label={t("semPriority")}
              type="number"
              value={edit.priority ?? 0}
              change={(priority) => set({ priority })}
            />
          )}
        </>
      )}
    </Commands>
  );
}

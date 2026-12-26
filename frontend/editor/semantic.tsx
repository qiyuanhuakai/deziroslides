import { useEffect, useState } from "react";
import { call, type View } from "../bridge";
import type { Obj } from "../engine/plan";
import { uid, record, definitions, type ToolProps } from "./authoring";
import { Check } from "./dataset";
import { roles } from "./structure";
import { Field, Pick, items, options } from "./controls";
import {
  Commands,
  Impact,
  useElement,
  sceneItem,
  dropItem,
  cleanText,
  escapeText,
  fieldLabel,
} from "./semanticTools";
import { Relations } from "./relations";
import { Components } from "./components";
import { ControlForm } from "./controlForm";
import { Brief, Beats } from "./outline";
import { VisualEditor } from "./visual";
import { ProposalEditor } from "./proposal";

export const semanticTools = [
  "semanticObject",
  "relationEditor",
  "componentEditor",
  "controlEditor",
  "guardEditor",
  "briefEditor",
  "beatEditor",
  "proposalEditor",
  "visualEditor",
];
export function SemanticTools(p: ToolProps) {
  switch (p.request.kind) {
    case "guardEditor":
      return <Rules {...p} />;
    case "relationEditor":
      return <Relations {...p} />;
    case "componentEditor":
      return <Components {...p} />;
    case "controlEditor":
      return <ControlForm {...p} />;
    case "briefEditor":
      return <Brief {...p} />;
    case "beatEditor":
      return <Beats {...p} />;
    case "visualEditor":
      return <VisualEditor {...p} />;
    case "proposalEditor":
      return <ProposalEditor {...p} />;
    default:
      return <Semantic {...p} />;
  }
}
function Semantic(p: ToolProps) {
  const { id, o, chooser } = useElement(p);
  const [tab, choose] = useState("semanticObject");
  return o ? (
    <EntityForm
      key={id + tab}
      p={p}
      o={o}
      tab={tab}
      heading={
        <>
          {chooser}
          <Pick
            label={p.t("semSetting")}
            options={options(p.t, [
              "semanticObject",
              "semReplace",
              "semRestore",
            ])}
            value={tab}
            change={choose}
          />
        </>
      }
    />
  ) : (
    <Commands p={p} disabled commands={[]}>
      {p.t("semNoObject")}
    </Commands>
  );
}
function EntityForm({
  p,
  o,
  tab,
  heading,
}: {
  p: ToolProps;
  o: Obj;
  tab: string;
  heading: React.ReactNode;
}) {
  const { doc, t, request } = p;
  const sc = doc.scene,
    sid = sc.id;
  const entities: Obj[] = doc.entities ?? [];
  const ref: Obj =
    (sc.occurrences ?? []).find((v: Obj) => v.elementId === o.id) ?? {};
  const [fresh] = useState(() => uid("entity")),
    [instance] = useState(() => uid("use"));
  const initial = entities.find((e) => e.id === ref.entityId);
  const [draft, edit] = useState<Obj>(
    initial ?? {
      name: cleanText(
        o.name || o.text || o.content || o.label || o.alt || "",
      ).slice(0, 65),
      role: "subject",
    },
  );
  const [kind, setKind] = useState(o.type),
    [shape, setShape] = useState(o.shape ?? "rect");
  const [action, set] = useState("semKeep");
  const field =
    o.type === "text"
      ? "content"
      : o.type === "edge"
        ? "label"
        : o.type === "shape"
          ? "text"
          : "";
  const [content, write] = useState(
    cleanText(ref.overrides?.[field] ?? initial?.defaults?.[field] ?? o[field]),
  );
  const [which, select] = useState("");
  const [assetId, pick] = useState(o.assetId ?? "");
  const entityId = draft.id || fresh;
  const scenes: Obj[] = doc.scenes.filter((s: Obj) =>
    s.occurrences?.some((r: Obj) => r.entityId === entityId),
  );
  const count = scenes.flatMap((s) =>
    s.occurrences.filter((r: Obj) => r.entityId === entityId),
  ).length;
  const occurrence = {
    ...ref,
    id: ref.id ?? instance,
    entityId,
    elementId: o.id,
    overrides: { ...ref.overrides },
  };
  const next: Obj = { ...draft, id: entityId, inferred: false };
  const text = field === "content" ? escapeText(content) : content;
  if (action === "semShared") {
    next.defaults = { ...next.defaults, [field]: text };
    delete occurrence.overrides[field];
  }
  if (action === "semLocal") occurrence.overrides[field] = text;
  if (action === "semInherited") delete occurrence.overrides[field];
  const values: Obj[] =
    sc.overrides?.filter((x: Obj) => x.targetId === o.id) ?? [];
  const commands: Obj[] = [];
  let disabled = false;
  if (tab === "semanticObject") {
    if (action === "semDetach")
      commands.push({
        type: "split_entity",
        scene_id: sid,
        occurrence_id: ref.id,
        new_entity_id: fresh,
        name: draft.name,
      });
    else if (action === "semUnbind") {
      commands.push(dropItem(sid, "occurrences", ref.id));
    } else {
      commands.push(
        record("entities", next),
        sceneItem(sid, "occurrences", occurrence),
      );
    }
    disabled = !draft.name?.trim() || !draft.role;
  } else if (tab === "semReplace") {
    const element =
      kind === "text"
        ? { type: kind, content: escapeText(content) }
        : kind === "image"
          ? { type: kind, assetId, alt: content }
          : { type: kind, text: content, shape };
    commands.push({
      type: "replace_object",
      scene_id: sid,
      element_id: o.id,
      element,
    });
    disabled =
      ["edge", "group"].includes(o.type) || (kind === "image" && !assetId);
  } else {
    if (which.startsWith("occ.")) {
      delete occurrence.overrides[which.slice(4)];
      commands.push(sceneItem(sid, "occurrences", occurrence));
    } else if (which) commands.push(dropItem(sid, "overrides", which));
    disabled = !which;
  }
  return (
    <Commands
      p={p}
      commands={commands}
      disabled={disabled}
      select={[o.id]}
      extra={
        <>
          <Impact
            p={p}
            pages={Math.max(1, scenes.length)}
            instances={count}
            objects={[o.id]}
          />
          {scenes.length > 0 && (
            <small className="hint">
              {scenes
                .map(
                  (s) =>
                    s.title ||
                    doc.slides.find((x: Obj) => x.sceneId === s.id)?.title ||
                    s.id,
                )
                .join(" · ")}
            </small>
          )}
        </>
      }
    >
      {heading}
      {tab === "semanticObject" && (
        <>
          <Pick
            label={t("semEntity")}
            value={draft.id ?? ""}
            options={[["", t("semNew")], ...items(entities)]}
            change={(v) => {
              edit(
                entities.find((e) => e.id === v) ?? {
                  role: "subject",
                  name: "",
                },
              );
              set("semKeep");
            }}
          />
          <Field
            label={t("semName")}
            value={draft.name}
            change={(name) => edit({ ...draft, name })}
          />
          <div className="pair">
            <Pick
              label={t("semRole")}
              value={draft.role}
              options={options(t, roles, "semRole.")}
              change={(role) => edit({ ...draft, role })}
            />
            <span className="sem-badge">
              {t(draft.inferred ? "semInferred" : "semConfirmed")}
            </span>
          </div>
          <Field
            label={t("semSource")}
            value={draft.source}
            change={(source) => edit({ ...draft, source })}
          />
          <Field
            label={t("semDescription")}
            value={draft.description}
            change={(description) => edit({ ...draft, description })}
          />
          <Pick
            label={t("semScope")}
            value={action}
            options={options(t, [
              "semKeep",
              ...(field ? ["semLocal", "semShared", "semInherited"] : []),
              ...(ref.id && ref.entityId === entityId
                ? ["semDetach", "semUnbind"]
                : []),
            ])}
            change={set}
          />
          {["semLocal", "semShared"].includes(action) && (
            <Field label={t("semContent")} value={content} change={write} />
          )}
        </>
      )}
      {tab === "semReplace" && (
        <>
          <Pick
            label={t("semType")}
            value={kind}
            options={options(t, ["shape", "text", "image"])}
            change={setKind}
          />
          {kind === "shape" && (
            <Pick
              label={t("shape")}
              options={options(t, ["rect", "ellipse", "diamond", "triangle"])}
              value={shape}
              change={setShape}
            />
          )}
          {kind === "image" && (
            <Pick
              label={t("image")}
              options={[
                ["", t("semFind")],
                ...items(
                  doc.assets.filter((a: Obj) =>
                    a.mediaType.startsWith("image/"),
                  ),
                ),
              ]}
              value={assetId}
              change={pick}
            />
          )}
          <Field label={t("semContent")} value={content} change={write} />
          <p className="hint">{t("semReplaceHint")}</p>
        </>
      )}
      {tab === "semRestore" && (
        <Pick
          label={t("semOverride")}
          options={[
            ["", t("semNone")],
            ...Object.keys(ref.overrides ?? {}).map((k): [string, string] => [
              "occ." + k,
              fieldLabel(t, k),
            ]),
            ...items(
              values,
              (o) =>
                fieldLabel(t, o.property) + " · " + (o.stepId || t("global")),
            ),
          ]}
          value={which}
          change={select}
        />
      )}
    </Commands>
  );
}
export const properties = [
  "object",
  "text",
  "layout",
  "style",
  "data",
  "animation",
  "camera",
  "notes",
  "position",
  "offset",
];
function Rules(p: ToolProps) {
  const { doc, view, t, request } = p;
  const ids = request.ids ?? [],
    sid = request.scene;
  const [scope, setScope] = useState(ids.length ? "selection" : "scene"),
    [prop, setProp] = useState("object"),
    [level, protect] = useState("locked"),
    [tree, subtree] = useState(false);
  const [dataset, choose] = useState(doc.datasets?.[0]?.id ?? "");
  const [rows, load] = useState<Obj[]>([]);
  useEffect(() => {
    call<Obj[]>(
      "Structure",
      request.revision,
      JSON.stringify({ scene_id: sid }),
    ).then(load);
  }, [request.revision, sid]);
  const [keys] = useState(() =>
    Array.from({ length: Math.max(1, ids.length) }, () => uid("guard")),
  );
  const where: Obj =
    scope === "book"
      ? {}
      : scope === "slide"
        ? { slideId: view.navigator!.current }
        : scope === "step"
          ? { sceneId: sid, stepId: doc.scene.steps[view.index - 1]?.id }
          : scope === "data"
            ? { collection: "datasets", recordId: dataset }
            : { sceneId: sid };
  const old: Obj[] = doc.protections ?? [];
  const targets = scope === "selection" ? ids : [""];
  const same = (x: Obj) =>
    ["slideId", "sceneId", "stepId", "recordId", "collection"].every(
      (k) => x[k] === where[k],
    ) &&
    targets.includes(x.elementId ?? "") &&
    x.property === prop;
  const result = old.filter((o) => !same(o));
  if (level !== "normal")
    targets.forEach((id, i) =>
      result.push({
        ...where,
        property: prop,
        level,
        id:
          old.find((x) => same(x) && (x.elementId ?? "") === id)?.id ?? keys[i],
        ...(id ? { elementId: id, subtree: tree } : {}),
      }),
    );
  const affected = rows.filter((r) => ids.includes(r.element_id));
  const rules = old.filter(
    (o) => same(o) || affected.some((r) => r.protections?.includes(o.id)),
  );
  const origins = affected.flatMap((o) =>
    Object.entries(o.origins ?? {}).map(([k, v]) => [
      String(o.name),
      fieldLabel(t, k),
      t("semOrigin." + v),
    ]),
  );
  return (
    <ToolDialogGuard p={p} changes={result}>
      <div className="author-grid">
        <div className="fields">
          <Pick
            label={t("semScope")}
            options={options(
              t,
              [
                ...(ids.length ? ["selection"] : []),
                "scene",
                "slide",
                "book",
                ...(view.index ? ["step"] : []),
                ...(doc.datasets?.length ? ["data"] : []),
              ],
              "semScope.",
            )}
            value={scope}
            change={(v) => {
              setScope(v);
              if (v === "data") setProp("data");
            }}
          />
          {scope === "data" && (
            <Pick
              label={t("semDataset")}
              options={items(doc.datasets)}
              value={dataset}
              change={choose}
            />
          )}
          <Pick
            label={t("semProperty")}
            options={options(
              t,
              scope === "data" ? ["data"] : properties,
              "semProp.",
            )}
            value={prop}
            change={setProp}
          />
          <Pick
            label={t("semLevel")}
            options={options(t, ["normal", "prefer", "locked"], "semLevel.")}
            value={level}
            change={protect}
          />
          {scope === "selection" && (
            <Check label={t("semSubtree")} value={tree} change={subtree} />
          )}
          <p className="hint">{t("semGuardHelp")}</p>
          <b>{t("semFilterRules")}</b>
          {!rules.length && <small>{t("semEmptyRules")}</small>}
          {rules.map((r) => (
            <div className="sem-line" key={r.id}>
              <span>
                {r.elementId ||
                  r.slideId ||
                  r.sceneId ||
                  r.recordId ||
                  t("semScope.book")}
              </span>
              <b>{t("semProp." + (r.property || "object"))}</b>
              <span>{t("semLevel." + r.level)}</span>
            </div>
          ))}
        </div>
        <div className="fields">
          <b>{t("semOrigin")}</b>
          {origins.length
            ? origins.map(([name, k, v], i) => (
                <div className="sem-line" key={i}>
                  <span>{name}</span>
                  <span>{k}</span>
                  <b>{v}</b>
                </div>
              ))
            : t("semUnknown")}
        </div>
      </div>
    </ToolDialogGuard>
  );
}
import { ToolDialog } from "./toolDialog";
import { submit } from "./authoring";
function ToolDialogGuard({
  p,
  changes,
  children,
}: {
  p: ToolProps;
  changes: Obj[];
  children: React.ReactNode;
}) {
  return (
    <ToolDialog
      tool={p}
      wide
      apply={() =>
        submit(p, [{ type: "edit_protections", protections: changes }])
      }
    >
      {children}
    </ToolDialog>
  );
}

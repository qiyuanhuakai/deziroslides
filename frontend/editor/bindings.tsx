import { useState } from "react";
import type { Obj } from "../engine/plan";
import { bindingKey } from "../engine/expressions";
import { definitions, record, submit, uid, type ToolProps } from "./authoring";
import { Field, Pick, items, options } from "./controls";
import { Check } from "./dataset";
import { sceneChange, shortName } from "./children";
import {
  EntryBar,
  cell,
  Cell,
  Expression,
  Constant,
  direct,
  replaceRow,
  variableList,
} from "./expression";
import { Tryout } from "./simulation";
import { ToolDialog, usePreview } from "./toolDialog";
function dataType(prop: string) {
  return prop === "target"
    ? "target"
    : prop === "visible"
      ? "boolean"
      : [
            "text",
            "content",
            "value",
            "label",
            "style.bg",
            "style.color",
            "style.border",
            "style.stroke",
          ].includes(prop)
        ? "string"
        : "number";
}
const propsFor = (target?: Obj) =>
  !target
    ? ["target", "zoom", "tiltX", "tiltY", "roll", "perspective", "x", "y"]
    : [
        ...(["shape", "text", "edge"].includes(target.type)
          ? [
              target.type === "text"
                ? "content"
                : target.type === "edge"
                  ? "label"
                  : "text",
            ]
          : []),
        ...(target.datasetId ? ["data"] : []),
        "visible",
        "opacity",
        ...(target.type === "edge"
          ? ["style.stroke", "style.strokeWidth"]
          : [
              "x",
              "y",
              "z",
              "scale",
              "rotateX",
              "rotateY",
              "rotateZ",
              ...(target.type === "group"
                ? []
                : [
                    "w",
                    "h",
                    "style.bg",
                    "style.color",
                    "style.border",
                    "style.fontSize",
                    "style.radius",
                  ]),
            ]),
      ];
export function Bindings(tool: ToolProps) {
  const { t, request, doc } = tool;
  const objects = definitions(doc.scene);
  const [group, pickGroup] = useState("varGroup");
  const [variables, setVars] = useState<Obj[]>(() => variableList(doc));
  const [globals, share] = useState<string[]>(
    () => doc.variables?.map((v: Obj) => v.id) ?? [],
  );
  const [bindings, setB] = useState<Obj[]>(doc.scene.bindings ?? []);
  const [v, index] = useState(0);
  const [b, choose] = useState(
    Math.max(
      0,
      bindings.findIndex((x) => x.targetId === request.ids?.[0]),
    ),
  );
  const variable = variables[v],
    binding = bindings[b];
  const vars = variables.filter((x) => !globals.includes(x.id)),
    all = variables.filter((x) => globals.includes(x.id));
  const draft = {
    ...doc,
    variables: all,
    scene: { ...doc.scene, variables: vars, bindings },
  };
  const commands = [
    ...(doc.variables ?? [])
      .filter((o: Obj) => !all.some((v) => v.id === o.id))
      .map((o: Obj) => ({
        type: "delete_record",
        collection: "variables",
        id: o.id,
      })),
    ...all
      .filter((v) => !doc.variables?.includes(v))
      .map((v) => record("variables", v)),
    sceneChange(request.scene, { variables: vars, bindings }),
  ];
  const preview = usePreview(tool, commands);
  const edit = (patch: Obj) => setVars(replaceRow(variables, v, patch));
  const bind = (patch: Obj) => setB(replaceRow(bindings, b, patch));
  const useTarget = (id: string, prop?: string) => {
    const target = objects.find((o) => o.id === id);
    const property = prop ?? propsFor(target)[0],
      type = dataType(property);
    const variable = variables.find(
      (v) => v.type === type || type === "string",
    );
    const table = doc.datasets?.find((d: Obj) => d.id === target?.datasetId);
    const fallback = direct(type);
    return {
      targetId: id,
      property,
      expr: variable ? { var: variable.id } : fallback,
      fallback,
      ...(property === "data"
        ? cell(table)
        : { datasetId: undefined, rowId: undefined, columnId: undefined }),
    };
  };
  const target = objects.find((o) => o.id === binding?.targetId);
  const type = dataType(binding?.property);
  const properties = propsFor(target);
  const labels: Obj = {
    content: "text",
    text: "text",
    visible: "visible",
    opacity: "opacity",
    target: "propTarget",
    data: "propData",
    "style.bg": "fill",
    "style.color": "textColor",
    "style.fontSize": "fontSize",
    "style.border": "border",
    "style.stroke": "stroke",
    "style.strokeWidth": "strokeWidth",
    "style.radius": "radius",
  };
  return (
    <ToolDialog
      tool={tool}
      wide
      disabled={preview.pending || !!preview.problem}
      reason={preview.problem}
      apply={() => submit(tool, commands)}
    >
      <div className="author-grid">
        <div className="fields bindings-form">
          <div className="panel-line">
            {["varGroup", "bindingGroup"].map((key, i) => (
              <button
                key={key}
                data-group={key}
                aria-pressed={key === group}
                onClick={() => pickGroup(key)}
              >
                {t(key)} · {i ? bindings.length : variables.length}
              </button>
            ))}
          </div>
          {group === "varGroup" ? (
            <>
              <EntryBar
                rows={variables}
                i={v}
                choose={index}
                save={setVars}
                label={t("chooseVariable")}
                t={t}
                create={() => ({
                  id: uid("v"),
                  title: t("chooseVariable") + " " + (variables.length + 1),
                  type: "number",
                  initial: 0,
                })}
              />
              {!variable ? (
                <p className="hint">{t("noVariable")}</p>
              ) : (
                <>
                  <div className="pair">
                    <Field
                      label={t("variableName")}
                      value={variable.title ?? variable.id}
                      change={(title) => edit({ title })}
                    />
                    <Pick
                      label={t("variableType")}
                      value={variable.type}
                      options={options(
                        t,
                        ["number", "string", "boolean", "ids", "enum"],
                        "v_",
                      )}
                      change={(type) => {
                        const options =
                          type === "enum" ? ["A", "B"] : undefined;
                        edit({
                          type,
                          options,
                          initial: direct(type, { options }),
                          default: undefined,
                        });
                      }}
                    />
                  </div>
                  {variable.type === "enum" && (
                    <label>
                      {t("variableOptions")}
                      <textarea
                        rows={3}
                        value={variable.options.join("\n")}
                        onChange={(e) => {
                          const options = e.target.value.split("\n");
                          edit({
                            options,
                            initial: options.includes(variable.initial)
                              ? variable.initial
                              : options[0],
                          });
                        }}
                      />
                    </label>
                  )}
                  <Constant
                    type={variable.type}
                    value={
                      variable.initial ??
                      variable.default ??
                      direct(variable.type, variable)
                    }
                    def={variable}
                    t={t}
                    doc={draft}
                    label={t("initialValue")}
                    change={(initial) => edit({ initial, default: undefined })}
                  />
                  <Check
                    label={t("sessionWide")}
                    value={
                      variable.scope === "session" || variable.shared === true
                    }
                    change={(yes) => {
                      share(
                        yes
                          ? [...new Set([...globals, variable.id])]
                          : globals.filter((v) => v !== variable.id),
                      );
                      edit({
                        scope: yes ? "session" : "local",
                        shared: undefined,
                      });
                    }}
                  />
                  <small className="hint">ID　{variable.id}</small>
                </>
              )}
            </>
          ) : (
            <>
              <EntryBar
                rows={bindings}
                i={b}
                choose={choose}
                save={setB}
                label={t("bindingGroup")}
                t={t}
                name={bindingKey}
                create={() =>
                  useTarget(request.ids?.[0] ?? objects[0]?.id ?? "camera")
                }
              />
              {!binding ? (
                <p className="hint">{t("noBinding")}</p>
              ) : (
                <>
                  <div className="pair">
                    <Pick
                      label={t("boundObject")}
                      value={binding.targetId}
                      options={[
                        ["camera", t("camera")],
                        ...items(objects, shortName),
                      ]}
                      change={(id) => bind(useTarget(id))}
                    />
                    <Pick
                      label={t("boundProperty")}
                      value={binding.property}
                      options={properties.map((k) => [k, t(labels[k] ?? k)])}
                      change={(key) => bind(useTarget(binding.targetId, key))}
                    />
                  </div>
                  {binding.property === "data" && (
                    <Cell
                      table={doc.datasets?.find(
                        (d: Obj) => d.id === target?.datasetId,
                      )}
                      v={binding}
                      t={t}
                      change={bind}
                    />
                  )}
                  <Expression
                    doc={draft}
                    t={t}
                    value={binding.expr}
                    def={{ type }}
                    inputs={false}
                    label={t("expressionSource")}
                    change={(expr) => bind({ expr })}
                  />
                  <Constant
                    type={type}
                    label={t("errorDefault")}
                    value={binding.fallback ?? direct(type)}
                    change={(fallback) => bind({ fallback })}
                    t={t}
                    doc={draft}
                  />
                </>
              )}
            </>
          )}
        </div>
        <Tryout
          tool={tool}
          plan={preview.plan}
          selected={group === "bindingGroup" ? binding?.targetId : undefined}
        />
      </div>
    </ToolDialog>
  );
}

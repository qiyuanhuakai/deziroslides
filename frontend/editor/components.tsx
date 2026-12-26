import { useState } from "react";
import type { Obj } from "../engine/plan";
import { definitions, type ToolProps, uid, record } from "./authoring";
import { Pick, Field, items, options } from "./controls";
import { Check } from "./dataset";
import { Commands, Impact, fieldLabel, sceneItem, has } from "./semanticTools";
import { shortName, sceneName } from "./children";
import { MemberEditor } from "./members";
import { Examples } from "./examples";

function ParameterField({
  p,
  param,
  value,
  change,
}: {
  p: ToolProps;
  param: Obj;
  value: any;
  change: (v: any) => void;
}) {
  const { t, doc } = p;
  const label =
    (param[p.view.prefs.language === "zh" ? "labelZh" : "labelEn"] ||
      param.label ||
      param.id) + (param.unit ? " · " + param.unit : "");
  switch (param.type) {
    case "boolean":
      return <Check label={label} value={!!value} change={change} />;
    case "enum":
      return (
        <Pick
          label={label}
          value={value}
          options={param.options}
          change={change}
        />
      );
    case "image":
      return (
        <Pick
          label={label}
          value={value}
          options={items(
            doc.assets.filter((a: Obj) => a.mediaType?.startsWith("image/")),
          )}
          change={change}
        />
      );
    case "reference":
      return (
        <Pick
          label={label}
          value={value}
          options={items(definitions(doc.scene), shortName)}
          change={change}
        />
      );
    case "list":
      return (
        <label>
          {label}
          <textarea
            value={value.join("\n")}
            placeholder={t("paramList")}
            onChange={(e) => change(e.target.value.split("\n"))}
          />
        </label>
      );
    case "richText":
      return (
        <label>
          {label}
          <textarea value={value} onChange={(e) => change(e.target.value)} />
        </label>
      );
    case "table":
      return (
        <Pick
          label={label}
          options={items(doc.datasets)}
          value={typeof value === "string" ? value : value?.id}
          change={change}
        />
      );
    default:
      return (
        <Field
          label={label}
          type={["number", "color"].includes(param.type) ? param.type : "text"}
          value={value}
          min={param.min}
          max={param.max}
          change={change}
        />
      );
  }
}
const family = (def: Obj) => def.family || def.name;
export function Components(p: ToolProps) {
  const { doc, request, t } = p;
  const all: Obj[] = doc.scene.instances ?? [],
    instances = all.filter((v) =>
      Object.values(v.slots).some((id) => request.ids?.includes(id as string)),
    );
  const [id, choose] = useState(instances[0]?.id ?? all[0]?.id ?? "");
  const [mode, tab] = useState(
    all.length
      ? "paramEditor"
      : request.ids?.length
        ? "paramBuild"
        : "paramExample",
  );
  const inst = all.find((x) => x.id === id);
  const def: Obj = doc.components?.find((d: Obj) => d.id === inst?.componentId);
  const tools = [
    "paramExample",
    "paramBuild",
    "memberLayoutTool",
    ...(all.length
      ? ["paramEditor", "paramCopy", "paramVersion", "paramUpgrade"]
      : []),
  ];
  const header = (
    <>
      <Pick
        label={t("semSetting")}
        options={options(t, tools)}
        value={mode}
        change={tab}
      />
      {mode !== "paramBuild" &&
        mode !== "paramExample" &&
        mode !== "memberLayoutTool" && (
          <Pick
            label={t("paramSelect")}
            options={items(all, (v) => {
              const name = doc.components.find(
                (d: Obj) => d.id === v.componentId,
              );
              const source = definitions(doc.scene).find((x) =>
                Object.values(v.slots).includes(x.id),
              );
              return (
                name.name +
                " · v" +
                name.version +
                " · " +
                (source ? shortName(source) : v.id)
              );
            })}
            value={id}
            change={choose}
          />
        )}
    </>
  );
  if (mode === "paramExample") return <Examples p={p} header={header} />;
  if (mode === "memberLayoutTool")
    return <MemberEditor p={p} header={header} />;
  if (mode === "paramBuild") return <Create p={p} header={header} />;
  return <Manage key={id + mode} {...{ p, inst: inst!, def, mode, header }} />;
}
function Manage({
  p,
  inst,
  def,
  mode,
  header,
}: {
  p: ToolProps;
  inst: Obj;
  def: Obj;
  mode: string;
  header: React.ReactNode;
}) {
  const { doc, t, request } = p,
    sid = request.scene;
  const [values, set] = useState<Obj>({ ...inst.values }),
    [pin, fix] = useState(!!inst.pinned),
    [detach, unlink] = useState(false),
    [copy, duplicate] = useState(false);
  const [nextId] = useState(() => uid("component"));
  const [mapping, map] = useState<Obj>({});
  const familyDefs: Obj[] = doc.components.filter(
    (v: Obj) => family(v) === family(def),
  );
  const newer = familyDefs
    .filter((d) => d.version > def.version)
    .sort((a, b) => b.version - a.version);
  const [version, pick] = useState(newer[0]?.id);
  const uses = (doc.scenes as Obj[]).flatMap((s) =>
    ((s.instances ?? []) as Obj[])
      .filter((i) => i.componentId === def.id)
      .map((i) => ({ scene: s, ins: i, key: s.id + "/" + i.id })),
  );
  const [chosen, select] = useState<string[]>(
    inst.pinned ? [] : [sid + "/" + inst.id],
  );
  const [defaults, edit] = useState<Obj>(
    Object.fromEntries(def.parameters.map((v: Obj) => [v.id, v.default])),
  );
  const next =
    mode === "paramVersion"
      ? {
          ...def,
          id: nextId,
          version: Math.max(...familyDefs.map((d) => d.version)) + 1,
          parameters: def.parameters.map((v: Obj) => ({
            ...v,
            default: defaults[v.id],
          })),
        }
      : newer.find((d) => d.id === version);
  const commands: Obj[] = [];
  if (mode === "paramEditor") {
    const common = {
      type: "set_parameter",
      scene_id: sid,
      instance_id: inst.id,
    };
    if (detach) commands.push({ ...common, type: "detach_instance" });
    else {
      if (pin !== !!inst.pinned) commands.push({ ...common, pinned: pin });
      for (const param of def.parameters) {
        const key = param.id;
        if (values[key] === inst.values?.[key]) continue;
        commands.push({
          ...common,
          parameter_id: key,
          value: values[key],
          reset: !has(values, key),
        });
      }
    }
  } else if (mode === "paramCopy") {
    commands.push({
      type: "duplicate_instance",
      instance_id: inst.id,
      scene_id: sid,
      step_id: doc.scene.steps[p.view.index - 1]?.id,
      copy_data: copy,
    });
  } else if (next) {
    if (mode === "paramVersion") commands.push(record("components", next));
    for (const s of doc.scenes) {
      const ids = uses
        .filter(
          (v) => s.id === v.scene.id && chosen.includes(v.key) && !v.ins.pinned,
        )
        .map((v) => v.ins.id);
      if (ids.length)
        commands.push({
          type: "upgrade_instances",
          scene_id: s.id,
          instance_ids: ids,
          component_id: next.id,
          mapping,
        });
    }
  }
  const upgrading = mode === "paramVersion" || mode === "paramUpgrade";
  return (
    <Commands
      p={p}
      commands={commands}
      extra={
        <>
          <Impact
            p={p}
            objects={Object.values(inst.slots)}
            pages={
              upgrading
                ? new Set(
                    uses
                      .filter((u) => chosen.includes(u.key))
                      .map((x) => x.scene.id),
                  ).size
                : 1
            }
            instances={upgrading ? chosen.length : 1}
          />
          {upgrading && (
            <>
              <p className="hint">{t("paramNewVersion")}</p>
              {uses.map((u) => (
                <label key={u.key} className="check">
                  <input
                    type="checkbox"
                    checked={chosen.includes(u.key)}
                    disabled={u.ins.pinned}
                    onChange={(e) =>
                      select(
                        e.target.checked
                          ? [...chosen, u.key]
                          : chosen.filter((k) => k !== u.key),
                      )
                    }
                  />
                  {sceneName(doc, u.scene)} ·{" "}
                  {shortName(
                    u.scene.elements.find((o: Obj) =>
                      Object.values(u.ins.slots).includes(o.id),
                    ) ?? u.ins,
                  )}
                  {u.ins.pinned ? " · " + t("semHeld") : ""}
                </label>
              ))}
            </>
          )}
          <small className="hint">{t("paramInternals")}</small>
        </>
      }
    >
      {header}
      {mode === "paramCopy" && (
        <>
          <Check label={t("paramDuplicate")} value={copy} change={duplicate} />
          {!copy && <p>{t("paramSource")}</p>}
        </>
      )}
      {mode === "paramEditor" && (
        <>
          <Check label={t("paramPinned")} value={pin} change={fix} />
          <Check label={t("paramDetach")} value={detach} change={unlink} />
          {!detach &&
            def.parameters.map((param: Obj) => (
              <div key={param.id} className="sem-param">
                <ParameterField
                  p={p}
                  param={param}
                  value={values[param.id] ?? param.default}
                  change={(v) => set({ ...values, [param.id]: v })}
                />
                <button
                  disabled={!has(values, param.id)}
                  onClick={() => {
                    const n = { ...values };
                    delete n[param.id];
                    set(n);
                  }}
                >
                  {t(has(values, param.id) ? "semReset" : "paramDefault")}
                </button>
              </div>
            ))}
        </>
      )}
      {upgrading && (
        <>
          {mode === "paramUpgrade" && (
            <Pick
              label={t("paramTarget")}
              value={version}
              options={
                newer.length
                  ? items(newer, (d) => d.name + " · v" + d.version)
                  : [["", t("semNone")]]
              }
              change={(v) => {
                pick(v);
                map({});
              }}
            />
          )}
          {next && (
            <>
              <b>
                {def.name} · v{def.version} → v{next.version}
              </b>
              {def.parameters.map((q: Obj) => {
                const dest = next.parameters.find(
                  (n: Obj) => n.id === (mapping[q.id] ?? q.id),
                );
                return (
                  <div className="sem-field" key={q.id}>
                    <small>
                      {t("paramOld")} · {String(q.default)}
                    </small>
                    {mode === "paramVersion" ? (
                      <ParameterField
                        p={p}
                        param={q}
                        value={defaults[q.id]}
                        change={(v) => edit({ ...defaults, [q.id]: v })}
                      />
                    ) : (
                      <>
                        <Pick
                          label={(q.label || q.id) + " · " + t("paramMap")}
                          options={[
                            ["", t("semNone")],
                            ...items(
                              next.parameters,
                              (v: Obj) => v.label || v.id,
                            ),
                          ]}
                          value={dest?.id ?? ""}
                          change={(v) => map({ ...mapping, [q.id]: v })}
                        />
                        {dest && (
                          <small>
                            {t("semDefault")} · {String(dest.default)}
                          </small>
                        )}
                      </>
                    )}
                  </div>
                );
              })}
            </>
          )}
        </>
      )}
    </Commands>
  );
}

function Create({ p, header }: { p: ToolProps; header: React.ReactNode }) {
  const { doc, t, request } = p,
    all = definitions(doc.scene);
  const [members, select] = useState<string[]>(request.ids ?? []);
  const [key] = useState(() => uid("component")),
    [iid] = useState(() => uid("instance"));
  const [name, rename] = useState(""),
    [active, expose] = useState<Obj>({}),
    [events, publish] = useState<string[]>([]);
  const selected = all.filter((o) => members.includes(o.id));
  const slots = Object.fromEntries(selected.map((o) => ["slot_" + o.id, o.id]));
  const choices = selected.flatMap((o) => {
    const fields: [string, string, any][] = [];
    if (o.type === "text")
      fields.push(["content", "richText", o.content ?? ""]);
    if (o.type === "shape") fields.push(["text", "text", o.text ?? ""]);
    if (o.assetId) fields.push(["assetId", "image", o.assetId]);
    if (o.datasetId) fields.push(["datasetId", "table", o.datasetId]);
    if (o.type !== "edge" && o.type !== "group")
      fields.push(
        ["w", "number", o.w],
        ["h", "number", o.h],
        [
          "style.bg",
          "color",
          o.style?.bg?.startsWith("#") ? o.style.bg : "#ffffff",
        ],
        [
          "style.color",
          "color",
          o.style?.color?.startsWith("#") ? o.style.color : "#202428",
        ],
      );
    fields.push(["visible", "boolean", o.visible !== false]);
    return fields.map(([property, type, value]) => ({
      id: o.id + "_" + property.replaceAll(".", "_"),
      type,
      default: value,
      label: shortName(o) + " · " + fieldLabel(t, property),
      bindings: [{ slot: "slot_" + o.id, property }],
    }));
  });
  const parameters = choices
    .filter((v) => active[v.id])
    .map((v) => ({ ...v, ...active[v.id] }));
  const def = {
    id: key,
    name,
    version: 1,
    family: key,
    slots: Object.keys(slots),
    parameters,
    elements: selected,
    events: doc.scene.events?.filter((v: Obj) => events.includes(v.id)),
    steps: doc.scene.steps
      .map((s: Obj) => ({
        id: s.id,
        ops: s.ops.filter(
          (v: Obj) =>
            members.includes(v.targetId) || members.includes(v.element?.id),
        ),
        motion: s.motion?.filter((v: Obj) =>
          v.targets?.every((k: string) => members.includes(k)),
        ),
      }))
      .filter((s: Obj) => s.ops.length || s.motion?.length),
    relations: doc.scene.relations?.filter(
      (r: Obj) =>
        members.includes(r.targetId) &&
        [...(r.sourceIds ?? []), r.sourceId]
          .filter(Boolean)
          .every((k) => members.includes(k)),
    ),
    fallback: {
      kind: "elements",
      stepId: doc.scene.steps[p.view.index - 1]?.id ?? "",
    },
  };
  const commands = [
    record("components", def),
    sceneItem(request.scene, "instances", { id: iid, componentId: key, slots }),
  ];
  return (
    <Commands
      p={p}
      commands={commands}
      disabled={!name.trim() || !parameters.length}
      extra={
        <>
          <Impact p={p} objects={members} instances={1} />
          <small className="hint">{t("paramInternals")}</small>
        </>
      }
    >
      {header}
      <Field label={t("semName")} value={name} change={rename} />
      <details open={!members.length}>
        <summary>
          {t("paramMembers")} · {members.length}
        </summary>
        <div className="slide-checks">
          {all.map((o) => (
            <Check
              key={o.id}
              value={members.includes(o.id)}
              label={shortName(o)}
              change={(v) =>
                select(
                  v ? [...members, o.id] : members.filter((k) => k !== o.id),
                )
              }
            />
          ))}
        </div>
      </details>
      <b>{t("paramExpose")}</b>
      {choices.map((v) => (
        <div key={v.id} className="sem-field">
          <Check
            label={v.label}
            value={!!active[v.id]}
            change={(on) =>
              expose({ ...active, [v.id]: on ? { label: v.label } : undefined })
            }
          />
          {active[v.id] && (
            <>
              <Field
                label={t("paramName")}
                value={active[v.id].label}
                change={(label) =>
                  expose({ ...active, [v.id]: { ...active[v.id], label } })
                }
              />
              {v.type === "number" && (
                <div className="pair">
                  {["min", "max", "unit"].map((k) => (
                    <Field
                      key={k}
                      label={t(
                        k === "min"
                          ? "paramMin"
                          : k === "max"
                            ? "paramMax"
                            : "paramUnit",
                      )}
                      type={k === "unit" ? "text" : "number"}
                      value={active[v.id][k]}
                      change={(value) =>
                        expose({
                          ...active,
                          [v.id]: {
                            ...active[v.id],
                            [k]: value === "" ? undefined : value,
                          },
                        })
                      }
                    />
                  ))}
                </div>
              )}
            </>
          )}
        </div>
      ))}
      {!!doc.scene.events?.length && (
        <details>
          <summary>{t("paramEvents")}</summary>
          {doc.scene.events.map((v: Obj) => (
            <Check
              key={v.id}
              label={shortName(v)}
              value={events.includes(v.id)}
              change={(on) =>
                publish(
                  on ? [...events, v.id] : events.filter((id) => id !== v.id),
                )
              }
            />
          ))}
        </details>
      )}
    </Commands>
  );
}

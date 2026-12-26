import { useState } from "react";
import { call } from "../bridge";
import { type Obj } from "../engine/plan";
import { type ToolProps, uid, submit } from "./authoring";
import { Check } from "./dataset";
import { Field, Pick, options, items } from "./controls";
import { EntryBar } from "./expression";
import { Commands, Impact, setScene, stepItems } from "./semanticTools";
import { ToolDialog } from "./toolDialog";

const sets = [
  "text",
  "layout",
  "style",
  "animation",
  "data",
  "notes",
  "camera",
];
const add = (values: string[], k: string, on: boolean) =>
  on ? [...new Set([...values, k])] : values.filter((v) => v !== k);
function Memo({
  label,
  value,
  change,
  placeholder,
}: {
  label: string;
  value: string;
  placeholder?: string;
  change: (s: string) => void;
}) {
  return (
    <label>
      {label}
      <textarea
        placeholder={placeholder}
        value={value ?? ""}
        onChange={(e) => change(e.target.value)}
      />
    </label>
  );
}
export function Brief(p: ToolProps) {
  const { t, doc, request, view } = p;
  const [tab, setTab] = useState("briefTab"),
    [brief, edit] = useState<Obj>(doc.brief ?? {});
  const [outline, save] = useState<Obj[]>(doc.outline ?? []),
    [i, pick] = useState(0);
  const item = outline[i],
    update = (patch: Obj) =>
      save(outline.map((v, j) => (i === j ? { ...v, ...patch } : v)));
  const [guards, protect] = useState<Obj[]>(doc.protections ?? []);
  const [scope, limit] = useState(request.ids?.length ? "selection" : "scene");
  const [mode, set] = useState("proposal"),
    [allow, choose] = useState<string[]>(["text"]),
    [preserve, keep] = useState<string[]>([]),
    [routes, route] = useState(false);
  const [task, reason] = useState("");
  const [from, start] = useState(1),
    [through, end] = useState(doc.scene.steps.length);
  const [data, table] = useState(doc.datasets?.[0]?.id);
  const [component, componentPick] = useState(doc.scene.instances?.[0]?.id);
  const props = (
    title: string,
    chosen: string[],
    change: (v: string[]) => void,
  ) => (
    <>
      <b>{t(title)}</b>
      <div className="sem-options">
        {sets.map((k) => (
          <Check
            key={k}
            label={t("semProp." + k)}
            value={chosen.includes(k)}
            change={(on) => change(add(chosen, k, on))}
          />
        ))}
      </div>
    </>
  );
  const policy = async (action: string) => {
    const selection: Obj = {};
    if (scope !== "book" && scope !== "data")
      selection.scene_ids = [request.scene];
    if (scope === "selection") selection.element_ids = request.ids;
    if (scope === "step")
      selection.step_ids = doc.scene.steps
        .slice(from - 1, through)
        .map((s: Obj) => s.id);
    if (scope === "instances") selection.instance_ids = [component];
    if (scope === "data") selection.dataset_ids = [data];
    selection.properties = allow;
    selection.create_routes = routes;
    await call(
      "AgentPolicy",
      JSON.stringify({
        action,
        revision: request.revision,
        task: {
          mode,
          reason: task,
          scope: selection,
          task_constraints: { preserve_properties: preserve },
        },
      }),
    );
    p.close();
  };
  const stepChoices = doc.scene.steps.map((o: Obj, n: number) => [
    String(n + 1),
    String(n + 1) + " · " + (o.title || o.id),
  ]);
  const rule = (r: Obj) =>
    item?.slideId &&
    r.slideId === item.slideId &&
    r.property === "object" &&
    !r.elementId &&
    !r.stepId &&
    r.level === "locked";
  const seconds = outline.reduce((a, v) => a + (v.durationMs ?? 0), 0) / 1000;
  const delegated = tab === "taskTab";
  const valid = delegated
    ? doc.connected &&
      (allow.length || routes) &&
      !(scope === "step" && from > through)
    : outline.every((v) => v.title.trim());
  const commands: Obj[] = [];
  if (JSON.stringify(brief) !== JSON.stringify(doc.brief ?? {}))
    commands.push({ type: "set_brief", brief });
  if (JSON.stringify(outline) !== JSON.stringify(doc.outline ?? []))
    commands.push({ type: "set_outline", outline });
  if (JSON.stringify(guards) !== JSON.stringify(doc.protections ?? []))
    commands.push({ type: "edit_protections", protections: guards });
  const missing = ["question", "conclusion", "source", "visual", "durationMs"];
  const merge = () => {
    const a = outline[i - 1],
      next: Obj = {
        ...a,
        title: a.title + " · " + item.title,
        durationMs: (a.durationMs ?? 0) + (item.durationMs ?? 0),
      };
    for (const k of ["question", "conclusion", "source", "visual", "optional"])
      next[k] = [a[k], item[k]].filter(Boolean).join("\n");
    const list = [...outline];
    list.splice(i - 1, 2, next);
    save(list);
    pick(i - 1);
  };
  return (
    <ToolDialog
      tool={p}
      wide
      action={delegated ? "taskApply" : "semApply"}
      disabled={!valid || (!delegated && !commands.length)}
      apply={() => (delegated ? policy("bind") : submit(p, commands))}
      secondary={
        delegated &&
        doc.connected && (
          <>
            {doc.activeTask?.task_id && (
              <button onClick={() => policy("end")}>{t("taskDone")}</button>
            )}
            <button className="danger" onClick={() => policy("disconnect")}>
              {t("taskDisconnect")}
            </button>
          </>
        )
      }
    >
      <div className="sem-switch">
        {["briefTab", "outlineTab", "taskTab"].map((v) => (
          <button key={v} aria-pressed={tab === v} onClick={() => setTab(v)}>
            {t(v)}
          </button>
        ))}
      </div>
      {tab === "briefTab" && (
        <div className="author-grid">
          <div className="fields">
            <Field
              label={t("briefAudience")}
              value={brief.audience}
              change={(audience) => edit({ ...brief, audience })}
            />
            <div className="pair">
              <Field
                label={t("briefDuration")}
                value={brief.durationMs / 60000 || ""}
                type="number"
                min={0}
                change={(v) =>
                  edit({ ...brief, durationMs: Math.round(v * 60000) })
                }
              />
              <Field
                label={t("briefOutput")}
                value={brief.output}
                list={[".dzs", "HTML", "PPTX", "PDF", "MP4"]}
                change={(output) => edit({ ...brief, output })}
              />
            </div>
            <Memo
              label={t("briefGoal")}
              value={brief.goal}
              change={(goal) => edit({ ...brief, goal })}
            />
          </div>
          <div className="fields">
            <Memo
              label={t("briefMaterials")}
              value={brief.materials?.join?.("\n")}
              change={(v) => edit({ ...brief, materials: v.split("\n") })}
            />
            <Memo
              label={t("briefDecisions")}
              value={brief.decisions}
              change={(decisions) => edit({ ...brief, decisions })}
            />
            <p className="hint">{t("taskStore")}</p>
          </div>
        </div>
      )}
      {tab === "outlineTab" && (
        <div className="author-grid">
          <div className="fields">
            <EntryBar
              rows={outline}
              i={i}
              choose={pick}
              save={save}
              label={t("outlineItem")}
              t={t}
              ordered
              create={() => ({ id: uid("part"), title: t("outlineNew") })}
            />
            <div className="sem-items">
              {outline.map((v, k) => (
                <button
                  key={v.id}
                  onClick={() => pick(k)}
                  aria-pressed={k === i}
                >
                  <b>
                    {k + 1} · {v.title}
                  </b>
                  <small>
                    {v.durationMs / 1000 || 0} s{" "}
                    {missing.some((f) => !v[f])
                      ? " · " + t("outlineMissing")
                      : ""}
                  </small>
                </button>
              ))}
            </div>
            <p>
              {t("beatTime")} · {Math.floor(seconds / 60)} min {seconds % 60} s
            </p>
            {i > 0 && item && (
              <button onClick={merge}>{t("outlineMerge")}</button>
            )}
          </div>
          {item && (
            <div className="fields">
              <Field
                label={t("outlineTitle")}
                value={item.title}
                change={(title) => update({ title })}
              />
              <Pick
                label={t("outlinePage")}
                options={[["", t("semNone")], ...items(doc.slides)]}
                value={item.slideId}
                change={(slideId) => update({ slideId: slideId || undefined })}
              />
              {item.slideId && (
                <Check
                  label={t("outlineProtect")}
                  value={guards.some(rule)}
                  change={(on) =>
                    protect(
                      on
                        ? [
                            ...guards,
                            {
                              id: uid("protection"),
                              slideId: item.slideId,
                              level: "locked",
                              property: "object",
                            },
                          ]
                        : guards.filter((v) => !rule(v)),
                    )
                  }
                />
              )}
              {["question", "conclusion", "source", "visual", "optional"].map(
                (key, n) => (
                  <Field
                    key={key}
                    label={t(
                      [
                        "outlineQuestion",
                        "outlineConclusion",
                        "outlineSources",
                        "outlineVisual",
                        "outlineOptional",
                      ][n],
                    )}
                    value={item[key]}
                    placeholder={n < 4 ? t("outlineMissing") : ""}
                    change={(v) => update({ [key]: v })}
                  />
                ),
              )}
              <Field
                label={t("outlineDuration")}
                type="number"
                min={0}
                value={(item.durationMs ?? 0) / 1000}
                change={(v) => update({ durationMs: Math.round(v * 1000) })}
              />
            </div>
          )}
        </div>
      )}
      {delegated && (
        <div className="author-grid">
          <div className="fields">
            <b>{t(doc.connected ? "taskConnected" : "taskDisconnected")}</b>
            {!doc.connected && <p>{t("taskConnect")}</p>}
            {doc.activeTask?.task_id && (
              <p>
                {t("taskActive")} ·{" "}
                {doc.activeTask.reason || t("taskMode." + doc.activeTask.mode)}
              </p>
            )}
            <Pick
              label={t("taskMode")}
              options={options(
                t,
                ["direct", "proposal", "suggest"],
                "taskMode.",
              )}
              value={mode}
              change={set}
            />
            <Pick
              label={t("taskScope")}
              value={scope}
              options={options(
                t,
                [
                  "scene",
                  "book",
                  ...(request.ids?.length ? ["selection"] : []),
                  ...(doc.scene.steps.length ? ["step"] : []),
                  ...(doc.datasets?.length ? ["data"] : []),
                  ...(doc.scene.instances?.length ? ["instances"] : []),
                ],
                "semScope.",
              )}
              change={(v) => {
                limit(v);
                if (v === "data") choose(["data"]);
                if (v === "instances")
                  choose(["text", "style", "layout", "data"]);
              }}
            />
            {scope === "data" && (
              <Pick
                label={t("semDataset")}
                value={data}
                options={items(doc.datasets)}
                change={table}
              />
            )}
            {scope === "instances" && (
              <Pick
                label={t("paramSelect")}
                value={component}
                options={items(
                  doc.scene.instances,
                  (o) =>
                    doc.components.find((x: Obj) => x.id === o.componentId)
                      ?.name ?? o.id,
                )}
                change={componentPick}
              />
            )}
            {scope === "step" && (
              <div className="pair">
                <Pick
                  label={t("semFrom")}
                  options={stepChoices}
                  value={String(from)}
                  change={(v) => start(Number(v))}
                />
                <Pick
                  label={t("semTo")}
                  options={stepChoices}
                  value={String(through)}
                  change={(v) => end(Number(v))}
                />
              </div>
            )}
            <Memo label={t("taskPurpose")} value={task} change={reason} />
          </div>
          <div className="fields">
            {props("taskEdit", allow, (v) => {
              choose(v);
              keep(preserve.filter((k) => !v.includes(k)));
            })}
            <Check label={t("taskRoute")} value={routes} change={route} />
            {props("taskProtect", preserve, (v) => {
              keep(v);
              choose(allow.filter((k) => !v.includes(k)));
            })}
            <small>{t("taskGuard")}</small>
          </div>
        </div>
      )}
    </ToolDialog>
  );
}
export function Beats(p: ToolProps) {
  const { doc, request, t } = p,
    sc = doc.scene;
  const [mode, tab] = useState("beatUnit");
  const [rows, edit] = useState<Obj[]>(sc.beats ?? []),
    [i, pick] = useState(0),
    [name, rename] = useState(""),
    [route, base] = useState(doc.activeRoute ?? "");
  const [newRoute] = useState(() => uid("route"));
  const steps: Obj[] = sc.steps;
  const [stops, choose] = useState<string[]>(() =>
    steps
      .filter(
        (s, i) =>
          i === 0 ||
          i === Math.floor(steps.length / 2) ||
          i === steps.length - 1,
      )
      .map((v) => v.id),
  );
  const [cut, at] = useState("");
  const row = rows[i];
  const ordered = (v: string[]) =>
    steps.map((s) => s.id).filter((k) => v.includes(k));
  const patch = (v: Obj) =>
    edit(rows.map((r, j) => (j === i ? { ...r, ...v } : r)));
  const commands =
    mode === "beatUnit"
      ? [setScene(sc.id, { beats: rows })]
      : [
          {
            type: "derive_route",
            scene_id: request.scene,
            target_route: newRoute,
            title: name,
            source_route: route || undefined,
            stops: ordered(stops),
            preserve_source: true,
          },
        ];
  const split = () => {
    const j = row.stepIds.indexOf(cut);
    if (j <= 0) return;
    const next = [...rows],
      ms = row.durationMs ?? 0;
    next.splice(
      i,
      1,
      {
        ...row,
        stepIds: row.stepIds.slice(0, j),
        durationMs: Math.floor((ms * j) / row.stepIds.length),
      },
      {
        ...row,
        id: uid("beat"),
        title: row.title + " (2)",
        stepIds: row.stepIds.slice(j),
        durationMs: ms - Math.floor((ms * j) / row.stepIds.length),
      },
    );
    edit(next);
    pick(i + 1);
    at("");
  };
  function merge() {
    const prev = rows[i - 1],
      next = [...rows],
      join = (k: string) => [prev[k], row[k]].filter(Boolean).join(" · ");
    next.splice(i - 1, 2, {
      ...prev,
      title: join("title"),
      question: join("question"),
      source: join("source"),
      publicText: join("publicText"),
      stepIds: ordered([...prev.stepIds, ...row.stepIds]),
      entityIds: [
        ...new Set([...(prev.entityIds ?? []), ...(row.entityIds ?? [])]),
      ],
      durationMs: (prev.durationMs ?? 0) + (row.durationMs ?? 0),
    });
    edit(next);
    pick(i - 1);
  }
  return (
    <Commands
      p={p}
      commands={commands}
      disabled={
        mode === "beatRoute"
          ? !name.trim() || !stops.length
          : rows.some((r) => !r.title || !r.stepIds.length)
      }
      extra={
        <>
          <Impact
            p={p}
            steps={mode === "beatUnit" ? row?.stepIds.length : stops.length}
          />
          <p className="hint">
            {t(mode === "beatRoute" ? "beatPreserve" : "semActionsHint")}
          </p>
        </>
      }
    >
      <Pick
        label={t("semSetting")}
        value={mode}
        options={options(t, ["beatUnit", "beatRoute"])}
        change={tab}
      />
      {mode === "beatUnit" ? (
        <>
          <EntryBar
            rows={rows}
            i={i}
            choose={pick}
            save={edit}
            label={t("beatSelect")}
            t={t}
            ordered
            create={() => ({
              id: uid("beat"),
              title: t("beatNew"),
              stepIds: steps.length
                ? [steps[Math.max(0, p.view.index - 1)].id]
                : [""],
            })}
          />
          {row && (
            <>
              <Field
                label={t("beatTitle")}
                value={row.title}
                change={(title) => patch({ title })}
              />
              <Field
                label={t("outlineQuestion")}
                value={row.question}
                change={(question) => patch({ question })}
              />
              <Field
                label={t("semSource")}
                value={row.source}
                change={(source) => patch({ source })}
              />
              <Memo
                label={t("beatPublic")}
                value={row.publicText}
                change={(publicText) => patch({ publicText })}
              />
              <Field
                label={t("outlineDuration")}
                value={(row.durationMs ?? 0) / 1000}
                type="number"
                min={0}
                change={(v) => patch({ durationMs: Math.round(v * 1000) })}
              />
              <Pick
                label={t("route")}
                options={[["", t("defaultRoute")], ...items(doc.routes)]}
                value={row.routeId}
                change={(id) => patch({ routeId: id || undefined })}
              />
              {!!doc.entities?.length && (
                <details>
                  <summary>{t("beatEntity")}</summary>
                  {doc.entities.map((v: Obj) => (
                    <Check
                      key={v.id}
                      label={v.name}
                      value={row.entityIds?.includes(v.id)}
                      change={(on) =>
                        patch({ entityIds: add(row.entityIds ?? [], v.id, on) })
                      }
                    />
                  ))}
                </details>
              )}
              {row.stepIds.length > 1 && (
                <>
                  <Pick
                    label={t("beatSplit")}
                    options={[
                      ["", t("semFind")],
                      ...stepItems(sc).filter(([k]) =>
                        row.stepIds.slice(1).includes(k),
                      ),
                    ]}
                    value={cut}
                    change={at}
                  />
                  <button disabled={!cut} onClick={split}>
                    {t("beatSplit")}
                  </button>
                </>
              )}
              {i > 0 && <button onClick={merge}>{t("beatMerge")}</button>}
            </>
          )}
        </>
      ) : (
        <>
          <Pick
            label={t("beatSource")}
            options={[["", t("defaultRoute")], ...items(doc.routes)]}
            value={route}
            change={base}
          />
          <Field label={t("beatName")} value={name} change={rename} />
        </>
      )}
      {(mode === "beatRoute" || row) && (
        <>
          <b>{t("beatStops")}</b>
          <div className="slide-checks">
            {steps.length
              ? stepItems(sc).map(([key, label]) => {
                  const required = sc.events?.some(
                    (e: Obj) =>
                      e.on.stepId === key &&
                      (e.required ||
                        ["activate", "click", "control", "selection"].includes(
                          e.on.type,
                        )),
                  );
                  return (
                    <Check
                      key={key}
                      value={(mode === "beatRoute"
                        ? stops
                        : row.stepIds
                      ).includes(key)}
                      label={
                        label + (required ? " · " + t("beatRequired") : "")
                      }
                      change={(on) =>
                        mode === "beatRoute"
                          ? choose(add(stops, key, on))
                          : patch({
                              stepIds: ordered(add(row.stepIds, key, on)),
                            })
                      }
                    />
                  );
                })
              : t("base")}
          </div>
        </>
      )}
    </Commands>
  );
}

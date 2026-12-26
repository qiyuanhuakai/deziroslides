import { useState } from "react";
import { Plus, PanelTopOpen } from "lucide-react";
import { size as viewport, type Obj } from "../engine/plan";
import { endpoints } from "../engine/stages";
import { record, submit, uid, type ToolProps } from "./authoring";
import {
  Field,
  Numeric,
  Pick,
  options,
  items,
  type Translate,
} from "./controls";
import { Check } from "./dataset";
import { sceneChange, pickScene, sceneName, shortName } from "./children";
import { EntryBar, replaceRow } from "./expression";
import { Tryout } from "./simulation";
import { ToolDialog, usePreview } from "./toolDialog";

const phase = (t: Translate, i: number) => ({
  id: uid("stage"),
  title: t("phaseLabel") + " " + (i + 1),
});
const optionSteps = (t: Translate, list: Obj[]) => [
  ["", t("base")] as [string, string],
  ...items(list),
];
const stepKey = (s: unknown, steps: Obj[]): string =>
  typeof s === "number"
    ? (steps[s - 1]?.id ?? "")
    : typeof s === "string"
      ? s
      : "";
const position = (v: Obj, k: string, value: unknown) => ({
  ...v,
  stages: { ...v.stages, [k]: value },
});
const makeView = (source: Obj, stages: Obj[]) => ({
  id: uid("view"),
  sceneId: source.id,
  title: source.title ?? "",
  stages: Object.fromEntries(
    stages.map((s, i) => [
      s.id,
      i === 0 ? "" : (source.steps[i - 1]?.id ?? null),
    ]),
  ),
});
function SummaryTabs({
  names,
  active,
  select,
  t,
}: {
  names: string[];
  active: string;
  select: (v: string) => void;
  t: Translate;
}) {
  return (
    <div className="panel-line section-tabs">
      {names.map((k) => (
        <button
          data-group={k}
          key={k}
          aria-pressed={active === k}
          onClick={() => select(k)}
        >
          {t(k)}
        </button>
      ))}
    </div>
  );
}
// A working, fully editable starter, generated only by explicit request.
// Each lane and its local step IDs are independent, even after reordering.
function starter(t: Translate, size: Obj) {
  const stages = ["compareStart", "compareMove", "compareEnd"].map((k) => ({
    id: uid("stage"),
    title: t(k),
    durationMs: k === "compareMove" ? 1400 : 0,
  }));
  const { width: w, height: h } = size,
    u = Math.min(w / 1280, h / 720);
  const created: Obj[] = [],
    views: Obj[] = [];
  ["#2554ac", "#047568", "#a54e1e", "#6f49a0"].forEach((color, i) => {
    const name = "ABCD"[i],
      title = t("viewLabel") + " " + name,
      center = w / 2,
      left = center - 56 * u,
      top = h / 2;
    const tag = uid("point"),
      stop = uid("goal"),
      track = uid("track");
    const elements = [
      {
        id: track,
        type: "shape",
        shape: "rect",
        x: center - 7 * u,
        y: top - 210 * u,
        w: 14 * u,
        h: 420 * u,
        style: { bg: "#e3eaf4", radius: 7 * u },
      },
      {
        id: stop,
        type: "shape",
        shape: "ellipse",
        x: left,
        y: top + 154 * u,
        w: 112 * u,
        h: 112 * u,
        style: { bg: "#e3eaf4" },
      },
      {
        id: tag,
        type: "shape",
        name: t("linkDefault") + " " + name,
        shape: "ellipse",
        x: left,
        y: top - 266 * u,
        w: 112 * u,
        h: 112 * u,
        text: name,
        style: {
          fontSize: 50 * u,
          fontWeight: 700,
          color: "#ffffff",
          bg: color,
        },
      },
    ];
    const steps = Array.from({ length: i + 1 }, (_, j) => ({
      id: uid("step"),
      title: t("compareMove") + " " + (j + 1),
      ops: [
        {
          op_id: uid("op"),
          action: "update",
          targetId: tag,
          set: { y: top + (((j + 1) / (i + 1)) * 420 - 266) * u },
          at: 0,
          anim: { type: "morph", duration: 520, ease: "linear" },
        },
      ],
    }));
    const source = { id: uid("lane"), title, base: { elements }, steps };
    created.push(source);
    views.push({
      ...makeView(source, stages),
      region: { x: center - 148 * u, y: top - 316 * u, w: 296 * u, h: 632 * u },
      stages: {
        [stages[0].id]: "",
        [stages[1].id]: [steps[0].id, steps.at(-1)!.id],
        [stages[2].id]: steps.at(-1)!.id,
      },
    });
  });
  const link = {
    id: uid("link"),
    title: t("linkDefault"),
    members: created.map((s) => ({
      sceneId: s.id,
      elementId: s.base.elements[2].id,
    })),
  };
  return { stages, created, views, link };
}
function asOptions(doc: Obj, source: string) {
  return (doc.scenes as Obj[]).filter((s) => s.id !== source);
}
export function Comparison(tool: ToolProps) {
  const { t, doc, request } = tool;
  const current = doc.scene,
    scene = request.scene,
    size = viewport(tool.view.plan);
  const [tab, pick] = useState("compareColumns"),
    [i, select] = useState(0),
    [j, phaseIndex] = useState(0);
  const [views, write] = useState<Obj[]>(current.views ?? []),
    [stages, change] = useState<Obj[]>(current.stages ?? []);
  const [added, add] = useState<Obj[]>([]),
    [link, linkSample] = useState<Obj>();
  const [mode, chooseMode] = useState(
    current.mode ?? (views.length === 2 ? "pair" : "four"),
  );
  const [arrange, arrangeAs] = useState(current.arrangement ?? "row"),
    [linked, lock] = useState(!!current.linked);
  const [preferred, prefer] = useState<string[]>(
    current.initialViewIds ?? views.map((v) => v.id).slice(0, 2),
  );
  const initial = [
    ...new Set([
      ...preferred.filter((id) => views.some((v) => v.id === id)),
      ...views.map((v) => v.id),
    ]),
  ].slice(0, 2);
  const selectInitial = (index: number, value: string) => {
    const next = initial.slice();
    const from = next.indexOf(value);
    if (from >= 0) next[from] = next[index];
    next[index] = value;
    prefer(next);
  };
  const [progress, setProgress] = useState(1);
  const [cue, addStops] = useState(
    !current.steps.length && !current.stages?.length,
  );
  const view = views[i],
    stage = stages[j];
  const sources = [...asOptions(doc, scene), ...added];
  // A reference to the host scene is legal for an existing hand-authored layout.
  if (views.some((v) => v.sceneId === scene))
    sources.unshift(doc.scenes.find((s: Obj) => s.id === scene));
  const source = (v: Obj) => sources.find((s) => s.id === v.sceneId)!;
  const active = added.filter((x) => views.some((v) => v.sceneId === x.id));
  const commands: Obj[] = active.map((s) => record("scenes", s));
  if (link) {
    const members = link.members.filter((p: Obj) =>
      active.some((s) => s.id === p.sceneId),
    );
    if (members.length >= 2)
      commands.push(record("links", { ...link, members }));
  }
  const steps: Obj[] = current.steps.slice();
  if (cue && views.length) {
    for (const k of stages.slice(steps.length + 1))
      steps.push({ id: "cue_" + k.id, title: k.title, ops: [] });
  }
  commands.push(
    sceneChange(scene, {
      views,
      stages,
      mode,
      ...(current.initialViewIds || ["single", "pair", "focus"].includes(mode)
        ? { initialViewIds: initial }
        : {}),
      arrangement: arrange,
      linked,
      ...(steps.length !== current.steps.length ? { steps } : {}),
    }),
  );
  const preview = usePreview(tool, commands);
  const warning = views.some(
    ({ region: r }) =>
      (r && [r.x, r.y, r.w, r.h].some((x) => !Number.isFinite(x))) ||
      (r &&
        (r.w <= 0 ||
          r.h <= 0 ||
          r.x < 0 ||
          r.y < 0 ||
          r.x + r.w > size.width + 1e-6 ||
          r.y + r.h > size.height + 1e-6)),
  )
    ? t("cropInvalid")
    : preview.problem;
  function createSample() {
    const s = starter(t, size);
    add(s.created);
    write(s.views);
    change(s.stages);
    linkSample(s.link);
    select(0);
    phaseIndex(1);
    setProgress(0.5);
    addStops(true);
    chooseMode("four");
    arrangeAs("row");
    pick("comparePhases");
  }
  function blank() {
    const s = {
      id: uid("lane"),
      title: t("viewLabel") + " " + (views.length + 1),
      base: { elements: [] },
      steps: [],
    };
    add([...added, s]);
    write([...views, makeView(s, stages)]);
    select(views.length);
  }
  const edit = (patch: Obj) => write(replaceRow(views, i, patch));
  const setStages = (list: Obj[]) => {
    change(list);
    write(
      views.map((v) => ({
        ...v,
        stages: Object.fromEntries(
          list.map((s, k) => [
            s.id,
            Object.hasOwn(v.stages ?? {}, s.id)
              ? v.stages[s.id]
              : k === 0
                ? ""
                : (source(v)?.steps[k - 1]?.id ?? null),
          ]),
        ),
      })),
    );
  };
  const inspect = (n: number, value: unknown) =>
    write(views.map((v, k) => (k === n ? position(v, stage.id, value) : v)));
  const viewLabel = (v: Obj) => v.title || sceneName(doc, source(v)) || v.id;
  const canStart = !current.views?.length && !views.length && !stages.length;
  return (
    <ToolDialog
      tool={tool}
      wide
      disabled={!!warning || preview.pending}
      reason={warning}
      apply={() => submit(tool, commands, [])}
    >
      <div className="author-grid">
        <div className="fields compare-form">
          <SummaryTabs
            names={["compareColumns", "comparePhases"]}
            active={tab}
            select={pick}
            t={t}
          />
          {tab === "compareColumns" ? (
            <>
              {canStart && (
                <>
                  <p className="hint">{t("newCompareHint")}</p>
                  <button data-create="sample" onClick={createSample}>
                    <PanelTopOpen />
                    {t("newCompare")}
                  </button>
                </>
              )}
              <EntryBar
                rows={views}
                i={i}
                choose={select}
                save={write}
                create={
                  sources.length && views.length < 12
                    ? () =>
                        makeView(
                          sources.find(
                            (s) => !views.some((v) => s.id === v.sceneId),
                          ) ?? sources[0],
                          stages,
                        )
                    : undefined
                }
                name={viewLabel}
                label={t("viewLabel")}
                t={t}
                ordered
              />
              {views.length < 12 && (
                <button onClick={blank} data-create="column">
                  <Plus />
                  {t("blankCompare")}
                </button>
              )}
              {view && (
                <>
                  <Pick
                    label={t("sceneSource")}
                    value={view.sceneId}
                    options={pickScene(doc, sources, t)}
                    change={(id) => {
                      const s = sources.find((o) => o.id === id)!;
                      write(
                        views.map((v, n) =>
                          n !== i ? v : { ...makeView(s, stages), id: v.id },
                        ),
                      );
                    }}
                  />
                  <Field
                    label={t("columnTitle")}
                    value={view.title ?? ""}
                    placeholder={sceneName(doc, source(view))}
                    change={(title) => edit({ title })}
                  />
                  <div className="pair">
                    <Pick
                      label={t("compareMode")}
                      value={mode}
                      change={chooseMode}
                      options={options(
                        t,
                        ["four", "pair", "single", "focus", "overview"],
                        "compare_",
                      )}
                    />
                    <Pick
                      label={t("compareArrange")}
                      value={arrange}
                      change={arrangeAs}
                      options={options(t, ["row", "grid"], "compare_")}
                    />
                  </div>
                  {["single", "pair", "focus"].includes(mode) && (
                    <div className="pair">
                      {initial
                        .slice(0, mode === "pair" ? 2 : 1)
                        .map((id, n) => (
                          <Pick
                            key={n}
                            label={t(
                              n ? "compareSecondStart" : "compareFirstStart",
                            )}
                            value={id}
                            change={(value) => selectInitial(n, value)}
                            options={items(views, viewLabel)}
                          />
                        ))}
                    </div>
                  )}
                  <Check label={t("cameraLink")} value={linked} change={lock} />
                  <Check
                    label={t("compareCrop")}
                    value={!!view.region}
                    change={(yes) =>
                      edit({
                        region: yes
                          ? { x: 0, y: 0, w: size.width, h: size.height }
                          : undefined,
                      })
                    }
                  />
                  {view.region && (
                    <>
                      <Check
                        label={t("compareAdaptive")}
                        value={!!view.adaptive}
                        change={(adaptive) => edit({ adaptive })}
                      />
                      {view.adaptive && (
                        <>
                          <Field
                            type="color"
                            value={view.accent ?? "#3374D6"}
                            label={t("compareAccent")}
                            change={(accent) => edit({ accent })}
                          />
                          <p className="hint">{t("compareAdaptiveHint")}</p>
                        </>
                      )}
                    </>
                  )}
                  {view.region && (
                    <div className="pair">
                      {["x", "y", "w", "h"].map((key) => (
                        <Numeric
                          key={key}
                          label={
                            key.length === 1 && "xy".includes(key)
                              ? key.toUpperCase()
                              : t(key)
                          }
                          value={view.region[key]}
                          min={"xy".includes(key) ? 0 : 1}
                          change={(n) =>
                            edit({ region: { ...view.region, [key]: n } })
                          }
                        />
                      ))}
                    </div>
                  )}
                  {!!current.base.elements.length && (
                    <p className="hint">{t("compareCover")}</p>
                  )}
                  <p className="hint">{t("compareHint")}</p>
                </>
              )}
            </>
          ) : !views.length ? (
            <p>{t("compareSetup")}</p>
          ) : (
            <>
              <EntryBar
                rows={stages}
                i={j}
                choose={phaseIndex}
                save={setStages}
                create={() => phase(t, stages.length)}
                ordered
                label={t("phaseLabel")}
                t={t}
              />
              {!stage ? (
                <p>{t("compareNoStage")}</p>
              ) : (
                <>
                  <div className="pair">
                    <Field
                      label={t("phaseTitle")}
                      value={stage.title}
                      change={(title) =>
                        change(replaceRow(stages, j, { title }))
                      }
                    />
                    <Pick
                      label={t("phaseStop")}
                      value={stage.stepId ?? " "}
                      options={[
                        [" ", t("stageOrder")],
                        ...optionSteps(t, steps),
                      ]}
                      change={(value) =>
                        change(
                          replaceRow(stages, j, {
                            stepId: value === " " ? undefined : value,
                          }),
                        )
                      }
                    />
                  </div>
                  {(stage.stepId === undefined ? j > 0 : !!stage.stepId) && (
                    <Numeric
                      label={t("stageTravelMs")}
                      value={stage.durationMs ?? 0}
                      min={0}
                      max={600000}
                      step={100}
                      change={(v) =>
                        change(
                          replaceRow(stages, j, { durationMs: Math.round(v) }),
                        )
                      }
                    />
                  )}
                  {stages.length > current.steps.length + 1 && (
                    <Check
                      label={t("compareCue")}
                      value={cue}
                      change={addStops}
                    />
                  )}
                  {views.map((v, n) => {
                    const steps = source(v).steps,
                      value = v.stages?.[stage.id];
                    const range = Array.isArray(value) && value.length === 2,
                      kind =
                        value == null
                          ? "noStage"
                          : range
                            ? "phaseRange"
                            : "phaseFixed";
                    const opts = optionSteps(t, steps),
                      first = stepKey(
                        Array.isArray(value) ? value[0] : value,
                        steps,
                      ),
                      last = stepKey(range ? value[1] : first, steps);
                    const start = first || steps[0]?.id || "",
                      end = last || steps.at(-1)?.id || "";
                    return (
                      <section className="fields map-row" key={v.id}>
                        <div className="panel-line">
                          <strong title={viewLabel(v)}>{viewLabel(v)}</strong>
                          <Pick
                            label={t("stageKind")}
                            value={kind}
                            options={options(t, [
                              "phaseFixed",
                              "phaseRange",
                              "noStage",
                            ])}
                            change={(key) =>
                              inspect(
                                n,
                                key === "noStage"
                                  ? null
                                  : key === "phaseRange"
                                    ? [start, end]
                                    : last,
                              )
                            }
                          />
                        </div>
                        {value != null &&
                          (range ? (
                            <div className="pair">
                              <Pick
                                label={t("phaseFrom")}
                                value={first}
                                options={opts}
                                change={(from) =>
                                  inspect(n, [
                                    from,
                                    opts.findIndex(([id]) => id === from) >
                                    opts.findIndex(([id]) => id === last)
                                      ? from
                                      : last,
                                  ])
                                }
                              />
                              <Pick
                                label={t("phaseTo")}
                                value={last}
                                options={opts.slice(
                                  opts.findIndex(([id]) => id === first),
                                )}
                                change={(to) => inspect(n, [first, to])}
                              />
                            </div>
                          ) : (
                            <Pick
                              label={t("stepView")}
                              value={first}
                              options={opts}
                              change={(k) => inspect(n, k)}
                            />
                          ))}
                      </section>
                    );
                  })}
                  <p className="hint">{t("phaseMapTip")}</p>
                </>
              )}
            </>
          )}
        </div>
        <Tryout
          tool={tool}
          plan={preview.plan}
          readOnly
          stage={stage ? { stage: stage.id, progress } : undefined}
          extra={
            stage && (
              <>
                <Pick
                  label={t("phaseLabel")}
                  value={stage.id}
                  options={items(stages)}
                  change={(k) =>
                    phaseIndex(stages.findIndex((s) => s.id === k))
                  }
                />
                <label>
                  {t("phaseProgress")} {Math.round(progress * 100)}%
                  <input
                    data-test="scrub"
                    type="range"
                    min="0"
                    max="1"
                    step=".001"
                    value={progress}
                    onChange={(e) => setProgress(Number(e.target.value))}
                  />
                </label>
              </>
            )
          }
        />
      </div>
    </ToolDialog>
  );
}

function same(p: Obj, q: Obj) {
  return p.sceneId === q.sceneId && p.elementId === q.elementId;
}
export function SemanticLinks(tool: ToolProps) {
  const { t, doc, request } = tool;
  const views: Obj[] = doc.scene.views ?? [],
    rows: Obj[] = doc.scenes;
  const initial: Obj[] = doc.links ?? [];
  const [list, edit] = useState(initial);
  const [i, select] = useState(
    Math.max(
      0,
      initial.findIndex((l) =>
        endpoints(l).some(
          (p) =>
            p.sceneId === request.scene && request.ids?.includes(p.elementId),
        ),
      ),
    ),
  );
  const [id, choose] = useState<string>(views[0]?.sceneId ?? request.scene);
  const [query, search] = useState("");
  const selected = list[i],
    points = selected ? endpoints(selected) : [];
  const commands: Obj[] = [
    ...initial
      .filter((l) => !list.some((group) => group.id === l.id))
      .map((l) => ({ type: "delete_record", collection: "links", id: l.id })),
    ...list.filter((l) => !initial.includes(l)).map((l) => record("links", l)),
  ];
  const preview = usePreview(tool, commands);
  const permitted = list.every(
    (g) =>
      endpoints(g).filter((p, i, ps) => ps.findIndex((q) => same(p, q)) === i)
        .length >= 2,
  );
  const invalid = !permitted ? t("linkMin") : preview.problem;
  const draft = () => ({
    id: uid("link"),
    title: t("compareLinks") + " " + (list.length + 1),
    members: (request.ids ?? []).map((elementId) => ({
      sceneId: request.scene,
      elementId,
    })),
  });
  const fresh = () => {
    edit([...list, draft()]);
    select(list.length);
  };
  const pick = (k: string) => {
    choose(k);
    search("");
  };
  const toggle = (sceneId: string, elementId: string) => {
    const p = { sceneId, elementId };
    const members = points.some((o) => same(p, o))
      ? points.filter((o) => !same(p, o))
      : [...points, p];
    if (!selected) {
      edit([...list, { ...draft(), members }]);
      select(list.length);
    } else
      edit(replaceRow(list, i, { members, from: undefined, to: undefined }));
    if (id !== sceneId) pick(sceneId);
  };
  const sc = rows.find((s) => s.id === id)!;
  const valid = sc.elements.filter((el: Obj) =>
    (shortName(el) + " " + el.id)
      .toLocaleLowerCase()
      .includes(query.toLocaleLowerCase()),
  );
  const describe = (p: Obj) => {
    const scene = rows.find((s) => s.id === p.sceneId)!;
    return (
      sceneName(doc, scene) +
      " · " +
      shortName(
        scene.elements.find((o: Obj) => o.id === p.elementId) ?? {
          id: p.elementId,
        },
      )
    );
  };
  return (
    <ToolDialog
      tool={tool}
      wide
      reason={invalid}
      disabled={!!invalid || preview.pending}
      apply={() => submit(tool, commands)}
    >
      <div className="author-grid">
        <div className="fields link-form">
          <EntryBar
            rows={list}
            i={i}
            choose={select}
            save={edit}
            create={draft}
            label={t("compareLinks")}
            t={t}
          />
          {!selected ? (
            <button data-create="link" onClick={fresh}>
              <Plus />
              {t("linkAdd")}
            </button>
          ) : (
            <>
              <Field
                label={t("compareLinkName")}
                value={selected.title}
                change={(title) => edit(replaceRow(list, i, { title }))}
              />
              <div className="linked-list">
                {points.map((p, k) => (
                  <button
                    key={k}
                    onClick={() => toggle(p.sceneId, p.elementId)}
                    title={t("delete") + " · " + describe(p)}
                  >
                    {describe(p)} ×
                  </button>
                ))}
              </div>
              <Pick
                label={t("sceneChoose")}
                value={id}
                change={pick}
                options={pickScene(doc, rows, t)}
              />
              {!sc.elements.length ? (
                <p>{t("linkEmpty")}</p>
              ) : (
                <>
                  <Field
                    label={t("linkSearch")}
                    value={query}
                    change={search}
                  />
                  <div className="choice-set">
                    {valid.map((o: Obj) => (
                      <Check
                        key={o.id}
                        label={shortName(o)}
                        value={points.some((p) =>
                          same(p, { sceneId: id, elementId: o.id }),
                        )}
                        change={() => toggle(id, o.id)}
                      />
                    ))}
                  </div>
                </>
              )}
            </>
          )}
        </div>
        <Tryout
          tool={tool}
          plan={preview.plan}
          onTarget={(key, view) =>
            toggle(
              views.find((v) => v.id === view)?.sceneId ?? request.scene,
              key,
            )
          }
          marked={points}
          extra={<p className="hint">{t("compareLinkHint")}</p>}
        />
      </div>
    </ToolDialog>
  );
}

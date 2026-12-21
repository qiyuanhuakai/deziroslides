import { useMemo, useState, useRef } from "react";
import {
  ArrowUpRight,
  Camera,
  ChartColumn,
  ChevronRight,
  CircleDot,
  Combine,
  Eye,
  LayoutGrid,
  ListOrdered,
  LucideIcon,
  Paintbrush,
  PanelRightClose,
  Play,
  Scan,
  Shapes,
  Sparkles,
  Spline,
  SquareDashed,
} from "lucide-react";
import type { Obj } from "../../engine/plan";
import { actions, type Kind } from "../../engine/motion/types";
import { definitions, submit, uid, type ToolProps } from "../authoring";
import { ToolDialog, usePreview, message } from "../toolDialog";
import { IconButton } from "../toolbar";
import { Pick, options } from "../controls";
import { AnimationList } from "./list";
import { Check, Detail, PickMany } from "./fields";
import { Appearance } from "./looks";
import {
  rows,
  command,
  kinds,
  desc,
  label,
  amend,
  makeRows,
  arrange,
  planSteps,
  simple,
  suitable,
  type Row,
} from "./model";
import { Preview, segment } from "./preview";
import "./studio.css";

const groups: Record<string, LucideIcon> = {
  recommended: Sparkles,
  entry: ArrowUpRight,
  emphasis: CircleDot,
  exit: PanelRightClose,
  data: ChartColumn,
  geometry: Combine,
  camera: Camera,
  layout: LayoutGrid,
  effects: Scan,
};
const icons: Partial<Record<Kind, LucideIcon>> = {
  paragraphs: ListOrdered,
  levels: ListOrdered,
  mask: SquareDashed,
  path: Spline,
  trace: Spline,
  wipe: Scan,
  fade: Eye,
  reveal: SquareDashed,
  transform: Shapes,
  color: Paintbrush,
  glow: Sparkles,
};
export function Studio(tool: ToolProps) {
  const { t, request, view, doc } = tool;
  const lang = view.prefs.language,
    scene = doc.scene,
    advanced = request.kind === "motionAdvanced";
  const objects = useMemo(() => definitions(scene), [scene]);
  const init = useMemo(() => rows(scene), [scene]);
  const initial =
    init.find((r) => r.action.id === request.target) ||
    init.find((r) => r.action.targets.some((id) => request.ids?.includes(id)));
  const [list, update] = useState(init),
    [ids, choose] = useState<string[]>(initial ? [initial.action.id] : []);
  const [selection, select] = useState<string[]>(
    request.ids?.length ? request.ids : (initial?.action.targets ?? []),
  );
  const [advancedView, advance] = useState(advanced);
  const [tab, switchTab] = useState(
    request.kind === "motionArrange" ? "plan" : "effects",
  );
  const [group, show] = useState(advanced ? "geometry" : "recommended");
  const [mode, modeTo] = useState("add"),
    [automatic, stagger] = useState(false);
  const [step, pin] = useState(
    scene.steps[view.index - 1] && !scene.steps[view.index - 1]?.autoMotion
      ? scene.steps[view.index - 1].id
      : "",
  );
  const [quick, tap] = useState(!advanced && !request.target);
  const [look, decorate] = useState<Obj | undefined>();
  const [poses, changePoses] = useState<Obj[]>(scene.namedViews ?? []);
  const [hover, peek] = useState<Kind>();
  const [sequence, replay] = useState(0);
  const [pathKey, path] = useState("path");
  const [scheme, organize] = useState("points"),
    [include, permit] = useState<string[]>([]);
  const [failure, fail] = useState("");
  const [busy, wait] = useState(false);
  const camera = useRef<Obj>({});
  const reduce = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const active = objects.find((v) => v.id === selection[0]);
  const chosen = list.find((v) => v.action.id === ids[0]),
    a = chosen?.action;
  const staticOnly = tab === "static",
    planning = tab === "plan";
  const planned = useMemo(
    () => arrange(scheme, objects, doc, lang, automatic),
    [scheme, objects, doc, lang, automatic],
  );
  const conflicts = useMemo(
    () =>
      planned.filter((r) =>
        list.some(
          (q) =>
            q.action.targets.some((id) => r.action.targets.includes(id)) &&
            actions[q.action.kind].channel === actions[r.action.kind].channel,
        ),
      ),
    [list, planned],
  );
  function build(kind: Kind): Row[] {
    let extra = makeRows(
      kind,
      selection,
      objects,
      lang,
      automatic,
      list,
      scene,
      doc,
    );
    if (!extra.length) return list;
    if (mode === "replace" && chosen && !chosen.action.locked) {
      const i = list.indexOf(chosen);
      extra[0] = {
        ...chosen,
        action: {
          ...extra[0].action,
          id: chosen.action.id,
          trigger: chosen.action.trigger,
          at: chosen.action.at,
          delayMs: chosen.action.delayMs,
        },
      };
      return [...list.slice(0, i), ...extra, ...list.slice(i + 1)];
    }
    if (step) {
      const s = scene.steps.find((s: Obj) => s.id === step);
      const n = list.filter((r) => r.step === step).length;
      extra = extra.map((r, i) => ({
        ...r,
        fixed: true,
        step,
        name: s.title || s.id,
        action: { ...r.action, trigger: i + n ? "after" : "click" },
      }));
    }
    return [...list, ...extra];
  }
  const next = useMemo(
    () =>
      planning
        ? [
            ...list,
            ...planned.filter(
              (r) => !conflicts.includes(r) || include.includes(r.action.id),
            ),
          ]
        : hover
          ? build(hover)
          : list,
    [
      list,
      planning,
      hover,
      selection,
      mode,
      ids,
      automatic,
      step,
      planned,
      conflicts,
      include,
    ],
  );
  const previewId =
    hover || planning
      ? mode === "replace" && !planning && a
        ? a.id
        : next[list.length]?.action.id
      : a?.id;
  function commands(fx: Row[]): Obj[] {
    const all: Obj[] = [];
    if (fx !== init) all.push(command(request.scene, fx));
    if (
      poses !== scene.namedViews &&
      (poses.length || scene.namedViews?.length)
    )
      all.push({
        type: "set_scene",
        scene_id: request.scene,
        patch: { namedViews: poses },
      });
    if (look !== undefined)
      for (const id of selection) {
        const info = {
          type: "update_content",
          element_id: id,
          scene_id: request.scene,
        };
        all.push({ ...info, unset: ["appearance"] });
        if (Object.values(look).some((v) => v != null))
          all.push({ ...info, patch: { appearance: look } });
      }
    return all;
  }
  const pending = commands(next);
  const test = usePreview(tool, pending);
  const plan = test.plan ?? view.plan;
  const validNow = !test.pending && !test.problem;
  const span = segment(plan, previewId, view.index);
  const apply = async (fx: Row[]) => {
    if (busy) return;
    wait(true);
    fail("");
    try {
      const ordinary = scene.steps.every(
        (s: Obj) => s.autoMotion && !s.ops.length,
      );
      await submit(
        tool,
        commands(fx),
        selection,
        undefined,
        ordinary ? "" : undefined,
      );
    } catch (e) {
      fail(message(t, e));
    } finally {
      wait(false);
    }
  };
  function pick(k: Kind) {
    if (busy) return;
    const draft = hover === k ? next : build(k);
    peek(undefined);
    const first = mode === "replace" ? a?.id : draft[list.length]?.action.id;
    if (quick && simple(k) && draft !== list) {
      void apply(draft);
      return;
    }
    tap(false);
    update(draft);
    choose(first ? [first] : []);
    replay((v) => v + 1);
  }
  function change(d: Obj) {
    tap(false);
    peek(undefined);
    fail("");
    update(amend(list, ids, d));
  }
  function selectItems(arr: string[]) {
    choose(arr);
    const r = list.find((v) => v.action.id === arr[0]);
    if (r?.action.targets.length) select(r.action.targets);
    if (r && !simple(r.action.kind)) advance(true);
    path(
      r && ["trace", "write"].includes(r.action.kind)
        ? "controlPoints"
        : "path",
    );
  }
  const recommended: Kind[] = [
    "fade",
    "float",
    "wipe",
    "paragraphs",
    "levels",
    "reveal",
    "magnify",
    "compare",
    "spotlight",
    "rows",
    "columns",
    "grow",
    "line",
    "count",
    "trace",
    "surround",
    "pulse",
    "fadeOut",
  ];
  const possible = (k: Kind) =>
    k === "layout"
      ? !!scene.views?.length
      : k.startsWith("camera.") ||
        (!!selection.length &&
          selection.every((id) =>
            suitable(
              objects.find((v) => v.id === id),
              k,
            ),
          ));
  const presets = (
    group === "recommended"
      ? recommended
      : kinds.filter((k) => actions[k].group === group)
  ).filter(possible);
  const browse = (s: string) => {
    switchTab(s);
    peek(undefined);
    fail("");
    if (s !== "effects") tap(false);
  };
  const groupsNow = planSteps(next);
  const duration = plan.steps.reduce((total, q) => total + q.durationMs, 0);
  return (
    <ToolDialog
      tool={tool}
      wide
      title={advancedView ? "motionAdvanced" : "motionEditor"}
      reason={failure || test.problem}
      disabled={busy || !pending.length || !!test.problem}
      apply={() => apply(planning ? next : list)}
      secondary={
        <>
          <button
            aria-pressed={advancedView}
            onClick={() => {
              advance(!advancedView);
              tap(false);
              browse("effects");
            }}
          >
            {t(advancedView ? "motionAdvancedHide" : "motionAdvanced")}
          </button>
          <span className="fx-summary">
            {groupsNow.length} {t("fx.stopCount")} ·{" "}
            {(duration / 1000).toFixed(2)} s
          </span>
        </>
      }
    >
      <div className="fx-studio">
        <main className="fields">
          <div className="fx-tabs">
            {(["effects", "static", "plan"] as const).map((k, i) => (
              <button
                key={k}
                aria-pressed={tab === k}
                onClick={() => browse(k)}
              >
                {t(["motionEditor", "motionAppearance", "motionArrange"][i])}
              </button>
            ))}
          </div>
          <Preview
            tool={tool}
            plan={plan}
            span={span}
            auto={validNow && !reduce && (!!hover || sequence > 0)}
            sequence={sequence}
            path={!staticOnly && !planning && !hover ? a : undefined}
            pointKey={
              a && ["write", "trace"].includes(a.kind)
                ? "controlPoints"
                : pathKey
            }
            onCamera={(v) => (camera.current = v)}
            change={change}
          />
          {!planning && (
            <PickMany
              label={t("motionGroup") + (active ? " · " + desc(active) : "")}
              options={objects}
              ids={selection}
              change={(v) => {
                select(v);
                peek(undefined);
                decorate(undefined);
              }}
              order
            />
          )}
          {!staticOnly && !planning && (
            <>
              <div className="fx-grid">
                <Pick
                  label={t("fx.groupList")}
                  options={options(t, Object.keys(groups), "mg.")}
                  value={group}
                  change={show}
                />
                <Pick
                  label={t("motionMode")}
                  value={mode}
                  options={[
                    ["add", t("motionAdd")],
                    ...(a && !a.locked
                      ? [["replace", t("motionReplace")] as [string, string]]
                      : []),
                  ]}
                  change={modeTo}
                />
              </div>
              <div className="fx-choices fx-presets">
                {presets.map((k) => {
                  const Icon = icons[k] ?? groups[actions[k].group];
                  return (
                    <button
                      key={k}
                      data-effect={k}
                      type="button"
                      aria-pressed={a?.kind === k}
                      onMouseEnter={() => !reduce && peek(k)}
                      onMouseLeave={() => peek(undefined)}
                      onFocus={() => !reduce && peek(k)}
                      onBlur={() => peek(undefined)}
                      onClick={() => pick(k)}
                    >
                      <Icon />
                      {label(k, lang)}
                      {!simple(k) && <ChevronRight />}
                    </button>
                  );
                })}
              </div>
              {!presets.length && <p className="hint">{t("fx.unavailable")}</p>}
              <Check label={t("motionQuick")} value={quick} change={tap} />
              <Check
                label={t("motionAuto")}
                value={automatic}
                change={stagger}
              />
              <small>{t(quick ? "motionHelp" : "fx.advancedHint")}</small>
              {scene.steps.some((s: Obj) => !s.autoMotion) && (
                <Pick
                  label={t("fx.step")}
                  value={step}
                  options={[
                    ["", t("fx.newStep")],
                    ...scene.steps
                      .filter((s: Obj) => !s.autoMotion)
                      .map((s: Obj) => [s.id, s.title || s.id]),
                  ]}
                  change={pin}
                />
              )}
            </>
          )}
          {planning && (
            <>
              <Pick
                label={t("fx.plan")}
                options={["points", "visual", "data", "flow"].map((k) => [
                  k,
                  t("fx." + k + "Plan"),
                ])}
                value={scheme}
                change={(v) => {
                  organize(v);
                  permit([]);
                }}
              />
              <Check
                label={t("motionAuto")}
                value={automatic}
                change={stagger}
              />
              <p className="hint">{t("fx.planPreview")}</p>
              {conflicts.length > 0 && (
                <>
                  <strong>{t("fx.conflicts")}</strong>
                  {conflicts.map((r) => (
                    <Check
                      key={r.action.id}
                      label={
                        label(r.action.kind, lang) +
                        " · " +
                        desc(objects.find((o) => o.id === r.action.targets[0]))
                      }
                      value={include.includes(r.action.id)}
                      change={(add) =>
                        permit(
                          add
                            ? [...include, r.action.id]
                            : include.filter((i) => i !== r.action.id),
                        )
                      }
                    />
                  ))}
                </>
              )}
            </>
          )}
          {staticOnly && <p className="hint">{t("motionStatic")}</p>}
        </main>
        <section className="fields fx-sidebar">
          {staticOnly ? (
            active ? (
              <Appearance
                t={t}
                look={look ?? active.appearance ?? {}}
                change={decorate}
              />
            ) : (
              <p>{t("motionDisabled")}</p>
            )
          ) : planning ? (
            <>
              <strong>{t("motionFlow")}</strong>
              <ol className="fx-plan">
                {groupsNow.map((s, i) => (
                  <li key={s.id}>
                    <b>{i + 1}</b>{" "}
                    {s.actions
                      .map(
                        (v) =>
                          label(v.kind, lang) +
                          " · " +
                          desc(objects.find((o) => o.id === v.targets[0])),
                      )
                      .join(" + ")}
                  </li>
                ))}
              </ol>
            </>
          ) : (
            <>
              <details open className="fx-library-list">
                <summary>
                  {t("motionList")} · {list.length}
                </summary>
                <AnimationList
                  tool={tool}
                  list={list}
                  objects={objects}
                  plan={plan}
                  advanced={advancedView}
                  ids={ids}
                  targets={selection}
                  choose={selectItems}
                  change={(v) => {
                    tap(false);
                    update(v);
                    fail("");
                  }}
                  preview={(id) => {
                    selectItems([id]);
                    replay((i) => i + 1);
                  }}
                />
              </details>
              {a && (
                <>
                  <div className="fx-row">
                    <strong>{label(a.kind, lang)}</strong>
                    <small>
                      {span.start}–{span.end} ms
                    </small>
                    <IconButton
                      label={t("motionPreview")}
                      onClick={() => replay((i) => i + 1)}
                    >
                      <Play />
                    </IconButton>
                  </div>
                  {chosen?.fixed && (
                    <small>
                      {t("motionManual")} · {chosen.name}
                    </small>
                  )}
                  <Detail
                    tool={tool}
                    key={a.id}
                    objects={objects}
                    a={a}
                    change={change}
                    pointKey={
                      ["trace", "write"].includes(a.kind)
                        ? "controlPoints"
                        : pathKey
                    }
                    selectPath={path}
                    poses={poses}
                    updatePoses={changePoses}
                    references={(id) =>
                      list
                        .filter((r) => r.action.viewId === id)
                        .map((r) => r.name + " · " + label(r.action.kind, lang))
                    }
                    camera={() => camera.current}
                    advanced={advancedView}
                  />
                </>
              )}
              {!!list.length && (
                <button
                  className="danger"
                  onClick={() => {
                    update(
                      list.filter(
                        (r) =>
                          r.action.locked ||
                          (selection.length &&
                            !r.action.targets.some((id) =>
                              selection.includes(id),
                            )),
                      ),
                    );
                    choose([]);
                    tap(false);
                  }}
                >
                  {t("motionClear")}
                </button>
              )}
            </>
          )}
        </section>
      </div>
    </ToolDialog>
  );
}

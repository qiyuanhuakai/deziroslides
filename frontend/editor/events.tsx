import { useState } from "react";
import type { Obj } from "../engine/plan";
import { definitions, uid, submit, record, type ToolProps } from "./authoring";
import { ToolDialog, usePreview } from "./toolDialog";
import { Tryout } from "./simulation";
import { Field, Numeric, Pick, items, options } from "./controls";
import { Check } from "./dataset";
import {
  EntryBar,
  Expression,
  IdList,
  replaceRow,
  variableList,
} from "./expression";
import { sceneChange, shortName, choices } from "./children";
import { initial } from "../engine/expressions";

const triggers = [
  "activate",
  "click",
  "key",
  "hover",
  "drag",
  "selection",
  "enter",
  "stop",
];
const actions = [
  "openScene",
  "return",
  "home",
  "setVariable",
  "toggleLayer",
  "select",
  "highlight",
  "space",
  "compare",
  "setStage",
  "track",
  "jump",
  "reset",
];
const motions = [
  "focus",
  "orbit",
  "explode",
  "assemble",
  "stack",
  "peel",
  "flip",
  "restoreCamera",
  "front",
];
const modes = ["single", "pair", "four", "overview"];

export function Rules(tool: ToolProps) {
  const { doc, t, request, view } = tool;
  const objects = definitions(doc.scene).filter(
    (o) => o.type !== "group" && o.type !== "edge",
  );
  const first = objects.find((o) => request.ids?.includes(o.id)) ?? objects[0];
  const vars = variableList(doc),
    layers: Obj[] = doc.scene.layers ?? [],
    stages: Obj[] = doc.scene.stages ?? [],
    views: Obj[] = doc.scene.views ?? [];
  const [created, add] = useState<Obj[]>([]);
  const children = [...choices(doc), ...created];
  const [rules, change] = useState<Obj[]>(doc.scene.events ?? []);
  const [i, select] = useState(
    Math.max(
      0,
      rules.findIndex((r) => r.on.elementId === first?.id),
    ),
  );
  const [j, choose] = useState(0);
  const rule = rules[i];
  const edit = (patch: Obj) => change(replaceRow(rules, i, patch));
  const action = rule?.actions?.[j];
  const replace = (a: Obj) =>
    edit({
      actions: rule.actions.map((v: Obj, n: number) => (n === j ? a : v)),
    });
  const update = (o: Obj) => replace({ ...action, ...o });
  const available = actions.filter((k) => {
    if (k === "setVariable") return vars.length > 0;
    if (k === "toggleLayer") return layers.length > 0;
    if (k === "setStage") return stages.length > 0;
    if (k === "compare") return views.length > 0;
    return true;
  });
  const defaultAction = (
    type: string,
    target = rule?.on.elementId ?? first?.id,
  ): Obj => {
    switch (type) {
      case "openScene":
        return { type, sceneId: children[0]?.id, returnPolicy: "restore" };
      case "setVariable":
        return { type, variableId: vars[0].id, expr: initial(vars[0]) };
      case "toggleLayer":
        return { type, layerId: layers[0].id };
      case "space":
        return {
          type,
          action: "focus",
          ids: target ? [target] : [],
          padding: 50,
        };
      case "select":
      case "highlight":
        return { type, ids: target ? [target] : [] };
      case "jump":
        return {
          type,
          slideId:
            doc.slides.find((s: Obj) => s.id !== view.navigator?.current)?.id ??
            doc.slides[0].id,
          stepId: "",
        };
      case "compare":
        return { type, mode: "four" };
      case "setStage":
        return { type, stageId: stages[0].id, progress: 1 };
      case "track":
        return { type, locked: true };
      default:
        return { type };
    }
  };
  const newAction = () =>
    defaultAction(
      children.length
        ? "openScene"
        : layers.length
          ? "toggleLayer"
          : vars.length
            ? "setVariable"
            : "highlight",
    );
  const makeRule = () => ({
    id: uid("event"),
    on: first ? { type: "activate", elementId: first.id } : { type: "enter" },
    actions: [newAction()],
  });
  const commands = [
    ...created
      .filter((c) =>
        rules.some((r) => r.actions.some((a: Obj) => a.sceneId === c.id)),
      )
      .map((child) => record("scenes", child)),
    sceneChange(request.scene, { events: rules }),
  ];
  const preview = usePreview(tool, commands);
  const invalid = rules.some(
    (r) =>
      !r.actions.length ||
      r.actions.some((a: Obj) => a.type === "openScene" && !a.sceneId),
  );
  const variable = vars.find((v) => v.id === action?.variableId);
  const changeOn = (patch: Obj) => edit({ on: { ...rule.on, ...patch } });
  const test = rule?.on;
  const sim =
    test && !["stop", "enter", "selection"].includes(test.type)
      ? {
          ...test,
          type: test.type === "click" ? "activate" : test.type,
          dx: 36,
          dy: 20,
          x: 0.52,
          y: 0.43,
        }
      : undefined;
  const go = doc.scenes.find((sc: Obj) => sc.slideId === action?.slideId);
  const planes = doc.scene.planes ?? [];
  const name = (rule: Obj) => {
    const target = objects.find((o) => o.id === rule.on.elementId);
    return (
      rule.title ||
      [
        target ? shortName(target) : t("on_" + rule.on.type),
        rule.actions[0] && t("act_" + rule.actions[0].type),
      ]
        .filter(Boolean)
        .join(" → ")
    );
  };
  return (
    <ToolDialog
      tool={tool}
      wide
      apply={() => submit(tool, commands)}
      disabled={invalid || preview.pending || !!preview.problem}
      reason={invalid ? t("ruleDefaults") : preview.problem}
    >
      <div className="author-grid">
        <div className="fields rule-list">
          <EntryBar
            rows={rules}
            i={i}
            choose={(n) => {
              select(n);
              choose(0);
            }}
            save={change}
            label={t("ruleSelect")}
            name={name}
            create={makeRule}
            ordered
            t={t}
          />
          {!rule ? (
            <p className="hint">{t("noRule")}</p>
          ) : (
            <>
              <Field
                label={t("ruleName")}
                value={rule.title}
                placeholder={name(rule)}
                change={(title) => edit({ title })}
              />
              <div className="pair">
                <Pick
                  label={t("whenTrigger")}
                  value={test.type}
                  options={options(t, triggers, "on_")}
                  change={(type) =>
                    changeOn({
                      type,
                      elementId: ["stop", "enter"].includes(type)
                        ? undefined
                        : (test.elementId ?? first?.id),
                      key: type === "key" ? "Enter" : undefined,
                    })
                  }
                />
                {!["enter", "stop"].includes(test.type) && (
                  <Pick
                    label={t("sourceItem")}
                    value={test.elementId}
                    options={[
                      ["", t("noSource")],
                      ...items(objects, shortName),
                    ]}
                    change={(id) => changeOn({ elementId: id || undefined })}
                  />
                )}
              </div>
              {test.type === "key" && (
                <Field
                  label={t("activationKey")}
                  value={test.key}
                  change={(key) => changeOn({ key })}
                  list={["Enter", " ", "a", "d", "f", "i"]}
                />
              )}
              <Pick
                label={t("whereStop")}
                value={test.stepId ?? "*"}
                change={(v) => changeOn({ stepId: v === "*" ? undefined : v })}
                options={[
                  ["*", t("anyStop")],
                  ["", t("base")],
                  ...items(doc.scene.steps),
                ]}
              />
              <Check
                label={t("ruleGuard")}
                value={rule.when !== undefined}
                change={(v) =>
                  edit({
                    when: v
                      ? vars.length
                        ? {
                            op: "eq",
                            args: [{ var: vars[0].id }, initial(vars[0])],
                          }
                        : true
                      : undefined,
                  })
                }
              />
              {rule.when !== undefined && (
                <Expression
                  doc={doc}
                  t={t}
                  label={t("exprCondition")}
                  value={rule.when}
                  def={{ type: "boolean" }}
                  change={(when) => edit({ when })}
                />
              )}
              <div className="rule-actions fields">
                <EntryBar
                  rows={rule.actions}
                  i={j}
                  choose={choose}
                  save={(actions) => edit({ actions })}
                  label={t("ruleAction")}
                  name={(v) => t("act_" + v.type)}
                  create={newAction}
                  ordered
                  t={t}
                />
                {action && (
                  <>
                    <Pick
                      label={t("ruleAction")}
                      value={action.type}
                      options={options(t, available, "act_")}
                      change={(type) => replace(defaultAction(type))}
                    />
                    {action.type === "openScene" && (
                      <>
                        {!!children.length && (
                          <Pick
                            label={t("subscene")}
                            options={items(children)}
                            value={action.sceneId}
                            change={(sceneId) => update({ sceneId })}
                          />
                        )}
                        <button
                          data-create="child"
                          onClick={() => {
                            const sc = {
                              id: uid("detail"),
                              title:
                                t("sceneDraft") + " " + (children.length + 1),
                              base: { elements: [] },
                              steps: [],
                            };
                            add([...created, sc]);
                            update({ sceneId: sc.id });
                          }}
                        >
                          {t("sceneNew")}
                        </button>
                        {created.some((c) => c.id === action.sceneId) && (
                          <Field
                            label={t("sceneTitle")}
                            value={
                              created.find((c) => c.id === action.sceneId)
                                ?.title
                            }
                            change={(title) =>
                              add(
                                created.map((c) =>
                                  c.id === action.sceneId ? { ...c, title } : c,
                                ),
                              )
                            }
                          />
                        )}
                      </>
                    )}
                    {action.type === "jump" && (
                      <div className="pair">
                        <Pick
                          label={t("page")}
                          options={items(doc.slides)}
                          value={action.slideId}
                          change={(slideId) => update({ slideId, stepId: "" })}
                        />
                        <Pick
                          label={t("step")}
                          options={[["", t("base")], ...items(go?.steps)]}
                          value={action.stepId}
                          change={(stepId) => update({ stepId })}
                        />
                      </div>
                    )}
                    {action.type === "setVariable" && (
                      <>
                        <Pick
                          label={t("chooseVariable")}
                          options={items(vars)}
                          value={action.variableId}
                          change={(id) =>
                            update({
                              variableId: id,
                              expr: initial(vars.find((v) => v.id === id)!),
                              value: undefined,
                            })
                          }
                        />
                        {variable && (
                          <Expression
                            doc={doc}
                            t={t}
                            label={t("exprValue")}
                            value={action.expr ?? action.value}
                            def={variable}
                            change={(expr) =>
                              update({ expr, value: undefined })
                            }
                          />
                        )}
                      </>
                    )}
                    {action.type === "toggleLayer" && (
                      <Pick
                        label={t("layers")}
                        value={action.layerId}
                        options={items(layers)}
                        change={(layerId) => update({ layerId })}
                      />
                    )}
                    {action.type === "space" && (
                      <>
                        <Pick
                          label={t("spaceMotion")}
                          options={options(t, motions, "space_")}
                          value={action.action}
                          change={(key) => update({ action: key })}
                        />
                        {["explode", "stack", "peel", "flip"].includes(
                          action.action,
                        ) && (
                          <div className="pair">
                            <Pick
                              label={t("motionAxis")}
                              value={
                                action.axis ??
                                (action.action === "flip" ? "y" : "z")
                              }
                              options={
                                action.action === "flip"
                                  ? ["x", "y"]
                                  : ["x", "y", "z"]
                              }
                              change={(axis) => update({ axis })}
                            />
                            {action.action !== "flip" ? (
                              <Numeric
                                label={t("planeGap")}
                                value={action.spacing ?? 84}
                                change={(spacing) => update({ spacing })}
                              />
                            ) : (
                              <Field
                                label={t("backContent")}
                                value={action.back}
                                change={(back) => update({ back })}
                              />
                            )}
                          </div>
                        )}
                        {action.action === "focus" && (
                          <Numeric
                            label={t("spacePadding")}
                            min={0}
                            value={action.padding ?? 50}
                            change={(padding) => update({ padding })}
                          />
                        )}
                        {action.action === "orbit" && (
                          <div className="pair">
                            {["angleX", "angleY"].map((k) => (
                              <Numeric
                                key={k}
                                label={t(k)}
                                min={-75}
                                max={75}
                                value={action[k] ?? (k === "angleX" ? 16 : -26)}
                                change={(v) => update({ [k]: v })}
                              />
                            ))}
                          </div>
                        )}
                      </>
                    )}
                    {(["highlight", "select"].includes(action.type) ||
                      (action.type === "space" &&
                        !["front", "restoreCamera", "assemble"].includes(
                          action.action,
                        ))) && (
                      <IdList
                        rows={[...planes, ...objects]}
                        value={
                          action.ids ??
                          (action.elementId ? [action.elementId] : [])
                        }
                        change={(ids) => update({ ids, elementId: undefined })}
                      />
                    )}
                    {action.type === "track" && (
                      <>
                        <Check
                          label={t("lockTrack")}
                          value={action.locked}
                          change={(locked) => update({ locked })}
                        />
                        <Check
                          label={t("sessionWide")}
                          value={action.shared}
                          change={(shared) => update({ shared })}
                        />
                      </>
                    )}
                    {action.type === "compare" && (
                      <>
                        <Pick
                          label={t("compareViews")}
                          options={options(t, modes, "compare_")}
                          value={action.mode}
                          change={(mode) => update({ mode })}
                        />
                        {["single", "pair"].includes(action.mode) && (
                          <IdList
                            rows={views}
                            value={action.ids ?? []}
                            change={(ids) =>
                              update({
                                ids: ids.slice(
                                  action.mode === "single" ? -1 : -2,
                                ),
                              })
                            }
                          />
                        )}
                        <Check
                          label={t("cameraLink")}
                          value={action.linked}
                          change={(linked) => update({ linked })}
                        />
                      </>
                    )}
                    {action.type === "setStage" && (
                      <div className="pair">
                        <Pick
                          label={t("phaseLabel")}
                          options={items(stages)}
                          value={action.stageId}
                          change={(stageId) => update({ stageId })}
                        />
                        <Numeric
                          label={t("phaseProgress")}
                          value={action.progress ?? 1}
                          min={0}
                          max={1}
                          step={0.01}
                          change={(progress) => update({ progress })}
                        />
                      </div>
                    )}
                  </>
                )}
              </div>
            </>
          )}
          <p className="hint">{t("simulateTip")}</p>
          <p className="hint">{t("ruleDefaults")}</p>
        </div>
        <Tryout
          tool={tool}
          plan={preview.plan}
          simulate={sim}
          selected={test?.elementId}
        />
      </div>
    </ToolDialog>
  );
}

import { useState } from "react";
import type { Obj } from "../engine/plan";
import { uid, definitions, type ToolProps } from "./authoring";
import { Pick, Field, items, options } from "./controls";
import { Check } from "./dataset";
import { shortName } from "./children";
import {
  Commands,
  Impact,
  fieldLabel,
  stepItems,
  setScene,
} from "./semanticTools";
const variableType: Record<string, string> = {
  switch: "boolean",
  slider: "number",
  handle: "number",
  options: "enum",
};
export function ControlForm(p: ToolProps) {
  const { doc, request, t } = p,
    sc = doc.scene;
  const controls: Obj[] = sc.controls ?? [];
  const [key, choose] = useState(controls[0]?.id ?? "");
  const original = controls.find((x) => x.id === key);
  return (
    <EditControl
      p={p}
      key={key}
      original={original}
      header={
        <Pick
          label={t("controlEditor")}
          options={[["", t("ctrlNew")], ...items(controls, (x) => x.label)]}
          value={key}
          change={choose}
        />
      }
    />
  );
}
function EditControl({
  p,
  original,
  header,
}: {
  p: ToolProps;
  original?: Obj;
  header: React.ReactNode;
}) {
  const { doc, t, request } = p,
    sc = doc.scene;
  const [fresh] = useState(() => uid("control")),
    [variableId] = useState(() => uid("variable")),
    [eventId] = useState(() => uid("event"));
  const [kind, pick] = useState<string>(original?.kind ?? "slider"),
    [label, name] = useState(original?.label ?? ""),
    [remove, drop] = useState(false);
  const [v, attach] = useState(original?.variableId ?? ""),
    [ev, trigger] = useState(original?.eventId ?? "");
  const [min, lo] = useState(original?.min ?? 0),
    [max, hi] = useState(original?.max ?? 100),
    [step, stride] = useState(original?.step ?? 1);
  const [handle, track] = useState(
      original?.elementId ?? request.ids?.[0] ?? "",
    ),
    [axis, orient] = useState(original?.axis ?? "right"),
    [travel, span] = useState(original?.travel ?? 240);
  const [optionsText, setOptions] = useState(
    [t("ctrlOptionA"), t("ctrlOptionB")].join("\n"),
  );
  const [initial, init] = useState<any>(0),
    [link, bind] = useState(false);
  const nodes = definitions(sc);
  const [target, setTarget] = useState(
      request.ids?.[0] ?? nodes[0]?.id ?? "camera",
    ),
    [prop, setProp] = useState("");
  const [slide, jump] = useState(p.view.navigator!.current),
    [stop, position] = useState("");
  const page = doc.scenes.find((v: Obj) => v.slideId === slide);
  const type = variableType[kind],
    numeric = type === "number";
  const vars: Obj[] = [
    ...(sc.variables ?? []),
    ...(doc.variables ?? []),
  ].filter((d) => d.type === type);
  const def = vars.find((o) => o.id === v);
  const selections =
    def?.options ??
    optionsText
      .split("\n")
      .map((v: string) => v.trim())
      .filter(Boolean);
  const start =
    def?.initial ??
    def?.default ??
    (type === "enum"
      ? selections.includes(initial)
        ? initial
        : selections[0]
      : initial);
  const variable = def ?? {
    id: variableId,
    title: label,
    type,
    initial: start,
    options: type === "enum" ? selections : undefined,
  };
  const ctrl: Obj = {
    ...original,
    id: original?.id ?? fresh,
    label,
    kind,
    elementId:
      kind === "handle"
        ? handle || undefined
        : original?.kind === "handle"
          ? undefined
          : original?.elementId,
    axis: kind === "handle" ? axis : undefined,
    travel: kind === "handle" ? travel : undefined,
    variableId: type ? variable.id : undefined,
    min: numeric ? min : undefined,
    max: numeric ? max : undefined,
    step: numeric ? step : undefined,
    options: type === "enum" ? selections : undefined,
    eventId: ev || undefined,
  };
  const update: Obj = {};
  if (!remove && type && !def)
    update.variables = [...(sc.variables ?? []), variable];
  if (!remove && ["ctrlJump", "ctrlHome", "ctrlReset"].includes(ev)) {
    update.events = [
      ...(sc.events ?? []),
      {
        id: eventId,
        title: label,
        on: { type: "control" },
        actions: [
          ev === "ctrlJump"
            ? { type: "jump", slideId: slide, stepId: stop || undefined }
            : { type: ev === "ctrlHome" ? "home" : "reset" },
        ],
      },
    ];
    ctrl.eventId = eventId;
  }
  const controls: Obj[] = [...(sc.controls ?? [])];
  const index = controls.findIndex((r) => r.id === ctrl.id);
  if (remove) controls.splice(index, 1);
  else if (index < 0) controls.push(ctrl);
  else controls[index] = ctrl;
  update.controls = controls;
  const obj = nodes.find((o) => o.id === target);
  const props =
    type === "boolean"
      ? ["visible"]
      : type === "enum"
        ? [
            obj?.type === "text"
              ? "content"
              : obj?.type === "edge"
                ? "label"
                : "text",
          ]
        : target === "camera"
          ? ["zoom", "x", "y", "tiltX", "tiltY", "roll"]
          : [
              "x",
              "y",
              "w",
              "h",
              "opacity",
              "scale",
              "rotateZ",
              "style.fontSize",
            ];
  const property = props.includes(prop) ? prop : props[0];
  if (!remove && link && type)
    update.bindings = [
      ...(sc.bindings ?? []),
      {
        targetId: target,
        property,
        expr: { var: variable.id },
        fallback: start,
      },
    ];
  const invalid =
    !remove &&
    (!label.trim() ||
      (!type && !ev) ||
      (kind === "handle" &&
        (!handle ||
          travel <= 0 ||
          travel > 100000 ||
          !nodes.some(
            (o) => o.id === handle && !["edge", "group"].includes(o.type),
          ))) ||
      (numeric && (step <= 0 || max <= min || start < min || start > max)) ||
      (type === "enum" && !selections.length));
  return (
    <Commands
      p={p}
      commands={[setScene(sc.id, update)]}
      disabled={invalid}
      extra={
        <>
          <Impact p={p} objects={[target]} />
          <p className="hint">{t("ctrlHint")}</p>
          {!!original && (
            <Check label={t("semDelete")} value={remove} change={drop} />
          )}
        </>
      }
    >
      {header}
      {!remove && (
        <>
          <Pick
            label={t("semType")}
            value={kind}
            options={options(
              t,
              ["button", "switch", "slider", "options", "handle"],
              "ctrlType.",
            )}
            change={(k) => {
              pick(k);
              attach("");
              init(k === "switch" ? false : 0);
              bind(false);
            }}
          />
          <Field label={t("ctrlLabel")} value={label} change={name} />
          {type && (
            <>
              <Pick
                label={t("ctrlVariable")}
                options={[["", t("ctrlCreate")], ...items(vars)]}
                value={v}
                change={attach}
              />
              {numeric && (
                <div className="pair">
                  <Field
                    label={t("paramMin")}
                    type="number"
                    value={min}
                    change={lo}
                  />
                  <Field
                    label={t("paramMax")}
                    type="number"
                    value={max}
                    change={hi}
                  />
                  <Field
                    label={t("ctrlStep")}
                    type="number"
                    value={step}
                    change={stride}
                  />
                  {!def && (
                    <Field
                      label={t("ctrlInitial")}
                      type="number"
                      min={min}
                      max={max}
                      step={step}
                      value={initial}
                      change={init}
                    />
                  )}
                </div>
              )}
              {!def && type === "boolean" && (
                <Check label={t("ctrlInitial")} value={initial} change={init} />
              )}
              {!def && type === "enum" && (
                <>
                  <label>
                    {t("ctrlChoices")}
                    <textarea
                      value={optionsText}
                      onChange={(e) => setOptions(e.target.value)}
                    />
                  </label>
                  <Pick
                    label={t("ctrlInitial")}
                    options={selections}
                    value={start}
                    change={init}
                  />
                </>
              )}
              {kind === "handle" && (
                <>
                  <Pick
                    label={t("ctrlHandleObject")}
                    value={handle}
                    options={[
                      ["", t("semNone")],
                      ...items(
                        nodes.filter(
                          (o) => !["edge", "group"].includes(o.type),
                        ),
                        shortName,
                      ),
                    ]}
                    change={track}
                  />
                  <div className="pair">
                    <Pick
                      label={t("ctrlAxis")}
                      value={axis}
                      options={options(
                        t,
                        ["right", "up", "left", "down"],
                        "ctrlAxis.",
                      )}
                      change={orient}
                    />
                    <Field
                      label={t("ctrlTravel")}
                      type="number"
                      min={1}
                      max={100000}
                      value={travel}
                      change={span}
                    />
                  </div>
                  <p className="hint">{t("ctrlTravelHint")}</p>
                </>
              )}
              <Check label={t("ctrlLink")} value={link} change={bind} />
              {link && (
                <div className="pair">
                  <Pick
                    label={t("semTargetNode")}
                    value={target}
                    options={[
                      ...(numeric
                        ? [["camera", t("camera")] as [string, string]]
                        : []),
                      ...items(nodes, shortName),
                    ]}
                    change={setTarget}
                  />
                  <Pick
                    label={t("ctrlProperty")}
                    value={property}
                    options={props.map((k) => [k, fieldLabel(t, k)])}
                    change={setProp}
                  />
                </div>
              )}
            </>
          )}
          <Pick
            label={t("ctrlEvent")}
            options={[
              ["", t("semNone")],
              ...options(t, ["ctrlJump", "ctrlReset", "ctrlHome"]),
              ...items(sc.events, shortName),
            ]}
            value={ev}
            change={trigger}
          />
          {ev === "ctrlJump" && (
            <div className="pair">
              <Pick
                label={t("page")}
                options={items(doc.slides)}
                value={slide}
                change={(id) => {
                  jump(id);
                  position("");
                }}
              />
              <Pick
                label={t("ctrlStepTarget")}
                value={stop}
                options={[["", t("base")], ...stepItems(page)]}
                change={position}
              />
            </div>
          )}
        </>
      )}
    </Commands>
  );
}

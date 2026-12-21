import { useState } from "react";
import { ArrowDown, ArrowUp, Minus, Plus, Trash2 } from "lucide-react";
import { Field, Pick, items, options } from "../controls";
import { IconButton } from "../toolbar";
import type { ToolProps } from "../authoring";
import { uid } from "../authoring";
import type { Obj } from "../../engine/plan";
import contract from "../../../schema/motion.schema.json" with { type: "json" };
import {
  list,
  styles,
  type MotionAction as Action,
  type MotionPoint,
} from "../../engine/motion/types";
import { paragraphNodes } from "../../engine/motion/parts";
import { rich } from "../../engine/content";
import { defaults, desc } from "./model";
type T = ToolProps["t"];
export function Check({
  value,
  label,
  change,
}: {
  value?: boolean;
  label: string;
  change: (flag: boolean) => void;
}) {
  return (
    <label className="fx-check">
      <input
        type="checkbox"
        checked={!!value}
        onChange={(e) => change(e.target.checked)}
      />
      {label}
    </label>
  );
}
export function PointFields({
  t,
  v = {},
  keys,
  change,
}: {
  t: T;
  v?: Obj;
  keys: string[];
  change: (o: Obj) => void;
}) {
  return (
    <div className="fx-grid">
      {keys.map((key) => {
        const def = (contract.$defs.point.properties as Obj)[key];
        return (
          <Field
            key={key}
            label={
              key.length === 1 && key !== "t"
                ? key.toUpperCase()
                : t("fx." + key)
            }
            type="number"
            value={v[key]}
            min={def?.minimum}
            max={def?.maximum}
            change={(x) => change({ ...v, [key]: x === "" ? undefined : x })}
          />
        );
      })}
    </div>
  );
}
function TimingCurve({
  values,
  change,
}: {
  values: number[];
  change: (v: number[]) => void;
}) {
  const [a, b, c, d] = values;
  return (
    <div className="fx-bezier">
      <svg viewBox="-10 -20 120 140">
        <path
          d="M0 100 L100 0"
          fill="none"
          stroke="currentColor"
          opacity=".22"
        />
        <path
          d={
            "M0 100L" +
            100 * a +
            " " +
            100 * (1 - b) +
            "M100 0L" +
            100 * c +
            " " +
            100 * (1 - d)
          }
          fill="none"
          stroke="currentColor"
          opacity=".48"
        />
        <path
          d={
            "M0 100 C" +
            100 * a +
            " " +
            100 * (1 - b) +
            " " +
            100 * c +
            " " +
            100 * (1 - d) +
            " 100 0"
          }
          fill="none"
          stroke="var(--accent)"
          strokeWidth="2"
        />
        {[0, 2].map((i) => (
          <circle
            key={i}
            r={5}
            cx={values[i] * 100}
            cy={(1 - values[i + 1]) * 100}
            fill="var(--accent)"
            onPointerDown={(e) =>
              e.currentTarget.setPointerCapture(e.pointerId)
            }
            onPointerMove={(e) => {
              if (!e.currentTarget.hasPointerCapture(e.pointerId)) return;
              const g =
                e.currentTarget.ownerSVGElement!.getBoundingClientRect();
              const out = values.slice();
              out[i] = Math.min(
                1,
                Math.max(
                  0,
                  Math.round(((e.clientX - g.x) * 120) / g.width - 10) / 100,
                ),
              );
              out[i + 1] =
                Math.round(120 - ((e.clientY - g.y) * 140) / g.height) / 100;
              change(out);
            }}
          />
        ))}
      </svg>
      <div className="fx-grid">
        {values.map((x, i) => (
          <Field
            key={i}
            label={["X₁", "Y₁", "X₂", "Y₂"][i]}
            type="number"
            step={0.01}
            value={x}
            change={(v) =>
              change(values.map((y, j) => (i === j ? Number(v) : y)))
            }
          />
        ))}
      </div>
    </div>
  );
}
export function fieldKit(t: T, a: Obj, val: Obj, change: (v: Obj) => void) {
  const set = (key: string, x: any) =>
    change({ [key]: x === "" ? undefined : x });
  const label = (k: string) => t("fx." + k);
  const fields = contract.$defs.action.properties as Obj;
  const number = (k: string, fallback?: number, step?: number) => {
    const f = fields[k];
    return (
      <Field
        key={k}
        type="number"
        label={label(k)}
        value={a[k]}
        min={f?.minimum}
        max={f?.maximum}
        step={step ?? (f?.type === "integer" ? 1 : undefined)}
        change={(v) => set(k, v)}
        placeholder={String(val[k] ?? fallback ?? "")}
      />
    );
  };
  const pick = (
    k: string,
    keys: string[] = fields[k].enum,
    inherit = true,
    fn?: (x: string) => void,
  ) => (
    <Pick
      key={k}
      label={label(k)}
      value={a[k]}
      options={[
        ...(inherit
          ? [
              [
                "",
                t("fx.inherit") + (val[k] ? " · " + t("fx." + val[k]) : ""),
              ] as [string, string],
            ]
          : []),
        ...options(t, keys, "fx."),
      ]}
      change={fn ?? ((v) => set(k, v))}
    />
  );
  const check = (k: string) => (
    <Check key={k} label={label(k)} value={a[k]} change={(v) => set(k, v)} />
  );
  const text = (k: string, type = "text") => (
    <Field
      key={k}
      label={label(k)}
      value={a[k]}
      type={type}
      change={(v) => set(k, v)}
    />
  );
  return { number, pick, check, text, set };
}
export function Rhythm({
  t,
  a,
  val,
  change,
  full = true,
}: {
  t: T;
  a: Obj;
  val: Obj;
  change: (v: Obj) => void;
  full?: boolean;
}) {
  const { number, pick, set } = fieldKit(t, a, val, change);
  return (
    <>
      <div className="fx-grid">
        {pick("style", Object.keys(styles))}
        {pick("ease")}
        {number("speed", 1, 0.1)}
        {number("staggerMs", 0)}
        {full && number("lagMs", 0)}
        {val.ease === "inertia" && number("inertia", 6)}
        {val.ease === "spring" && (
          <>
            {number("stiffness", 145)}
            {number("damping", 14)}
          </>
        )}
        {number("anticipation", 0, 0.01)}
        {number("settle", 0, 0.01)}
      </div>
      {val.ease === "bezier" && (
        <TimingCurve
          values={val.bezier ?? [0.33, 0, 0.67, 1]}
          change={(v) => set("bezier", v)}
        />
      )}
    </>
  );
}
export function PickMany({
  label,
  options,
  ids,
  change,
  order = false,
}: {
  label: string;
  options: Obj[];
  ids: string[];
  change: (ids: string[]) => void;
  order?: boolean;
}) {
  const list = order
    ? [...options].sort(
        (a, b) =>
          (ids.includes(a.id) ? ids.indexOf(a.id) : Infinity) -
          (ids.includes(b.id) ? ids.indexOf(b.id) : Infinity),
      )
    : options;
  return (
    <details className="fx-many">
      <summary>
        {label} · {ids.length}
      </summary>
      <div>
        {list.map((o) => {
          const n = ids.indexOf(o.id);
          return (
            <div className="fx-row" key={o.id}>
              <Check
                label={desc(o)}
                value={n >= 0}
                change={(add) =>
                  change(add ? [...ids, o.id] : ids.filter((id) => id !== o.id))
                }
              />
              {n >= 0 && order && (
                <button
                  type="button"
                  onClick={() =>
                    change([o.id, ...ids.filter((k) => k !== o.id)])
                  }
                >
                  {n + 1} ↑
                </button>
              )}
            </div>
          );
        })}
      </div>
    </details>
  );
}
export function Detail({
  tool,
  objects,
  a,
  change,
  pointKey,
  selectPath,
  poses,
  updatePoses,
  references,
  camera,
  advanced,
}: {
  tool: ToolProps;
  objects: Obj[];
  a: Action;
  change: (d: Obj) => void;
  pointKey: string;
  selectPath: (v: string) => void;
  poses: Obj[];
  updatePoses: (v: Obj[]) => void;
  references: (id: string) => string[];
  camera: () => Obj;
  advanced: boolean;
}) {
  const { t, doc } = tool,
    kind = a.kind;
  const [title, name] = useState("");
  const o = objects.find((o) => o.id === a.targets[0]),
    val = defaults(doc, o, a);
  const { number, pick, text, check, set } = fieldKit(t, a, val, change);
  const is = (s: string) => s.split(" ").includes(kind);
  const cam = kind.startsWith("camera.");
  const transform = is("transform match split merge copyTransform");
  const path = cam || is("path particles trace write");
  const dataset = doc.datasets?.find((d: Obj) => d.id === o?.datasetId);
  const others = objects.filter((o) => !a.targets.includes(o.id));
  function bind(k: string, rows: Obj[] = []) {
    const missing = a[k] && !rows.find((o) => o.id === a[k]);
    return (
      <div>
        {missing && (
          <span role="alert" className="problem">
            {t("fx.missing")}
          </span>
        )}
        <Pick
          label={t("fx." + k)}
          value={a[k]}
          options={[["", t("fx.auto")], ...items(rows, (o) => desc(o) || o.id)]}
          change={(x) => set(k, x)}
        />
      </div>
    );
  }
  function parts() {
    const div = document.createElement("div");
    div.innerHTML = rich(
      o?.type === "markdown" ? o.source : (o?.content ?? o?.text ?? ""),
      o?.type === "markdown",
    );
    return paragraphNodes(div, kind === "levels")
      .map((p) => ({ id: p.key, name: p.text }))
      .filter((p, i, l) => l.findIndex((v) => v.id === p.id) === i);
  }
  const pose = poses.find((p) => p.id === a.viewId);
  const captured = () => {
    const { x, y, tiltX, tiltY, roll, zoom, perspective } = camera();
    return { x, y, tiltX, tiltY, roll, zoom, perspective };
  };
  const pts: MotionPoint[] = a[pointKey] ?? [];
  const timed = pts.length > 1 && pts.every((p) => p.t != null);
  const pathKeys = cam
    ? ["path", "lookPath"]
    : is("trace write")
      ? ["controlPoints"]
      : ["path"];
  const rect = cam || is("spotlight magnify mask") || (transform && !a.to);
  const pos = (k: string, keys: string[]) => (
    <details>
      <summary>{t("fx." + k)}</summary>
      <PointFields
        t={t}
        keys={keys}
        v={a[k]}
        change={(v) => set(k, { x: 0, y: 0, ...v })}
      />
      <button onClick={() => set(k, undefined)}>{t("fx.reset")}</button>
    </details>
  );
  const pair = (k: "from" | "to", u: Obj, i: number) => (
    <Field
      type="number"
      label={t(k === "from" ? "fx.start" : "fx.end")}
      min={0}
      value={u[k]}
      change={(v) =>
        set(
          "pairs",
          a.pairs.map((d: Obj, n: number) =>
            n === i ? { ...u, [k]: String(v) } : d,
          ),
        )
      }
    />
  );
  return (
    <fieldset className="fx-detail" disabled={!!a.locked}>
      <div className="fx-grid">
        {pick("trigger", ["click", "with", "after", "enter"], false, (v) =>
          change({ trigger: v, at: undefined }),
        )}
        {number("durationMs")}
        {number("delayMs", 0)}
        {pick("direction", ["up", "down", "left", "right"])}
        {is("float trace write particles indicate surround magnify") &&
          number("amount")}
        {is(
          "pulse dim spotlight shadow glow particles indicate surround blur underline",
        ) && number("intensity", kind === "pulse" ? 0.075 : 1, 0.05)}
        {is(
          "color rowHighlight indicate surround particles glow max trace write underline",
        ) && text("color", "color")}
        {is("particles dataMorph") && text("endColor", "color")}
        {is("unfold reflow") && (
          <>
            <Pick
              label={t("fx.axis")}
              value={a.axis}
              options={["x", "y", "z"]}
              change={(v) => set("axis", v)}
            />
            {number("spacing", 84)}
          </>
        )}
        {is("particles") && (
          <>
            {number("seed", 1)}
            {number("count", 42)}
            {number("trail", 0.038, 0.01)}
          </>
        )}
        {is("particles flow") && number("rate", 1, 0.1)}
        {is("flow") && number("dash", 8)}
        {is("mask particles") && number("feather", 0)}
        {is("mask") && check("invert")}
        {is("surround indicate mask") &&
          pick("effect", ["ellipse", "rect", "circle", "glow"])}
        {is("trace write flow mask particles") && check("reverse")}
        {is(
          "surround indicate max pulse color spotlight underline glow shadow dim rowHighlight",
        ) && check("hold")}
        {is("compare") && number("pivot", 0.5, 0.01)}
        {is("dataMorph") && (
          <>
            {pick("fromForm")}
            {pick("form", undefined, false)}
          </>
        )}
        {is("count") && (
          <>
            {number("fromValue", 0)}
            {number("precision")}
          </>
        )}
        {is("max compare") && text("label")}
        {is("camera.orbit") && (
          <>
            {number("angle", -26)}
            {number("tilt", 16)}
          </>
        )}
        {is("camera.depth") && (
          <>
            {number("fromValue", 0)}
            {number("value", 0)}
          </>
        )}
        {(cam || is("surround indicate")) && number("padding", cam ? 56 : 8)}
        {is("layout") && (
          <>
            {pick("fromLayout")}
            {pick("layout", undefined, false)}
          </>
        )}
        {is("follow") && bind("followId", others)}
        {is("paragraphs levels dim") && bind("partKey", parts())}
        {is("rows rowHighlight") && bind("rowId", dataset?.rows)}
        {is("columns dataMorph") && bind("columnId", dataset?.columns)}
        {transform && pick("match")}
        {is("pulse particles glow indicate surround") && check("additive")}
      </div>
      {is("write") && <small>{t("fx.writeHelp")}</small>}
      {is("paragraphs") && <small>{t("fx.paragraphHelp")}</small>}
      {is("layout") ? (
        <>
          <PickMany
            label={t("fx.viewIds")}
            options={doc.scene.views ?? []}
            ids={a.viewIds ?? []}
            change={(v) => set("viewIds", v)}
            order
          />
          {pos("region", ["x", "y", "w", "h"])}
          {advanced && (
            <>
              <PickMany
                label={t("fx.fromViewIds")}
                options={doc.scene.views ?? []}
                ids={a.fromViewIds ?? []}
                change={(v) => set("fromViewIds", v.length ? v : undefined)}
                order
              />
              {pos("fromRegion", ["x", "y", "w", "h"])}
            </>
          )}
        </>
      ) : (
        <PickMany
          label={t("fx.targets")}
          options={objects}
          ids={a.targets}
          change={(v) => set("targets", v)}
          order
        />
      )}
      {(transform || is("compare")) && (
        <PickMany
          label={t("fx.to")}
          options={others}
          ids={list(a.to)}
          change={(v) =>
            change({ to: v.length ? v : undefined, rect: undefined })
          }
          order
        />
      )}
      {transform && (
        <details>
          <summary>{t("fx.points")}</summary>
          <small>{t("fx.pairHelp")}</small>
          {(a.pairs ?? []).map((u: Obj, i: number) => (
            <div className="fx-row" key={i}>
              {pair("from", u, i)}
              {pair("to", u, i)}
              <IconButton
                label={t("motionRemove")}
                onClick={() =>
                  set(
                    "pairs",
                    a.pairs.filter((_: unknown, j: number) => i !== j),
                  )
                }
              >
                <Minus />
              </IconButton>
            </div>
          ))}
          <button
            onClick={() =>
              set("pairs", [
                ...(a.pairs ?? []),
                {
                  from: String(a.pairs?.length ?? 0),
                  to: String(a.pairs?.length ?? 0),
                },
              ])
            }
          >
            {t("fx.newPair")}
          </button>
        </details>
      )}
      {rect && pos("rect", ["x", "y", "w", "h"])}
      {is("follow reflow") && pos("origin", ["x", "y", "z"])}
      {cam && (
        <>
          {bind("viewId", poses)}
          {pose &&
            (a.camera || a.rect || a.path?.length || a.lookPath?.length) && (
              <div className="fields">
                <small className="hint">{t("fx.viewOverride")}</small>
                <button
                  onClick={() =>
                    change({
                      camera: undefined,
                      rect: undefined,
                      path: undefined,
                      lookPath: undefined,
                      targets: [],
                    })
                  }
                >
                  {t("fx.useView")}
                </button>
              </div>
            )}
          {pos("camera", [
            "x",
            "y",
            "zoom",
            "tiltX",
            "tiltY",
            "roll",
            "perspective",
          ])}
          <div className="fx-row">
            <Field label={t("fx.cameraTitle")} value={title} change={name} />
            <IconButton
              disabled={!title.trim()}
              label={t("fx.saveCamera")}
              onClick={() => {
                updatePoses([
                  ...poses,
                  {
                    id: uid("pose"),
                    title: title.trim(),
                    camera: captured(),
                  },
                ]);
                name("");
              }}
            >
              <Plus />
            </IconButton>
          </div>
          {poses.length > 0 && (
            <details>
              <summary>
                {t("fx.savedViews")} · {poses.length}
              </summary>
              {poses.map((view, i) => {
                const users = references(view.id);
                const replace = (patch: Obj) =>
                  updatePoses(
                    poses.map((r, n) => (i === n ? { ...r, ...patch } : r)),
                  );
                return (
                  <div className="fx-point" key={view.id}>
                    <div className="fx-row">
                      <Field
                        label={t("fx.cameraTitle")}
                        value={view.title}
                        change={(v) => replace({ title: v })}
                      />
                      <IconButton
                        label={t("motionRemove")}
                        disabled={!!users.length}
                        onClick={() =>
                          updatePoses(poses.filter((p) => p.id !== view.id))
                        }
                      >
                        <Trash2 />
                      </IconButton>
                    </div>
                    <small>
                      {t("fx.viewUses")} · {users.length}
                      {users.length ? " · " + users.join(" / ") : ""}
                    </small>
                    <PointFields
                      t={t}
                      v={view.camera}
                      keys={[
                        "x",
                        "y",
                        "zoom",
                        "tiltX",
                        "tiltY",
                        "roll",
                        "perspective",
                      ]}
                      change={(value) => replace({ camera: value })}
                    />
                    <button onClick={() => replace({ camera: captured() })}>
                      {t("fx.replaceCamera")}
                    </button>
                  </div>
                );
              })}
            </details>
          )}
        </>
      )}
      {path && (
        <details open={advanced || !!pts.length}>
          <summary>{t("fx.path")}</summary>
          <div className="fx-grid">
            <Pick
              label={t("fx.path")}
              value={pointKey}
              options={options(t, pathKeys, "fx.")}
              change={selectPath}
            />
            {pick("curve")}
          </div>
          {pts.length > 1 && (
            <Check
              label={t("fx.keyframes")}
              value={timed}
              change={(v) =>
                set(
                  pointKey,
                  pts.map((p, i) => ({
                    ...p,
                    t: v ? i / (pts.length - 1) : undefined,
                  })),
                )
              }
            />
          )}
          {pts.map((pt, i) => (
            <div key={i} className="fx-point">
              <div className="fx-row">
                <small>{i + 1}</small>
                {[i - 1, i + 1].map((j, k) => (
                  <IconButton
                    key={k}
                    label={t(k ? "motionDown" : "motionUp")}
                    disabled={!pts[j]}
                    onClick={() => {
                      const copy = pts.slice();
                      copy.splice(i, 1);
                      copy.splice(j, 0, pt);
                      set(
                        pointKey,
                        timed
                          ? copy.map((q, k) => ({ ...q, t: pts[k].t }))
                          : copy,
                      );
                    }}
                  >
                    {k ? <ArrowDown /> : <ArrowUp />}
                  </IconButton>
                ))}
                <IconButton
                  label={t("motionRemove")}
                  onClick={() => {
                    const next = pts.filter((_, j) => j !== i);
                    if (timed && next.length > 1) {
                      next[0] = { ...next[0], t: 0 };
                      next[next.length - 1] = { ...next.at(-1)!, t: 1 };
                    }
                    set(pointKey, next.length > 1 ? next : undefined);
                  }}
                >
                  <Trash2 />
                </IconButton>
              </div>
              <PointFields
                t={t}
                v={pt}
                keys={[
                  "x",
                  "y",
                  "z",
                  ...(timed ? ["t"] : []),
                  ...(is("path") ? ["w", "h"] : []),
                  ...(cam && pointKey === "path"
                    ? ["zoom", "tiltX", "tiltY", "roll", "perspective"]
                    : []),
                ]}
                change={(v) =>
                  set(
                    pointKey,
                    pts.map((p, j) => (j === i ? v : p)),
                  )
                }
              />
            </div>
          ))}
          <button
            onClick={() => {
              const last = pts.at(-1) ?? {
                x: cam ? camera().x : (o?.x ?? 0),
                y: cam ? camera().y : (o?.y ?? 0),
              };
              const next: MotionPoint[] = [
                ...(pts.length ? pts : [last]),
                { ...last, x: last.x + 100 },
              ];
              set(
                pointKey,
                timed
                  ? next.map((v, i) => ({
                      ...v,
                      t:
                        i === next.length - 1
                          ? 1
                          : (v.t ?? 0) *
                            ((next.length - 2) / (next.length - 1)),
                    }))
                  : next,
              );
            }}
          >
            {t("fx.pathAdd")}
          </button>
        </details>
      )}
      <details open={advanced}>
        <summary>{t("fx.time")}</summary>
        <Field
          label={t("fx.at")}
          value={a.at ?? ""}
          placeholder="0, <, <<, +=120"
          change={(x) => set("at", /^\d+$/.test(x) ? Number(x) : x)}
        />
        <Rhythm t={t} a={a} val={val} change={change} />
      </details>
    </fieldset>
  );
}

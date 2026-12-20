import { useMemo, useState } from "react";
import { ArrowUp, ArrowDown, RotateCcw, Trash2 } from "lucide-react";
import { Deck, size, type Obj, type State } from "../engine/plan";
import {
  poseFor,
  rootSelection,
  spatialOps,
  type SpaceOptions,
} from "../engine/spatial";
import {
  uid,
  definitions,
  reorder,
  patch,
  submit,
  type ToolProps,
} from "./authoring";
import { Check } from "./dataset";
import {
  Field,
  Numeric,
  Pick,
  options,
  items,
  type Translate,
} from "./controls";
import { Review } from "./design";
import { ToolDialog, usePreview } from "./toolDialog";
import { IconButton } from "./toolbar";
import { Scrubber } from "./scrubber";

export const spaceTools = [
  "spaceMotion",
  "spacePlanes",
  "spaceTags",
  "spaceLayers",
  "spaceStyle",
];
const cfg = (scene_id: string, values: Obj) => ({
  type: "set_scene",
  scene_id,
  patch: values,
});
const presetKeys = [
  "explode",
  "assemble",
  "focus",
  "orbit",
  "stack",
  "peel",
  "flip",
  "front",
  "camera",
  "restoreCamera",
];
function name(o: Obj) {
  return String(
    o["x-name"] ||
      o.name ||
      o.title ||
      (o.content || o.text || "")
        .replace(/<[^>]*>/g, "")
        .trim()
        .slice(0, 40) ||
      o.id,
  );
}
export function Space(props: ToolProps) {
  const {
    view,
    request: { kind },
  } = props;
  const deck = useMemo(() => new Deck(view.plan), [view.plan]);
  const state = deck.states[view.index].S;
  switch (kind) {
    case "spaceMotion":
      return <Motion {...props} deck={deck} />;
    case "spaceTags":
      return <Tags {...props} state={state} />;
    case "spaceStyle":
      return <Style {...props} />;
    default:
      return <Planes {...props} state={state} layer={kind === "spaceLayers"} />;
  }
}
function Targets({
  rows,
  ids,
  set,
  t,
  ordered = false,
}: {
  rows: Obj[];
  ids: string[];
  set: (a: string[]) => void;
  t: Translate;
  ordered?: boolean;
}) {
  const available = rows.map((r) => r.id);
  const sorted = ordered
    ? [
        ...ids.filter((id) => available.includes(id)),
        ...available.filter((id) => !ids.includes(id)),
      ]
    : available;
  return (
    <div className="library-list space-targets">
      {sorted.map((id, i) => {
        const o = rows.find((r) => r.id === id)!;
        const selected = ids.includes(id);
        return (
          <div key={id} className="panel-line">
            <Check
              label={name(o)}
              value={selected}
              change={(yes) =>
                set(yes ? [...ids, id] : ids.filter((k) => k !== id))
              }
            />
            {selected && ordered && (
              <div className="float">
                <IconButton
                  label={t("up")}
                  disabled={i === 0}
                  onClick={() => set(reorder(ids, i, i - 1))}
                >
                  <ArrowUp />
                </IconButton>
                <IconButton
                  label={t("down")}
                  disabled={i === ids.length - 1}
                  onClick={() => set(reorder(ids, i, i + 1))}
                >
                  <ArrowDown />
                </IconButton>
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
function Motion(props: ToolProps & { deck: Deck }) {
  const { request, deck, doc, t, view } = props;
  const steps: Obj[] = doc.scene.steps;
  const prior = steps[view.index - 1];
  const current = prior?.["x-space"];
  const [replace, edit] = useState(false);
  const [stepID] = useState(() => uid("spatial"));
  const [pick, choose] = useState<Obj>(() => ({
    action: request.extra?.action || "explode",
    axis: "z",
    spacing: 96,
    angleX: 16,
    angleY: -28,
    distance: 1200,
    padding: 56,
    faceOn: false,
    duration: 720,
    ease: "inOutCubic",
    ids: request.ids || [],
  }));
  const position = view.index - (replace ? 1 : 0);
  const state = deck.states[position].S;
  const items = state.order
    .map((id) => state.elements[id])
    .filter((o) => !o["x-master"] && o.type !== "edge");
  const { action } = pick;
  const returning = ["assemble", "restoreCamera"].includes(action);
  const camera = [
    "focus",
    "orbit",
    "front",
    "restoreCamera",
    "camera",
  ].includes(action);
  const saved = steps
    .slice(0, position)
    .reverse()
    .map((s) => s["x-space"])
    .find(
      (q) =>
        q &&
        (action === "assemble"
          ? ["explode", "stack", "peel"].includes(q.action)
          : ["focus", "orbit", "front", "camera"].includes(q.action)),
    );
  const rows = items
    .filter((o) => camera || !o["x-locked"])
    .filter(
      (o) =>
        action !== "flip" ||
        (["shape", "text"].includes(o.type) && !o["x-kind"]),
    );
  const ids = rootSelection(
    state,
    (pick.ids || []).filter((key: string) => rows.some((o) => o.id === key)),
  );
  const opts = {
    ...pick,
    ids,
    axis: action === "flip" && pick.axis === "z" ? "y" : pick.axis,
  } as SpaceOptions;
  let { to, before } = poseFor(state, deck.width, deck.height, opts);
  if (returning && saved) {
    to = saved.before;
    before = saved.to;
  }
  const id = replace ? prior.id : stepID;
  const extra = spatialOps(opts, to, pick.duration, pick.ease, id);
  const actualTargets = Object.keys(to.elements);
  const minimum = action === "flip" || action === "focus" ? 1 : camera ? 0 : 2;
  const invalid =
    returning && !saved
      ? t("noSpaceOrigin")
      : actualTargets.some((id) => !Object.hasOwn(state.elements, id))
        ? t("missingSpatialTarget")
        : !returning && ids.length < minimum
          ? t(minimum === 1 ? "pickOneTarget" : "pickTwoTargets")
          : "";
  const step = {
    ...(replace ? prior : { id, title: t("space_" + action) }),
    ops: replace
      ? [
          ...extra,
          ...prior.ops.filter(
            (o: Obj) => !current.generated?.includes(o.op_id),
          ),
        ]
      : extra,
    "x-space": {
      ...opts,
      generated: extra.map((o) => o.op_id),
      duration: pick.duration,
      ease: pick.ease,
      before,
      to,
    },
  };
  const commands = replace
    ? [
        cfg(request.scene, {
          steps: steps.map((s) => (s.id === id ? step : s)),
        }),
      ]
    : [
        {
          type: "insert_step",
          scene_id: request.scene,
          step,
          after_step_id: prior?.id ?? null,
        },
      ];
  const preview = usePreview(props, commands, request.scene, !invalid);
  const update = (patch: Obj) => choose({ ...pick, ...patch });
  const targetList = !returning && !["front", "camera"].includes(action);
  return (
    <ToolDialog
      tool={props}
      wide
      disabled={!!invalid || preview.pending || !!preview.problem}
      reason={invalid || preview.problem}
      action={replace ? "apply" : "add"}
      apply={() =>
        submit(props, commands, returning ? actualTargets : ids, undefined, id)
      }
    >
      <div className="author-grid">
        <div className="fields">
          {current && (
            <Check
              label={t("replacePreset")}
              value={replace}
              change={(v) => {
                edit(v);
                if (v) choose({ ...current, before: undefined, to: undefined });
              }}
            />
          )}
          <Pick
            label={t("spaceMotion")}
            value={action}
            options={options(t, presetKeys, "space_")}
            change={(next) => update({ action: next })}
          />
          {["stack", "peel", "explode", "flip"].includes(action) && (
            <div className="panel-line">
              <Pick
                label={t("motionAxis")}
                value={opts.axis}
                options={(action === "flip" ? ["x", "y"] : ["x", "y", "z"]).map(
                  (a) => [a, a.toUpperCase()],
                )}
                change={(axis) => update({ axis })}
              />
              {action !== "flip" && (
                <Numeric
                  label={t("planeGap")}
                  value={pick.spacing}
                  change={(spacing) => update({ spacing })}
                />
              )}
            </div>
          )}
          {opts.axis === "z" && ["explode", "stack"].includes(action) && (
            <Check
              label={t("centerSpread")}
              value={!!pick.centered}
              change={(centered) => update({ centered })}
            />
          )}
          {action === "focus" && (
            <>
              <Check
                label={t("faceOn")}
                value={pick.faceOn}
                change={(faceOn) => update({ faceOn })}
              />
              <Numeric
                label={t("spacePadding")}
                min={0}
                value={pick.padding}
                change={(padding) => update({ padding })}
              />
            </>
          )}
          {action === "orbit" && (
            <>
              <div className="pair">
                {["angleX", "angleY"].map((k) => (
                  <Numeric
                    key={k}
                    label={t(k)}
                    value={pick[k]}
                    min={-75}
                    max={75}
                    change={(v) => update({ [k]: v })}
                  />
                ))}
              </div>
              <Numeric
                label={t("orbitDistance")}
                value={pick.distance}
                min={160}
                change={(distance) => update({ distance })}
              />
            </>
          )}
          {action === "camera" && (
            <div className="pair">
              {["x", "y", "tiltX", "tiltY", "roll", "zoom", "perspective"].map(
                (key) => (
                  <Numeric
                    key={key}
                    label={t(key)}
                    value={pick.camera?.[key] ?? state.camera[key]}
                    change={(v) =>
                      update({ camera: { ...pick.camera, [key]: v } })
                    }
                  />
                ),
              )}
            </div>
          )}
          {action === "flip" && (
            <label>
              {t("backContent")}
              <textarea
                value={pick.back ?? state.elements[ids[0]]?.backContent ?? ""}
                onChange={(e) => update({ back: e.target.value })}
              />
            </label>
          )}
          {targetList && (
            <>
              <div className="panel-line">
                <strong>
                  {t("targetObjects")} · {ids.length}
                </strong>
                <div className="float">
                  <button
                    disabled={!rows.some((o) => o["x-plane"])}
                    onClick={() =>
                      update({
                        ids: rows.filter((o) => o["x-plane"]).map((o) => o.id),
                      })
                    }
                  >
                    {t("allPlanes")}
                  </button>
                  <button onClick={() => update({ ids: [] })}>
                    {t("clearSelection")}
                  </button>
                </div>
              </div>
              <Targets
                rows={rows}
                t={t}
                ids={ids}
                set={(ids) => update({ ids })}
                ordered
              />
            </>
          )}
          {returning && saved && (
            <p>
              {t("restoreOrigin")} · {t("space_" + saved.action)}
            </p>
          )}
        </div>
        <div className="fields preview-field" aria-busy={preview.pending}>
          <strong>
            {t("step")} {position + 1}
          </strong>
          <Scrubber
            plan={preview.plan && !invalid ? preview.plan : view.plan}
            index={invalid ? view.index : position + 1}
            t={t}
          />
          <div className="pair">
            <Numeric
              label={t("duration")}
              min={0}
              step={1}
              value={pick.duration}
              change={(duration) => update({ duration })}
            />
            <Pick
              label={t("ease")}
              value={pick.ease}
              options={options(t, [
                "inOutCubic",
                "linear",
                "inOutQuad",
                "outCubic",
                "inCubic",
              ])}
              change={(ease) => update({ ease })}
            />
          </div>
          <p className="hint">
            {t(replace ? "presetReplacesTiming" : "presetInsertsStep")}
          </p>
        </div>
      </div>
    </ToolDialog>
  );
}

function Planes(props: ToolProps & { state: State; layer: boolean }) {
  const { doc, view, state, t, request, layer } = props;
  const key = layer ? "layers" : "planes";
  const available: Obj[] = doc.scene[key] || [];
  const prev =
    available.find((o) => request.ids?.includes(o.id)) || available[0];
  const { width, height } = size(view.plan);
  const blank = () => ({
    id: uid(layer ? "layer" : "plane"),
    title: t(layer ? "layerName" : "planeName") + " " + (available.length + 1),
    ...(layer ? { visible: true } : { pivotX: width / 2, pivotY: height / 2 }),
  });
  const [entry, write] = useState<Obj>(() => prev || blank());
  const [remove, del] = useState(false);
  const base = doc.scene.base.elements as Obj[];
  const elems = layer ? definitions(doc.scene) : base;
  const candidates = elems.filter(
    (o) =>
      !state.elements[o.id]?.["x-locked"] &&
      (layer ||
        (o.type !== "edge" &&
          !o.containerId &&
          (!o.parentId || available.some((p) => p.id === o.parentId)))),
  );
  const assigned = (id: string) =>
    candidates
      .filter((o) =>
        layer ? o.layerId === id : (o.planeId ?? o.parentId) === id,
      )
      .map((o) => o.id);
  const [ids, set] = useState<string[]>(() => [
    ...new Set([
      ...assigned(entry.id),
      ...(request.ids || []).filter((id) =>
        candidates.some((o) => o.id === id),
      ),
    ]),
  ]);
  const old = available.find((o) => o.id === entry.id);
  const before = assigned(entry.id);
  const after = remove ? [] : ids;
  const moved = after.filter((id) => !before.includes(id));
  const detached = before.filter((id) => !after.includes(id));
  const commands: Obj[] = [];
  const scene_id = request.scene;
  if (!remove && !old) {
    commands.push({
      type: "upsert_scene_item",
      scene_id,
      collection: key,
      record: entry,
    });
  }
  if (layer) {
    for (const id of moved)
      commands.push(patch(scene_id, id, { layerId: entry.id }));
    for (const id of detached)
      commands.push({ ...patch(scene_id, id, {}), unset: ["layerId"] });
  } else {
    if (moved.length)
      commands.push({
        type: "assign_plane",
        scene_id,
        element_ids: moved,
        plane_id: entry.id,
      });
    if (detached.length)
      commands.push({ type: "assign_plane", scene_id, element_ids: detached });
  }
  if (remove)
    commands.push({
      type: "delete_scene_item",
      scene_id,
      collection: key,
      id: entry.id,
    });
  else if (old)
    commands.push({
      type: "upsert_scene_item",
      scene_id,
      collection: key,
      record: entry,
    });
  function show(id: string) {
    const o = available.find((o) => o.id === id) ?? blank();
    write(o);
    del(false);
    set([
      ...new Set([
        ...assigned(o.id),
        ...(!id
          ? (request.ids || []).filter((id) =>
              candidates.some((c) => c.id === id),
            )
          : []),
      ]),
    ]);
  }
  const update = (v: Obj) => write({ ...entry, ...v });
  return (
    <Review
      tool={props}
      commands={commands}
      onlyCurrent
      disabled={!entry.title?.trim() && !remove}
      select={remove ? [] : layer ? ids : [entry.id]}
      action={remove ? "delete" : "apply"}
      detail={
        <>
          {remove ? (
            <p className="problem">{t("dropLayerHelp")}</p>
          ) : (
            <>
              <strong>
                {t("targetObjects")} · {ids.length}
              </strong>
              <Targets rows={candidates} ids={ids} t={t} set={set} />
              <p className="hint">{t(layer ? "layerHelp" : "planeHelp")}</p>
            </>
          )}
        </>
      }
    >
      <div className="panel-line">
        <Pick
          label={t(key === "layers" ? "layerName" : "planeName")}
          options={[
            ...items(available),
            ["", t(layer ? "addLayer" : "addPlane")],
          ]}
          value={old?.id || ""}
          change={show}
        />
        <div className="float">
          <IconButton
            label={t("delete")}
            disabled={!old}
            active={remove}
            onClick={() => del(!remove)}
          >
            <Trash2 />
          </IconButton>
        </div>
      </div>
      {!remove && (
        <>
          <Field
            label={t("name")}
            value={entry.title || ""}
            change={(title) => update({ title })}
          />
          <Check
            label={t("initiallyVisible")}
            value={entry.visible !== false}
            change={(visible) => update({ visible })}
          />
          {!layer && (
            <>
              <div className="panel-line">
                <strong>{t("spatial")}</strong>
                <div className="float">
                  <IconButton
                    label={t("resetPose")}
                    onClick={() =>
                      update({
                        x: 0,
                        y: 0,
                        z: 0,
                        pivotX: width / 2,
                        pivotY: height / 2,
                        rotateX: 0,
                        rotateY: 0,
                        rotateZ: 0,
                        scale: 1,
                        opacity: 1,
                      })
                    }
                  >
                    <RotateCcw />
                  </IconButton>
                </div>
              </div>
              <div className="pair">
                {[
                  "x",
                  "y",
                  "z",
                  "scale",
                  "rotateX",
                  "rotateY",
                  "rotateZ",
                  "opacity",
                  "pivotX",
                  "pivotY",
                ].map((k) => (
                  <Numeric
                    key={k}
                    label={t(k)}
                    value={
                      entry[k] ?? (["scale", "opacity"].includes(k) ? 1 : 0)
                    }
                    change={(n) => update({ [k]: n })}
                  />
                ))}
              </div>
            </>
          )}
        </>
      )}
    </Review>
  );
}
function Style(props: ToolProps) {
  const { request, t, doc } = props;
  const [value, set] = useState<Obj>(doc.scene.spatial || {});
  return (
    <Review
      tool={props}
      onlyCurrent
      commands={[cfg(request.scene, { spatial: value })]}
    >
      {["depthOfField", "shadows", "parallax", "transparency"].map((k) => (
        <Check
          key={k}
          label={t("space_" + k)}
          value={value[k] ?? ["shadows", "transparency"].includes(k)}
          change={(v) => set({ ...value, [k]: v })}
        />
      ))}
      {value.depthOfField && (
        <Numeric
          label={t("focusZ")}
          value={value.focusZ ?? 0}
          change={(focusZ) => set({ ...value, focusZ })}
        />
      )}
      <label>
        {t("spatialSummary")}
        <textarea
          value={value.description || ""}
          onChange={(e) => set({ ...value, description: e.target.value })}
        />
      </label>
      <p className="hint">{t("spatialSummaryHint")}</p>
    </Review>
  );
}
function Tags(props: ToolProps & { state: State }) {
  const { request, doc, t, state } = props;
  const rows = definitions(doc.scene).filter(
    (o) => state.elements[o.id] && !o.locked && o.type !== "group",
  );
  const [id, set] = useState(
    rows.find((o) => request.ids?.includes(o.id))?.id ?? rows[0]?.id ?? "",
  );
  const item = rows.find((o) => o.id === id);
  if (!item)
    return (
      <ToolDialog tool={props} disabled apply={() => {}}>
        {t("needSelection")}
      </ToolDialog>
    );
  return <TagEdit {...props} key={id} rows={rows} item={item} choose={set} />;
}
function TagEdit(
  props: ToolProps & { item: Obj; rows: Obj[]; choose: (k: string) => void },
) {
  const { t, request, rows, item, choose } = props;
  const [values, write] = useState<Obj>({
    anchor: item.anchor,
    semanticZoom: item.semanticZoom,
    slice: item.slice,
    billboard: item.billboard,
    screenFixed: item.screenFixed,
  });
  const patchVals = (p: Obj) => write({ ...values, ...p });
  const setAnchor = (p: Obj) =>
    patchVals({ anchor: { ...values.anchor, ...p } });
  const setZoom = (p: Obj) =>
    patchVals({ semanticZoom: { ...values.semanticZoom, ...p } });
  const z = values.semanticZoom,
    a = values.anchor;
  const edge = item.type === "edge";
  const anchors = rows.filter((o) => o.id !== item.id && o.type !== "edge");
  const cmds: Obj[] = [
    { ...patch(request.scene, item.id, {}), unset: Object.keys(values) },
  ];
  if (Object.values(values).some((v) => v !== undefined))
    cmds.push(patch(request.scene, item.id, values));
  const uv = (value: Obj, key: string, set: (v: Obj) => void) => (
    <div className="pair">
      {["u", "v"].map((k) => (
        <Numeric
          key={k}
          label={key + " " + (k === "u" ? "X" : "Y")}
          value={value?.[k] ?? 0.5}
          min={0}
          max={1}
          step={0.05}
          change={(v) => set({ ...value, [k]: v })}
        />
      ))}
    </div>
  );
  return (
    <Review tool={props} onlyCurrent commands={cmds} select={[item.id]}>
      <Pick
        label={t("targetObjects")}
        value={item.id}
        change={choose}
        options={items(rows, name)}
      />
      {!edge && (
        <>
          <Check
            label={t("billboard")}
            value={values.billboard}
            change={(billboard) => patchVals({ billboard })}
          />
          {!a && (
            <Check
              label={t("screenFixed")}
              value={values.screenFixed}
              change={(screenFixed) => patchVals({ screenFixed })}
            />
          )}
          <Check
            label={t("slice")}
            value={values.slice}
            change={(slice) => patchVals({ slice })}
          />
          <Pick
            label={t("anchorTarget")}
            value={a?.targetId || ""}
            change={(targetId) =>
              patchVals({
                screenFixed: targetId ? undefined : values.screenFixed,
                anchor: targetId
                  ? { ...a, targetId, dy: a?.dy ?? -55 }
                  : undefined,
              })
            }
            options={[["", t("noAnchor")], ...items(anchors, name)]}
          />
          {a && (
            <>
              {uv(a, t("anchorRatio"), setAnchor)}
              <div className="pair">
                {["dx", "dy"].map((k) => (
                  <Numeric
                    key={k}
                    label={t("offset" + k)}
                    value={a[k] ?? 0}
                    change={(n) => setAnchor({ [k]: n })}
                  />
                ))}
              </div>
              <Check
                label={t("fixedLabel")}
                value={a.fixed}
                change={(fixed) => setAnchor({ fixed })}
              />
            </>
          )}
        </>
      )}
      {edge && (
        <>
          <Check
            label={t("edgeAnchors")}
            value={!!a}
            change={(v) =>
              patchVals({
                anchor: v
                  ? { from: { u: 1, v: 0.5 }, to: { u: 0, v: 0.5 } }
                  : undefined,
              })
            }
          />
          {a && (
            <div className="pair">
              <Check
                label={t("edgeArrow")}
                value={a.arrow !== false}
                change={(arrow) => setAnchor({ arrow })}
              />
              <Check
                label={t("edgeBehind")}
                value={a.behind}
                change={(behind) => setAnchor({ behind })}
              />
            </div>
          )}
          {a &&
            ["from", "to"].map((k) => (
              <div key={k}>
                {uv(a[k], t("anchor_" + k), (point) =>
                  setAnchor({ [k]: point }),
                )}
              </div>
            ))}
        </>
      )}
      {a && (
        <Pick
          label={t("hiddenAnchor")}
          options={[
            ["hide", t("hide")],
            ["boundary", t("toEdge")],
          ]}
          value={a.hidden || "hide"}
          change={(hidden) => setAnchor({ hidden })}
        />
      )}
      {!edge &&
        ![
          "image",
          "equation",
          "markdown",
          "table",
          "chart",
          "figure",
          "svg",
          "code",
          "citation",
          "reference",
        ].includes(item.type) && (
          <>
            <Check
              label={t("semanticZoom")}
              value={!!z}
              change={(v) =>
                patchVals({
                  semanticZoom: v
                    ? { labelAt: 90, detailAt: 220, hysteresis: 5 }
                    : undefined,
                })
              }
            />
            {z && (
              <>
                <p className="hint">{t("semanticHint")}</p>
                <div className="panel-line">
                  {["labelAt", "detailAt", "hysteresis"].map((k) => (
                    <Numeric
                      label={t(k)}
                      key={k}
                      min={0}
                      value={z[k]}
                      change={(v) => setZoom({ [k]: v })}
                    />
                  ))}
                </div>
                {["overview", "label", "detail"].map((k) => (
                  <div key={k} className="panel-line">
                    <Field
                      label={t("level_" + k)}
                      disabled={z[k] === false}
                      value={z[k] || ""}
                      placeholder={t("useOriginal")}
                      change={(v) => setZoom({ [k]: v || undefined })}
                    />
                    <Check
                      label={t("hide")}
                      value={z[k] === false}
                      change={(v) => setZoom({ [k]: v ? false : undefined })}
                    />
                  </div>
                ))}
              </>
            )}
          </>
        )}
    </Review>
  );
}

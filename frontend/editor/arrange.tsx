import { useLayoutEffect, useState } from "react";
import { ArrowDown, ArrowUp } from "lucide-react";
import { Deck, type Obj, type State, emptyFrame, size } from "../engine/plan";
import { geometry, localDelta, type Box } from "../engine/project";
import { ensureFonts } from "../engine/media";
import { IconButton } from "./toolbar";
import { createOrEdit, uid, patch, reorder, type ToolProps } from "./authoring";
import { Pick, Numeric, options, items } from "./controls";
import { Review } from "./design";
import { Check } from "./dataset";

export const arrangeTools = ["alignObjects", "frameOrder", "layoutBox"];
function extent(boxes: Box[]): Box {
  const x = Math.min(...boxes.map((b) => b[0])),
    y = Math.min(...boxes.map((b) => b[1]));
  return [
    x,
    y,
    Math.max(...boxes.map((b) => b[0] + b[2])) - x,
    Math.max(...boxes.map((b) => b[1] + b[3])) - y,
  ];
}

export function descendants(s: State, id: string) {
  return s.order.filter((child) => {
    for (
      let parent = s.elements[child]?.parentId;
      parent;
      parent = s.elements[parent]?.parentId
    )
      if (parent === id) return true;
    return false;
  });
}
export function Arrange(props: ToolProps) {
  if (props.request.kind === "layoutBox") return <Container {...props} />;
  if (props.request.kind === "frameOrder") return <Order {...props} />;
  return <Align {...props} />;
}
function Order(props: ToolProps) {
  const { doc, t, request } = props;
  const [mode, change] = useState("moveFront");
  const base: Obj[] = doc.scene.base.elements;
  const state = props.view.plan.base;
  const ids = new Set(
    request.ids?.flatMap((id) => [id, ...descendants(state, id)]),
  );
  const selected = (id: string) =>
    ids.has(id) && !state.elements[id]?.["x-locked"];
  const order = base.map((o) => o.id);
  const valid = order.some(selected);
  if (mode === "moveFront" || mode === "moveBack")
    order.sort(
      (a, b) => (+selected(a) - +selected(b)) * (mode === "moveFront" ? 1 : -1),
    );
  else {
    const sign = mode === "moveUpOne" ? 1 : -1;
    for (
      let i = sign === 1 ? order.length - 2 : 1;
      i >= 0 && i < order.length;
      i -= sign
    ) {
      if (selected(order[i]) && order[i + sign] && !selected(order[i + sign]))
        [order[i], order[i + sign]] = [order[i + sign], order[i]];
    }
  }
  return (
    <Review
      tool={props}
      commands={[
        {
          type: "reorder_elements",
          scene_id: request.scene,
          element_ids: order,
        },
      ]}
      disabled={!valid}
      onlyCurrent
      detail={<p className="hint">{t("baseOrder")}</p>}
    >
      <Pick
        label={t("frameOrder")}
        options={options(t, [
          "moveFront",
          "moveUpOne",
          "moveDownOne",
          "moveBack",
        ])}
        value={mode}
        change={change}
      />
      {!valid && <p>{t("needSelection")}</p>}
      <div className="fields slide-checks">
        {order
          .slice()
          .reverse()
          .map((id) => {
            const o = state.elements[id];
            return (
              <span
                key={id}
                style={{ color: selected(id) ? "var(--accent)" : undefined }}
              >
                {o?.["x-name"] || o?.["x-slotId"] || id}
              </span>
            );
          })}
      </div>
    </Review>
  );
}

function Align(props: ToolProps) {
  const { view, t, request } = props;
  const deck = new Deck(view.plan);
  const s = deck.states[view.index].S,
    { width, height } = deck;
  const selected = (request.ids || [])
    .map((id) => s.elements[id])
    .filter(
      (o) =>
        o &&
        o.type !== "edge" &&
        !o["x-master"] &&
        !o["x-locked"] &&
        !o["x-plane"],
    );
  const [toPage, to] = useState(selected.length === 1);
  const [mode, change] = useState("snapLeft");
  const [operation] = useState(() => uid("align"));
  const horizontal = ["snapLeft", "snapRight", "centerX", "spreadX"].includes(
      mode,
    ),
    axis = horizontal ? 0 : 1;
  const spread = mode.startsWith("spread");
  const blocked = selected.some(
    (o) => o["x-containerId"] && (!view.index || view.scope === "global"),
  );
  const g = geometry(
    emptyFrame({
      ...s,
      camera: { ...s.camera, x: width / 2, y: height / 2, zoom: 1 },
    }),
    width,
    height,
    true,
  );
  const elements = selected
    .map((o) => {
      const id = o.id;
      const children =
        o.type === "group"
          ? descendants(s, id).filter(
              (k) => s.elements[k].type !== "group" && g.has(k),
            )
          : [];
      const b = children.length
        ? extent(children.map((k) => g.get(k)!.box))
        : g.get(id)!.box;
      return { o, b };
    })
    .sort((a, b) => a.b[axis] - b.b[axis]);
  const target =
    toPage || !elements.length
      ? [0, 0, width, height]
      : extent(elements.map((e) => e.b));
  const gap =
    (target[axis + 2] - elements.reduce((sum, e) => sum + e.b[axis + 2], 0)) /
    Math.max(1, elements.length - 1);
  let cursor = target[axis];
  const fraction = mode.startsWith("center")
    ? 0.5
    : ["snapRight", "snapBottom"].includes(mode)
      ? 1
      : 0;
  const commands: Obj[] = elements.map(({ o, b }, i) => {
    const offset =
      (spread
        ? cursor
        : target[axis] + (target[axis + 2] - b[axis + 2]) * fraction) - b[axis];
    cursor += gap + b[axis + 2];
    const [dx, dy] = localDelta(
      horizontal ? offset : 0,
      horizontal ? 0 : offset,
      o,
      g,
      1,
    );
    const command: Obj = createOrEdit(
      props,
      { id: o.id, x: o.x + dx, y: o.y + dy },
      true,
    );
    if (command.op) command.op.op_id = operation + "_" + i;
    return command;
  });
  const disabled =
    !selected.length || blocked || (spread && elements.length < 3);
  return (
    <Review
      tool={props}
      commands={commands}
      onlyCurrent
      disabled={disabled}
      reason={
        blocked ? t("inContainer") : !selected.length ? t("needSelection") : ""
      }
      detail={<p className="hint">{t("alignHint")}</p>}
    >
      <Pick
        label={t("alignObjects")}
        value={mode}
        change={change}
        options={options(t, [
          "snapLeft",
          "centerX",
          "snapRight",
          "snapTop",
          "centerY",
          "snapBottom",
          "spreadX",
          "spreadY",
        ])}
      />
      <Check value={toPage} change={to} label={t("alignToPage")} />
      {selected.length < (request.ids?.length || 0) && (
        <p className="hint">{t("lockedObjects")}</p>
      )}
    </Review>
  );
}

// Snapshot natural content extents on the authoring surface once, after fonts
// have loaded. The serialized hint keeps the same arrangement on other hosts.
function measure(o: Obj) {
  const node = Array.from(
    document.querySelectorAll<HTMLElement>(".paper .atom"),
  ).find((node) => node.dataset.id === o.id);
  const image = node?.querySelector("img");
  if (image?.naturalWidth)
    return {
      naturalWidth: image.naturalWidth,
      naturalHeight: image.naturalHeight,
    };
  if (!node) return {};
  const copy = node.cloneNode(true) as HTMLElement;
  Object.assign(copy.style, {
    position: "fixed",
    visibility: "hidden",
    transform: "none",
    width: "max-content",
    height: "max-content",
    maxWidth: "none",
    overflow: "visible",
    zIndex: -1,
  });
  node.parentElement!.append(copy);
  const naturalWidth = copy.offsetWidth;
  copy.style.width = o.w + "px";
  const naturalHeight = copy.offsetHeight;
  copy.remove();
  return {
    naturalWidth: naturalWidth || o.w,
    naturalHeight: naturalHeight || o.h,
  };
}
export const containerCommand = (scene_id: string, record: Obj) => ({
  type: "upsert_scene_item",
  scene_id,
  collection: "containers",
  record,
});

function Container(props: ToolProps) {
  const { request, doc, t, view } = props,
    { width, height } = size(view.plan);
  const base = view.plan.base.elements;
  const selected = (request.ids || [])
    .map((id) => base[id])
    .filter(
      (o) => o && o.type !== "edge" && o.type !== "group" && !o["x-locked"],
    );
  const original: Obj | undefined = doc.scene.containers?.find((c: Obj) =>
    c.children.includes(selected[0]?.id),
  );
  const [model, set] = useState<Obj>(() => {
    if (original) return original;
    const ids = selected.map((o) => o.id);
    const items = selected.map((o) => [o.x, o.y, o.w, o.h] as Box);
    const [x, y, w, h] = items.length
      ? extent(items)
      : [60, 60, width - 120, height - 120];
    return {
      id: uid("container"),
      mode: "row",
      children: ids,
      x,
      y,
      w,
      h,
      gap: 12,
      padding: 0,
      columns: Math.min(3, Math.max(1, ids.length)),
      align: "center",
      justify: "start",
    };
  });
  const ids: string[] = model.children;
  const [id, choose] = useState<string>(selected[0]?.id || ids[0] || "");
  const [dissolve, release] = useState(false);
  const [removed, remove] = useState<string[]>([]);
  const [opts, configure] = useState<Record<string, Obj>>(() =>
    Object.fromEntries(ids.map((k) => [k, base[k]?.["x-layout"] || {}])),
  );
  const [natural, measurements] = useState<Record<string, Obj>>({});
  const [unlock, approve] = useState(false);
  const locked = ids.some((k) => base[k]?.meta?.lockedLayout);
  const problem = view.index
    ? "selectBase"
    : !selected.length
      ? "needSelection"
      : !original && selected.some((o) => o["x-containerId"])
        ? "LAYOUT_CONFLICT"
        : undefined;
  const grid = model.mode === "grid";
  const option = opts[id] || {};
  const setField = (key: string, v: any) => set({ ...model, [key]: v });
  const setItem = (key: string, v: any) =>
    configure({ ...opts, [id]: { ...option, [key]: v } });
  useLayoutEffect(() => {
    let live = true;
    ensureFonts(view.plan.document.meta)
      .then(() => document.fonts.ready)
      .then(() => {
        if (live)
          measurements(
            Object.fromEntries(
              ids.filter((k) => base[k]).map((k) => [k, measure(base[k])]),
            ),
          );
      });
    return () => {
      live = false;
    };
  }, [view.plan]);
  const commands: Obj[] = [];
  if (!dissolve && ids.length) {
    commands.push(containerCommand(request.scene, model));
    for (const k of ids) {
      if (!base[k]) continue;
      const next = { ...opts[k] };
      if (next.w === "fit" || next.h === "fit") Object.assign(next, natural[k]);
      if (!grid) {
        delete next.rowSpan;
        delete next.colSpan;
        delete next.row;
        delete next.column;
      }
      // Replace layout options instead of retaining obsolete grid constraints.
      if (base[k]["x-layout"])
        commands.push({ ...patch(request.scene, k, {}), unset: ["layout"] });
      commands.push(
        patch(request.scene, k, {
          layout: next,
          ...(unlock ? { meta: { lockedLayout: false } } : {}),
        }),
      );
    }
  } else if (original)
    commands.push({
      type: "delete_scene_item",
      scene_id: request.scene,
      collection: "containers",
      id: model.id,
    });
  for (const k of [...removed, ...(dissolve ? ids : [])]) {
    if (!base[k]) continue;
    const { x, y, w, h } = base[k];
    commands.push({
      ...patch(request.scene, k, { x, y, w, h }),
      unset: ["layout", "containerId"],
    });
  }
  const alignOptions: [string, string][] = [
    ["start", t("boxStart")],
    ["center", t("boxCenter")],
    ["end", t("boxEnd")],
  ];
  const sizing: [string, string][] = [
    ["fill", t("boxFill")],
    ["fixed", t("boxFixed")],
    ["fit", t("boxFit")],
  ];
  function field(title: string, key: string, min?: number, def = 0) {
    return (
      <Numeric
        label={t(title)}
        value={model[key] ?? def}
        min={min}
        change={(v) => setField(key, v)}
      />
    );
  }
  const index = ids.indexOf(id);
  function detach() {
    const kept = ids.filter((k) => k !== id);
    if (kept.length === 0) {
      release(true);
      return;
    }
    setField("children", kept);
    remove([...removed, id]);
    choose(kept[0]);
  }
  return (
    <Review
      tool={props}
      commands={commands}
      onlyCurrent
      disabled={!!problem}
      reason={problem ? t(problem) : ""}
      select={dissolve ? undefined : ids.filter((k) => !!base[k])}
      detail={
        <>
          <p className="hint">
            {t(dissolve || removed.length ? "boxWillDetach" : "reorderHint")}
          </p>
          {locked && !dissolve && (
            <Check label={t("boxAttach")} value={unlock} change={approve} />
          )}
          {original && (
            <Check value={dissolve} change={release} label={t("boxDissolve")} />
          )}
        </>
      }
    >
      {!problem && !dissolve && (
        <>
          <Pick
            label={t("chooseLayoutMode")}
            value={model.mode}
            options={[
              ["row", t("boxRow")],
              ["column", t("boxColumn")],
              ["grid", t("boxGrid")],
            ]}
            change={(v) => setField("mode", v)}
          />
          <div className="pair">
            {field("X", "x")}
            {field("Y", "y")}
            {field("width", "w", 1)}
            {field("height", "h", 1)}
            {field("boxPadding", "padding", 0)}
            {field("boxGap", "gap", 0)}
            {grid && field("boxCols", "columns", 1, 1)}
            {grid && field("boxRows", "rows", 0)}
            <Pick
              label={t("boxAlign")}
              value={model.align || "start"}
              change={(v) => setField("align", v)}
              options={alignOptions}
            />
            {!grid && (
              <Pick
                label={t("boxJustify")}
                value={model.justify || "start"}
                change={(v) => setField("justify", v)}
                options={[...alignOptions, ["between", t("boxBetween")]]}
              />
            )}
          </div>
          {!grid && (
            <Check
              value={model.wrap}
              change={(v) => setField("wrap", v)}
              label={t("boxWrap")}
            />
          )}
          <div className="pair">
            {field("boxMinW", "minWidth", 0)}
            {field("boxMinH", "minHeight", 0)}
          </div>
          <button
            onClick={() =>
              set({
                ...model,
                x: 60,
                y: 60,
                w: Math.max(1, width - 120),
                h: Math.max(1, height - 120),
              })
            }
          >
            {t("fitBox")}
          </button>
          <strong>{t("boxSizing")}</strong>
          <div className="panel-line">
            <Pick
              label={t("boxChoose")}
              value={id}
              change={choose}
              options={items(
                ids.map((k) => ({
                  id: k,
                  title: base[k]?.["x-name"] || base[k]?.["x-slotId"] || k,
                })),
              )}
            />
            <IconButton
              label={t("dir.up")}
              disabled={index < 1}
              onClick={() =>
                setField("children", reorder(ids, index, index - 1))
              }
            >
              <ArrowUp />
            </IconButton>
            <IconButton
              label={t("dir.down")}
              disabled={index >= ids.length - 1}
              onClick={() =>
                setField("children", reorder(ids, index, index + 1))
              }
            >
              <ArrowDown />
            </IconButton>
          </div>
          {base[id] && (
            <div className="pair">
              <Pick
                label={t("width")}
                value={option.w || "fill"}
                change={(v) => setItem("w", v)}
                options={sizing}
              />
              <Pick
                label={t("height")}
                value={option.h || "fill"}
                change={(v) => setItem("h", v)}
                options={sizing}
              />
              {grid && (
                <>
                  <Numeric
                    label={t("spanColumns")}
                    value={option.colSpan || 1}
                    min={1}
                    change={(v) => setItem("colSpan", v)}
                  />
                  <Numeric
                    label={t("spanRows")}
                    value={option.rowSpan || 1}
                    min={1}
                    change={(v) => setItem("rowSpan", v)}
                  />
                </>
              )}
            </div>
          )}
          {original && base[id] && (
            <button onClick={detach}>{t("boxRelease")}</button>
          )}
        </>
      )}
    </Review>
  );
}

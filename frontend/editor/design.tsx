import { useState, type ReactNode } from "react";
import { ArrowDown, ArrowUp, Plus, RotateCcw, Trash2 } from "lucide-react";
import { send } from "../bridge";
import { Deck, type Obj, size } from "../engine/plan";
import {
  type ToolProps,
  record,
  definitions,
  patch,
  submit,
  reorder,
  uid,
  importImage,
} from "./authoring";
import { Check } from "./dataset";
import { Card } from "./recovery";
import { IconButton } from "./toolbar";
import { ToolDialog, usePreview, message } from "./toolDialog";
import {
  Pick,
  Field,
  Numeric,
  FontSizeField,
  items,
  options,
} from "./controls";

export const designTools = [
  "masters",
  "themeEditor",
  "styleOrigin",
  "pageSize",
  "batchLayout",
  "savedLayout",
  "editRoutes",
  "changeTransition",
];
const roles = [
  "Title",
  "Heading",
  "Body",
  "Caption",
  "Citation",
  "Emphasis",
  "Code",
  "Equation",
];
const current = (p: ToolProps) =>
  p.doc.slides.find((o: Obj) => o.id === p.view.navigator!.current);
export const updateSlide = (id: string, data: Obj, unset: string[] = []) => ({
  type: "update_slide",
  slide_id: id,
  patch: data,
  unset,
});
const find = (arr: Obj[] | undefined, id: string): Obj =>
  arr?.find((o) => o.id === id) || {};
function slideList(p: ToolProps) {
  return p.view
    .navigator!.sections.flatMap((s) => s.pages ?? [])
    .map((page) => ({
      ...page,
      scene: find(p.doc.slides, page.id).sceneId,
      label: page.number + " · " + (page.title || page.id),
    }));
}
export function Design(props: ToolProps) {
  switch (props.request.kind) {
    case "pageSize":
      return <Size {...props} />;
    case "themeEditor":
      return <ThemeEditor {...props} />;
    case "masters":
      return <Masters {...props} />;
    case "styleOrigin":
      return <Origin {...props} />;
    case "savedLayout":
      return <SavedLayout {...props} />;
    case "batchLayout":
      return <Batch {...props} />;
    case "changeTransition":
      return <Batch {...props} motion />;
    case "editRoutes":
      return <Routes {...props} />;
  }
  return null;
}

export function Review({
  tool,
  commands,
  children,
  detail,
  disabled,
  reason,
  onlyCurrent = false,
  select,
  scene,
  action,
}: {
  tool: ToolProps;
  commands: Obj[];
  children: ReactNode;
  detail?: ReactNode;
  disabled?: boolean;
  reason?: string;
  onlyCurrent?: boolean;
  select?: string[];
  scene?: string;
  action?: string;
}) {
  const { t, view } = tool;
  const [page, setPage] = useState(scene ?? tool.request.scene);
  const preview = usePreview(tool, commands, scene ?? page, !disabled);
  const plan = preview.plan ?? view.plan,
    index =
      page === tool.request.scene ? Math.min(plan.steps.length, view.index) : 0;
  const list = slideList(tool);
  return (
    <ToolDialog
      tool={tool}
      wide
      disabled={
        disabled || preview.pending || !!preview.problem || !commands.length
      }
      action={action}
      reason={reason || preview.problem}
      apply={() => submit(tool, commands, select)}
    >
      <div className="author-grid">
        <div className="fields">{children}</div>
        <div className="fields preview-field">
          {!onlyCurrent && list.length > 1 ? (
            <Pick
              label={t("masterPreview")}
              value={page}
              change={setPage}
              options={list.map((p) => [p.scene, p.label])}
            />
          ) : (
            <strong>{t("masterPreview")}</strong>
          )}
          <div aria-busy={preview.pending}>
            <Card plan={plan} index={index} />
          </div>
          {detail}
        </div>
      </div>
    </ToolDialog>
  );
}

function Size(props: ToolProps) {
  const { t, view } = props;
  const [{ width, height }, dimensions] = useState(size(view.plan));
  const [mode, fit] = useState("fit");
  const sizes = [
    [1280, 720],
    [960, 720],
    [720, 1280],
    [720, 960],
    [1920, 1080],
  ];
  const value = sizes.findIndex((s) => s[0] === width && s[1] === height);
  return (
    <Review
      tool={props}
      commands={[{ type: "resize", width, height, mode }]}
      disabled={
        !(width > 0 && height > 0 && width <= 100000 && height <= 100000)
      }
      detail={<p className="hint">{t("resizeHint")}</p>}
    >
      <Pick
        label={t("pageSize")}
        options={[
          ...sizes.map(
            ([w, h], i) =>
              [
                String(i),
                [
                  i === 1 ? "4:3" : i === 2 ? "9:16" : i === 3 ? "3:4" : "16:9",
                  w + " × " + h,
                  t(w > h ? "formatLandscape" : "formatPortrait"),
                ].join(" · "),
              ] as [string, string],
          ),
          ["-1", t("formatCustom")],
        ]}
        value={String(value)}
        change={(i) => {
          if (+i >= 0)
            dimensions({ width: sizes[+i][0], height: sizes[+i][1] });
        }}
      />
      <div className="pair">
        <Numeric
          label={t("width")}
          value={width}
          min={1}
          max={100000}
          change={(w) => dimensions({ width: w, height })}
        />
        <Numeric
          label={t("height")}
          value={height}
          min={1}
          max={100000}
          change={(h) => dimensions({ width, height: h })}
        />
      </div>
      <button onClick={() => dimensions({ height: width, width: height })}>
        {t("turnPage")}
      </button>
      {["fit", "reflow"].map((id) => (
        <label key={id} className="check">
          <input
            type="radio"
            name="resize"
            value={id}
            checked={mode === id}
            onChange={() => fit(id)}
          />
          {t(id === "fit" ? "resizeFit" : "resizeFlow")}
        </label>
      ))}
    </Review>
  );
}
const fonts = (doc: Obj) =>
  Array.from(
    new Set<string>([
      ...(doc.assets || []).map((o: Obj) => o.family).filter(Boolean),
      ...(doc.fonts ?? []),
    ]),
  );
function RoleStyle({
  tool,
  value,
  change,
}: {
  tool: ToolProps;
  value: Obj;
  change: (o: Obj) => void;
}) {
  const { t, doc } = tool;
  const [role, choose] = useState("*");
  const styles = value.styles || {},
    attrs = styles[role] || {};
  function set(k: string, v: any) {
    const next = { ...attrs, [k]: v };
    if (v === "" || v === undefined) delete next[k];
    change({ ...value, styles: { ...styles, [role]: next } });
  }
  return (
    <>
      <Pick
        label={t("roleName")}
        value={role}
        change={choose}
        options={[["*", t("role.All")], ...options(t, roles, "role.")]}
      />
      <Field
        label={t("fontFamily")}
        value={attrs.fontFamily}
        list={fonts(doc)}
        placeholder={t("pickFont")}
        change={(s) => set("fontFamily", s)}
      />
      <div className="pair">
        <FontSizeField
          preference={tool.view.prefs.fontUnit}
          label={t("fontSize")}
          value={attrs.fontSize}
          placeholder={t("inheritValue")}
          change={(n) => set("fontSize", n)}
        />
        <Numeric
          label={t("fontWeight")}
          min={100}
          max={1000}
          step={50}
          value={attrs.fontWeight}
          placeholder={t("inheritValue")}
          change={(n) => set("fontWeight", n)}
        />
        <Numeric
          label={t("lineHeight")}
          min={0.2}
          step={0.1}
          value={attrs.lineHeight}
          placeholder={t("inheritValue")}
          change={(n) => set("lineHeight", n)}
        />
        <div className="panel-line">
          <Field
            label={t("fontColor")}
            type="color"
            value={attrs.color}
            change={(v) => set("color", v)}
          />
          <IconButton
            label={t("revertSetting")}
            disabled={!attrs.color}
            onClick={() => set("color", undefined)}
          >
            <RotateCcw />
          </IconButton>
        </div>
      </div>
    </>
  );
}
function ThemeEditor(props: ToolProps) {
  const { doc, t } = props;
  const [theme, change] = useState<Obj>(() =>
    find(doc.themes, doc.meta.themeId).id
      ? find(doc.themes, doc.meta.themeId)
      : doc.themeFallback,
  );
  const commands = [
    record("themes", theme),
    { type: "set_meta", patch: { themeId: theme.id } },
  ];
  const palette: string[] = theme.chartColors ?? doc.themeFallback.chartColors;
  function accent(color: string) {
    const styles = { ...theme.styles };
    for (const key of ["Heading", "Emphasis"])
      styles[key] = { ...styles[key], color };
    change({
      ...theme,
      accent: color,
      styles,
      chartColors: [color, ...palette.slice(1)],
    });
  }
  return (
    <Review
      tool={props}
      commands={commands}
      detail={<p className="hint">{t("themeHint")}</p>}
    >
      <Pick
        label={t("documentTheme")}
        options={items(doc.themesAll, (o) => t(o.title || o.id))}
        value={theme.id}
        change={(id) => change(find(doc.themesAll, id))}
      />
      <div className="pair">
        <Field
          type="color"
          label={t("background")}
          value={theme.background || "#ffffff"}
          change={(v) => change({ ...theme, background: v })}
        />
        <Field
          type="color"
          label={t("accentColor")}
          value={theme.accent}
          change={accent}
        />
      </div>
      <RoleStyle tool={props} value={theme} change={change} />
      <div className="pair">
        <Numeric
          label={t("themeSpacing")}
          value={theme.spacing}
          min={0}
          change={(v) => change({ ...theme, spacing: v })}
        />
        <Numeric
          label={t("themeRadius")}
          value={theme.radius}
          min={0}
          change={(v) => change({ ...theme, radius: v })}
        />
      </div>
      <label>
        {t("chartPalette")}
        <span className="panel-line">
          {palette.map((v, i) => (
            <input
              key={i}
              type="color"
              aria-label={t("chartPalette") + " " + (i + 1)}
              value={v}
              onChange={(e) =>
                change({
                  ...theme,
                  chartColors: palette.map((x, j) =>
                    i === j ? e.target.value : x,
                  ),
                })
              }
            />
          ))}
        </span>
      </label>
    </Review>
  );
}

function Masters(props: ToolProps) {
  const { doc, t } = props,
    slide = current(props);
  const inherited = doc.meta.masterId;
  const original = find(doc.masters, slide.masterId || inherited);
  const [fresh] = useState(() => ({
    id: uid("master"),
    title: t("newMaster"),
    pageNumbers: true,
  }));
  const [master, update] = useState<Obj>(original.id ? original : fresh);
  const [global, all] = useState(!slide.masterId);
  const [hide, hideOnPage] = useState(!!slide.hideMaster);
  const [file, attach] = useState<Obj>();
  const [failure, fail] = useState("");
  const set = (k: string, v: any) => update({ ...master, [k]: v });
  const images = (doc.assets || []).filter((a: Obj) =>
    a.mediaType.startsWith("image/"),
  );
  if (file && !images.some((o: Obj) => o.id === file.id)) images.push(file);
  const commands: Obj[] = [];
  if (
    file &&
    master.logoId === file.id &&
    !doc.assets.some((o: Obj) => o.id === file.id)
  )
    commands.push(record("assets", file));
  commands.push(record("masters", master));
  if (global)
    commands.push({ type: "set_meta", patch: { masterId: master.id } });
  commands.push(
    global
      ? updateSlide(slide.id, { hideMaster: hide }, ["masterId"])
      : updateSlide(slide.id, { masterId: master.id, hideMaster: hide }),
  );
  return (
    <Review
      tool={props}
      commands={commands}
      reason={failure}
      detail={
        <>
          <p className="hint">{t("masterTags")}</p>
          <Pick
            label={t("pageApply")}
            value={global ? "all" : "this"}
            change={(k) => all(k === "all")}
            options={[
              ["all", t("makeDefault")],
              ["this", t("useOnSlide")],
            ]}
          />
          <Check label={t("hideMaster")} value={hide} change={hideOnPage} />
        </>
      }
    >
      <Pick
        label={t("masterLabel")}
        value={master.id}
        options={items([...(doc.masters || []), fresh])}
        change={(id) => {
          update(id === fresh.id ? fresh : find(doc.masters, id));
          attach(undefined);
        }}
      />
      <Field
        label={t("masterName")}
        value={master.title}
        change={(s) => set("title", s)}
      />
      <div className="pair">
        <Check
          label={t("masterNumber")}
          value={master.pageNumbers}
          change={(v) => set("pageNumbers", v)}
        />
        <Check
          label={t("masterProgress")}
          value={master.sectionProgress}
          change={(v) => set("sectionProgress", v)}
        />
      </div>
      {master.pageNumbers && (
        <Field
          label={t("numberFormat")}
          value={master.numberFormat}
          placeholder="{page} / {pages}"
          change={(s) => set("numberFormat", s)}
        />
      )}
      <Field
        label={t("masterHeader")}
        value={master.header}
        placeholder="{title}"
        change={(s) => set("header", s)}
      />
      <Field
        label={t("masterFooter")}
        value={master.footer}
        placeholder="{document}"
        change={(s) => set("footer", s)}
      />
      <Check
        label={t("masterBg")}
        value={!!master.background}
        change={(v) => set("background", v ? "#ffffff" : undefined)}
      />
      {master.background && (
        <Field
          type="color"
          label={t("background")}
          value={master.background}
          change={(v) => set("background", v)}
        />
      )}
      <details>
        <summary>{t("masterLogo")}</summary>
        <div className="fields">
          <Pick
            label={t("masterLogo")}
            value={master.logoId}
            change={(s) => set("logoId", s)}
            options={[
              ["", t("none")],
              ...items(images, (a) => a.filename || a.id),
            ]}
          />
          <input
            type="file"
            accept="image/png,image/jpeg,image/webp,image/svg+xml"
            onChange={(e) => {
              const f = e.target.files?.[0];
              if (!f) return;
              importImage(f)
                .then((a) => {
                  attach(a);
                  update((m) => ({ ...m, logoId: a.id }));
                  fail("");
                })
                .catch((e) => fail(message(t, e)));
            }}
          />
        </div>
      </details>
      <details>
        <summary>{t("textStyle")}</summary>
        <div className="fields">
          <RoleStyle tool={props} value={master} change={update} />
        </div>
      </details>
    </Review>
  );
}
function Origin(props: ToolProps) {
  const { doc, t, view, request } = props;
  const [id, choose] = useState(request.ids?.[0] || "");
  const [clear, reset] = useState<string[]>([]);
  const state = new Deck(view.plan).states[view.index].S;
  const available = definitions(doc.scene).filter(
    (e) => state.elements[e.id] && e.type !== "group",
  );
  const obj = available.find((e) => e.id === id);
  const [role, setRole] = useState(obj?.role || "");
  const node = state.elements[id];
  const track = (key: string): string | undefined => {
    if (node?.["x-styleSources"]?.[key] !== "step") return;
    for (let i = view.index - 1; i >= 0; i--) {
      const op = doc.scene.steps[i].ops.findLast(
        (o: Obj) =>
          o.targetId === id &&
          key in (o.set?.style || {}) &&
          (i === view.index - 1 || o.scope !== "step-only"),
      );
      if (op) return op.op_id;
    }
  };
  const commands: Obj[] = clear.map((key) => ({
    type: "reset_style",
    scene_id: request.scene,
    element_id: id,
    key,
    op_id: track(key),
  }));
  if (obj && (obj.role ?? "") !== role)
    commands.push(
      role
        ? patch(request.scene, id, { role })
        : { ...patch(request.scene, id, {}), unset: ["role"] },
    );
  return (
    <Review
      tool={props}
      onlyCurrent
      commands={commands}
      disabled={!obj}
      select={obj ? [id] : undefined}
      detail={<p className="hint">{t("originHint")}</p>}
    >
      <Pick
        label={t("selection")}
        value={id}
        options={[
          ["", t("chooseObject")],
          ...items(available, (e) => e.name || e.slotId || e.id),
        ]}
        change={(k) => {
          choose(k);
          setRole(available.find((x) => x.id === k)?.role ?? "");
          reset([]);
        }}
      />
      {obj && (
        <>
          <Pick
            label={t("objectRole")}
            value={role}
            options={[["", t("roleUnset")], ...options(t, roles, "role.")]}
            change={setRole}
          />
          <div className="origin-list">
            {Object.entries(node.style || {}).map(([key, value]) => {
              const source = node["x-styleSources"]?.[key] || "object";
              const selected = clear.includes(key);
              return (
                <div className="panel-line" key={key}>
                  <span
                    style={{
                      flex: 1,
                      overflowWrap: "anywhere",
                      textDecoration: selected ? "line-through" : "none",
                    }}
                  >
                    {t(key)} · {String(value)}
                  </span>
                  <span className="hint">{t("origin." + source)}</span>
                  <IconButton
                    label={t("reset") + " " + t(key)}
                    active={selected}
                    disabled={source !== "object" && source !== "step"}
                    onClick={() =>
                      reset(
                        selected
                          ? clear.filter((k) => k !== key)
                          : [...clear, key],
                      )
                    }
                  >
                    <RotateCcw />
                  </IconButton>
                </div>
              );
            })}
          </div>
        </>
      )}
    </Review>
  );
}
function SavedLayout(props: ToolProps) {
  const { doc, request, view, t } = props;
  const { width, height } = size(view.plan);
  const [id] = useState(() => uid("layout"));
  const [title, set] = useState(t("newLayout"));
  const candidates = doc.scene.base.elements.filter(
    (o: Obj) =>
      !o.parentId && !o.planeId && !["group", "edge"].includes(o.type),
  );
  const [entries, change] = useState<Obj[]>(() =>
    candidates.map((o: Obj, i: number) => ({
      key: o.id,
      checked: request.ids?.length ? request.ids.includes(o.id) : true,
      id:
        o.slotId ||
        (["image", "figure", "svg"].includes(o.type)
          ? "figure"
          : o.type === "chart"
            ? "chart"
            : "slot") +
          (i + 1),
      role: o.role || "Body",
      content: t("contentPlaceholder"),
      x: (o.x * 1280) / width,
      y: (o.y * 720) / height,
      w: (o.w * 1280) / width,
      h: (o.h * 720) / height,
    })),
  );
  const selected = entries.filter((o) => o.checked);
  const slots = selected.map(({ key, checked, ...rest }) => rest);
  const commands = [
    record("layouts", { id, title, slots }),
    ...selected.map((o) =>
      patch(request.scene, o.key, { role: o.role, slotId: o.id }),
    ),
    updateSlide(current(props).id, { layoutId: id }),
  ];
  const edit = (i: number, data: Obj) =>
    change(entries.map((o, j) => (j === i ? { ...o, ...data } : o)));
  return (
    <Review
      tool={props}
      commands={commands}
      onlyCurrent
      disabled={!slots.length || !title}
      reason={slots.length ? "" : t("layoutEmpty")}
      detail={<p className="hint">{t("layoutHint")}</p>}
    >
      <Field label={t("layoutTitle")} value={title} change={set} />
      {entries.map((o, i) => (
        <div className="fields" key={o.key}>
          <Check
            label={o.key}
            value={o.checked}
            change={(checked) => edit(i, { checked })}
          />
          {o.checked && (
            <div className="pair">
              <Pick
                label={t("roleName")}
                value={o.role}
                options={options(t, roles, "role.")}
                change={(role) => edit(i, { role })}
              />
              <Field
                label={t("layoutPlaceholder")}
                value={o.content}
                change={(content) => edit(i, { content })}
              />
            </div>
          )}
        </div>
      ))}
    </Review>
  );
}

function Batch(props: ToolProps & { motion?: boolean }) {
  const { doc, view, t, motion } = props;
  const slide = current(props),
    pages = slideList(props);
  const [selection, choose] = useState<string[]>([slide.id]);
  const [layout, change] = useState(slide.layoutId || "blank");
  const [tr, set] = useState<Obj>({
    type: "cut",
    duration: 400,
    direction: "left",
    ...slide.transition,
  });
  const commands = selection.map((id) =>
    motion
      ? updateSlide(id, { transition: tr })
      : {
          type: "apply_layout",
          slide_id: id,
          layout_id: layout,
          language: view.prefs.language,
        },
  );
  const all = selection.length === pages.length;
  return (
    <Review
      tool={props}
      commands={commands}
      disabled={!commands.length}
      detail={!motion && <p className="hint">{t("layoutConflict")}</p>}
    >
      {motion ? (
        <>
          <Pick
            label={t("transition")}
            value={tr.type}
            change={(type) => set({ ...tr, type })}
            options={options(t, ["cut", "fade", "slide", "morph"])}
          />
          {tr.type !== "cut" && (
            <Numeric
              label={t("duration") + " (ms)"}
              min={0}
              step={50}
              max={600000}
              value={tr.duration}
              change={(duration) => set({ ...tr, duration })}
            />
          )}
          {tr.type === "slide" && (
            <Pick
              label={t("direction")}
              value={tr.direction}
              change={(direction) => set({ ...tr, direction })}
              options={options(t, ["left", "right", "up", "down"], "dir.")}
            />
          )}
        </>
      ) : (
        <Pick
          label={t("pageLayout")}
          value={layout}
          change={change}
          options={[...options(t, doc.layoutsBuiltin), ...items(doc.layouts)]}
        />
      )}
      <Check
        label={t("allSlides") + " · " + selection.length + "/" + pages.length}
        value={all}
        change={(yes) => choose(yes ? pages.map((p) => p.id) : [])}
      />
      <div className="fields slide-checks">
        {pages.map((page) => (
          <Check
            key={page.id}
            label={page.label}
            value={selection.includes(page.id)}
            change={(v) =>
              choose(
                v
                  ? [...selection, page.id]
                  : selection.filter((i) => i !== page.id),
              )
            }
          />
        ))}
      </div>
    </Review>
  );
}
function Routes(props: ToolProps) {
  const { doc, t } = props,
    pages = slideList(props);
  const [fresh] = useState<Obj>(() => ({
    id: uid("route"),
    title: t("routeNew"),
    slideIds: pages.filter((p) => !p.hidden).map((p) => p.id),
  }));
  const [route, setRoute] = useState<Obj>(
    doc.routes?.find((o: Obj) => o.id === doc.activeRoute) || fresh,
  );
  const [active, use] = useState(true);
  const [failure, fail] = useState("");
  const set = (ids: string[]) => setRoute({ ...route, slideIds: ids });
  const ids: string[] = route.slideIds;
  const save = async () => {
    await submit(props, [record("routes", route)]);
    if (active) await send("page.route", route.id);
  };
  const remove = async () => {
    try {
      if (route.id === doc.activeRoute)
        await send("page.route", "defaultRoute");
      await submit(props, [
        { type: "delete_record", collection: "routes", id: route.id },
      ]);
    } catch (e) {
      fail(message(t, e));
    }
  };
  return (
    <ToolDialog
      tool={props}
      wide
      disabled={!ids.length || !route.title}
      reason={failure || (!ids.length ? t("routeNone") : "")}
      apply={save}
      secondary={
        fresh.id !== route.id && (
          <button className="danger" onClick={remove}>
            {t("delete")}
          </button>
        )
      }
    >
      <div className="pair">
        <Pick
          label={t("route")}
          value={route.id}
          options={items([fresh, ...(doc.routes || [])])}
          change={(id) =>
            setRoute(id === fresh.id ? fresh : find(doc.routes, id))
          }
        />
        <Field
          label={t("routeTitle")}
          value={route.title}
          change={(title) => setRoute({ ...route, title })}
        />
      </div>
      <div className="pair">
        <div className="fields">
          <strong>{t("allSlides")}</strong>
          <div className="fields slide-checks">
            {pages.map((p) => (
              <div key={p.id} className="panel-line">
                <span
                  style={{
                    flex: 1,
                    overflowWrap: "anywhere",
                    opacity: p.hidden ? 0.62 : 1,
                  }}
                >
                  {p.label}
                </span>
                <IconButton
                  label={t("addPageToRoute")}
                  onClick={() => set([...ids, p.id])}
                >
                  <Plus />
                </IconButton>
              </div>
            ))}
          </div>
        </div>
        <div className="fields">
          <strong>{t("routePreview")}</strong>
          <div className="fields slide-checks">
            {ids.map((id, i) => (
              <div className="panel-line" key={i}>
                <span style={{ flex: 1, overflowWrap: "anywhere" }}>
                  {pages.find((p) => p.id === id)?.label}
                </span>
                <IconButton
                  label={t("dir.up")}
                  disabled={!i}
                  onClick={() => set(reorder(ids, i, i - 1))}
                >
                  <ArrowUp />
                </IconButton>
                <IconButton
                  label={t("dir.down")}
                  disabled={i === ids.length - 1}
                  onClick={() => set(reorder(ids, i, i + 1))}
                >
                  <ArrowDown />
                </IconButton>
                <IconButton
                  label={t("delete")}
                  onClick={() => set(ids.filter((_, j) => j !== i))}
                >
                  <Trash2 />
                </IconButton>
              </div>
            ))}
          </div>
        </div>
      </div>
      <p className="hint">{t("routeRepeat")}</p>
      <Check value={active} label={t("useRoute")} change={use} />
    </ToolDialog>
  );
}

import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Deck, type Obj, type Plan } from "../../engine/plan";
import { Scene } from "../../engine/scene";
import { Display } from "../../engine/display";
import { styles } from "../../engine/motion/types";
import { call, send } from "../../bridge";
import { type ToolProps, submit, uid } from "../authoring";
import { ToolDialog, usePreview, message } from "../toolDialog";
import { Preview, segment } from "./preview";
import "./gallery.css";
type Example = {
  kind: string;
  title: string;
  use: string;
  page: string;
  scene: string;
  commands: Obj[];
  style: string;
  features: string[];
  cover: Plan;
};
function Cover({ entry, lang }: { entry: Example; lang: string }) {
  const root = useRef<HTMLSpanElement>(null);
  useLayoutEffect(() => {
    const el = root.current!,
      deck = new Deck(entry.cover);
    const paint = new Display(new Scene(deck, el), lang);
    const i =
      entry.kind === "points"
        ? deck.states.length - 1
        : entry.kind === "panes" || entry.kind === "map"
          ? 0
          : 1;
    paint.still(i);
    const resize = () => paint.resize(el.clientWidth / deck.width);
    const observer = new ResizeObserver(resize);
    observer.observe(el);
    resize();
    return () => {
      observer.disconnect();
      paint.destroy();
    };
  }, [entry, lang]);
  return <span ref={root} className="gallery-cover" aria-hidden />;
}
export function MotionLibrary(tool: ToolProps) {
  const { doc, request, view, t } = tool;
  const lang = view.prefs.language;
  const [items, load] = useState<Example[]>([]),
    [failure, fail] = useState("");
  const [name, choose] = useState("points"),
    [q, filter] = useState("");
  const [values, edit] = useState<Obj>({}),
    [bound, bind] = useState(""),
    [style, change] = useState("");
  const [index, step] = useState(1),
    [series, field] = useState("");
  const [route] = useState(() => uid("route"));
  useEffect(() => {
    let active = true;
    call<Example[]>("MotionExamples", lang, request.revision)
      .then((list) => {
        if (active) load(list);
      })
      .catch((e) => {
        if (active) fail(message(t, e));
      });
    return () => {
      active = false;
    };
  }, [lang, request.revision]);
  const candidates = items.filter((x) =>
    (
      x.title +
      " " +
      x.use +
      " " +
      x.kind +
      " " +
      t("fx." + x.style) +
      " " +
      x.features.join(" ")
    )
      .toLocaleLowerCase()
      .includes(q.toLocaleLowerCase()),
  );
  const item = candidates.find((x) => x.kind === name) ?? candidates[0];
  const fields: Obj[] =
    item?.commands
      .at(-1)
      ?.scene.base.elements.filter(
        (o: Obj) =>
          o.type === "text" &&
          o.id !== "index" &&
          o.id !== "from" &&
          o.id !== "to" &&
          !/N(o)?$/.test(o.id),
      ) ?? [];
  const dataset = doc.datasets?.find((d: Obj) => d.id === bound);
  const settings = values[item?.kind] ?? {};
  const data = item?.commands.find((c) => c.collection === "datasets")?.record;
  const headings = dataset?.columns ?? data?.columns ?? [];
  const chartColumn =
    headings.find((col: Obj) => col.id === series)?.id ?? headings[1]?.id;
  const commands = useMemo(() => {
    if (!item) return [];
    const a = structuredClone(item.commands) as Obj[];
    const c = a.at(-1)!,
      s = c.scene;
    c.after_slide_id = view.navigator?.current;
    if (style) {
      s.motionStyle = { style };
      const base =
        styles[style as keyof typeof styles].durationMs /
        styles[item.style as keyof typeof styles].durationMs;
      for (const step of s.steps)
        for (const action of step.motion) {
          action.durationMs = Math.round(action.durationMs * base);
          action.at = Math.round(action.at * base);
          if (action.staggerMs)
            action.staggerMs = Math.round(action.staggerMs * base);
          delete action.ease;
        }
    }
    for (const o of s.base.elements) {
      if (o.id === "index" && style)
        o.content = o.content.replace(
          item.style.toUpperCase(),
          style.toUpperCase(),
        );
      if (settings[o.id] != null) {
        o.content = settings[o.id];
        if (o.id === "title") s.title = c.slide.title = o.content;
        for (const step of s.steps)
          if (
            step.motion.some((m: Obj) => m.targets.includes(o.id)) &&
            o.id !== "title"
          )
            step.title = o.content;
      }
      if (o.id === "screen" && bound && item.kind === "zoom") o.assetId = bound;
      if (o.type === "chart" && dataset) {
        o.datasetId = dataset.id;
        o.data = { ...o.data, x: headings[0]?.id, series: [chartColumn] };
      }
    }
    const table = a.find((c) => c.collection === "datasets")?.record;
    if (table && !dataset)
      for (const row of table.rows) {
        const value = settings["data." + row.id];
        if (value != null)
          row.values.value = value.trim() === "" ? null : Number(value);
      }
    if (item.kind === "map") {
      const others = doc.slides.filter((p: Obj) => p.frame);
      const width = doc.meta.viewport?.width ?? 1280;
      c.slide.frame.x = others.length
        ? Math.max(
            ...others.map((p: Obj) => p.frame.x + (p.frame.w ?? width)),
          ) +
          width * 0.14
        : doc.slides.length * width * 1.15;
      const pages = [...doc.sections.flatMap((s: Obj) => s.slideIds)];
      pages.splice(pages.indexOf(c.after_slide_id) + 1, 0, c.slide.id);
      a.push({
        type: "upsert_record",
        collection: "routes",
        record: { id: route, title: c.slide.title, slideIds: pages },
      });
    }
    return a.filter(
      (c) =>
        !(c.collection === "datasets" && dataset) &&
        !(c.collection === "assets" && bound && item.kind === "zoom") &&
        !(
          c.collection === "assets" &&
          doc.assets.some((v: Obj) => v.id === c.record.id)
        ),
    );
  }, [item, style, bound, values, chartColumn, route, doc]);
  const { plan, problem, pending } = usePreview(
    tool,
    commands,
    item?.scene,
    !!item,
  );
  const preview = item && (!pending && plan ? plan : item.cover);
  const span = preview
    ? segment(preview, undefined, Math.min(index, preview.steps.length))
    : undefined;
  const set = (key: string, value: string) =>
    edit({ ...values, [item.kind]: { ...settings, [key]: value } });
  function pick(id: string) {
    choose(id);
    change("");
    bind("");
    field("");
    step(1);
  }
  return (
    <ToolDialog
      tool={tool}
      wide
      action="galleryInsert"
      apply={() => submit(tool, commands, [], item.page)}
      disabled={
        !item || !!problem || pending || !!failure || settings.title === ""
      }
      reason={failure || problem}
      secondary={
        <button
          onClick={() => {
            tool.close();
            void send("files.shareScene");
          }}
        >
          {t("gallerySave")}
        </button>
      }
    >
      <div className="motion-gallery">
        <aside>
          <input
            type="search"
            aria-label={t("galleryFind")}
            placeholder={t("galleryFind")}
            value={q}
            onChange={(e) => {
              filter(e.target.value);
              bind("");
              step(1);
              change("");
            }}
          />
          <div className="gallery-list">
            {candidates.map((x) => (
              <button
                key={x.kind}
                data-example={x.kind}
                aria-pressed={x === item}
                onClick={() => pick(x.kind)}
              >
                <Cover entry={x} lang={lang} />
                <span>{x.title}</span>
              </button>
            ))}
            {!item && !!items.length && <p>{t("galleryNone")}</p>}
          </div>
        </aside>
        {item && preview && span && (
          <>
            <main>
              <strong>{item.title}</strong>
              <p className="hint">{item.use}</p>
              <Preview key={item.kind} plan={preview} tool={tool} span={span} />
              <select
                value={span.step}
                aria-label={t("step")}
                onChange={(e) => step(Number(e.target.value))}
              >
                {preview.document.steps.map((s, i) => (
                  <option value={i + 1} key={s.id}>
                    {i + 1}　{s.title || s.id}
                  </option>
                ))}
              </select>
              <p className="hint">{item.features.join("   ·   ")}</p>
            </main>
            <section>
              <label>
                {t("motionStyle")}
                <select
                  value={style || item.style}
                  onChange={(e) => change(e.target.value)}
                >
                  {Object.keys(styles).map((key) => (
                    <option key={key} value={key}>
                      {t("fx." + key)}
                    </option>
                  ))}
                </select>
              </label>
              {fields.map((o, i) => (
                <label key={o.id}>
                  {i === 0 ? t("title") : t("galleryText") + " " + i}
                  <input
                    value={settings[o.id] ?? o.content}
                    onChange={(e) => set(o.id, e.target.value)}
                  />
                </label>
              ))}
              {item.kind === "zoom" && (
                <label>
                  {t("image")}
                  <select value={bound} onChange={(e) => bind(e.target.value)}>
                    <option value="">{t("galleryDefault")}</option>
                    {doc.assets
                      .filter((a: Obj) => a.mediaType?.startsWith("image/"))
                      .map((a: Obj) => (
                        <option key={a.id} value={a.id}>
                          {a.filename || a.id}
                        </option>
                      ))}
                  </select>
                </label>
              )}
              {data && (
                <>
                  <label>
                    {t("galleryBind")}
                    <select
                      value={bound}
                      onChange={(e) => {
                        field("");
                        bind(e.target.value);
                      }}
                    >
                      <option value="">{t("galleryDefault")}</option>
                      {doc.datasets
                        ?.filter((a: Obj) => a.columns.length >= 2)
                        .map((d: Obj) => (
                          <option key={d.id} value={d.id}>
                            {d.title || d.id}
                          </option>
                        ))}
                    </select>
                  </label>
                  {dataset ? (
                    <label>
                      {t("galleryColumn")}
                      <select
                        value={chartColumn}
                        onChange={(e) => field(e.target.value)}
                      >
                        {headings.slice(1).map((o: Obj) => (
                          <option key={o.id} value={o.id}>
                            {o.title || o.id}
                          </option>
                        ))}
                      </select>
                    </label>
                  ) : (
                    <div className="pair">
                      {data.rows.map((r: Obj) => (
                        <label key={r.id}>
                          {r.values.key}
                          <input
                            type="number"
                            step="any"
                            value={settings["data." + r.id] ?? r.values.value}
                            onChange={(e) =>
                              set("data." + r.id, e.target.value)
                            }
                          />
                        </label>
                      ))}
                    </div>
                  )}
                </>
              )}
              <button
                onClick={() => {
                  edit({ ...values, [item.kind]: {} });
                  pick(item.kind);
                }}
              >
                {t("reset")}
              </button>
              <p className="hint">{t("galleryHint")}</p>
            </section>
          </>
        )}
      </div>
    </ToolDialog>
  );
}

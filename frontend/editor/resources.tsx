import { useEffect, useState } from "react";
import { call, send } from "../bridge";
import type { FontUse } from "../generated";
import { Deck, type Obj, type Plan } from "../engine/plan";
import { Scene, fontStack } from "../engine/scene";
import { diagnostics } from "../engine/diagnostics";
import { ensureFonts, releaseFonts } from "../engine/media";
import { Check } from "./dataset";
import { Card } from "./recovery";
import { ToolDialog, message, usePreview } from "./toolDialog";
import { Field, Pick, items } from "./controls";
import {
  encodeBytes,
  importImage,
  record,
  submit,
  patch,
  type ToolProps,
} from "./authoring";

function locate(p: ToolProps, problem: Obj) {
  return send("page.locate", {
    scene: problem.scene,
    element: problem.id,
    step: problem.step,
  }).then(p.close);
}
function label(p: ToolProps, id: string) {
  const scene = p.doc.scenes.find((s: Obj) => s.id === id);
  const page = p.view.navigator?.sections
    .flatMap((s) => s.pages ?? [])
    .find((page) => page.id === scene?.slideId);
  return page ? page.number + " · " + (page.title || id) : scene?.title || id;
}
function location(props: ToolProps, scene: string, step: number) {
  return label(props, scene) + " · " + props.t("step") + " " + step;
}

export function Resources(props: ToolProps) {
  const { t, doc, request } = props;
  const [mode, selectMode] = useState("fontInventory");
  const [uses, report] = useState<FontUse[]>(),
    [from, choose] = useState(""),
    [replacement, replace] = useState("");
  const [focus, setFocus] = useState<FontUse>();
  const [asset, setAsset] = useState<Obj>(),
    [allowed, confirm] = useState(false);
  const [error, warn] = useState(""),
    [busy, wait] = useState(false);
  const [target, chooseTarget] = useState("");
  const media = mode === "embeddedFiles",
    embed = mode === "fontEmbed";
  const missing: Obj[] = (doc.warnings || []).filter(
    (w: Obj) => w.code === "MISSING_ASSET",
  );
  const images = doc.assets.filter((o: Obj) =>
    o.mediaType?.startsWith("image/"),
  );
  const carried: Obj[] = doc.assets.filter((o: Obj) =>
    o.mediaType?.startsWith("font/"),
  );
  const options = [
    ...Array.from(new Set<string>(missing.map((w) => w.ids[2]))).map(
      (id) => [id, t("MISSING_ASSET") + " · " + id] as [string, string],
    ),
    ...items(images, (o) => o.filename || o.id),
  ];
  const chosen = request.ids?.length === 1 ? request.ids[0] : "";
  const matches = (u: Obj) =>
    chosen && u.element === chosen && u.scene === request.scene;
  const image =
    target ||
    options.find(([id]) => doc.assetUses?.[id]?.some(matches))?.[0] ||
    options[0]?.[0] ||
    "";
  const locations: Obj[] = doc.assetUses?.[image] || [];
  const [scope, setScope] = useState("");
  const one = scope
    ? locations[Number(scope) - 1]
    : !target
      ? locations.find(matches)
      : undefined;
  const active = one ? String(locations.indexOf(one) + 1) : "all";
  const places = locations.map(
    (u, i) =>
      [
        String(i + 1),
        u.scene
          ? label(props, u.scene) + " · " + (u.element || u.id)
          : t(u.collection) + " · " + u.id,
      ] as [string, string],
  );
  const replaceHere = one?.element && one?.scene;
  const [remove, detach] = useState("");
  const existing = doc.assets.find((o: Obj) => o.id === asset?.id);
  useEffect(() => {
    let live = true;
    call<FontUse[]>("FontReport", request.revision)
      .then((entries) => {
        if (!live) return;
        report(entries);
        const first =
          entries.find((u) => u.code === "FONT_MISSING") ||
          entries.find((u) => u.code) ||
          entries[0];
        if (first) {
          choose(first.family);
          setFocus(first);
        }
      })
      .catch((e) => {
        if (live) warn(message(t, e));
      });
    return () => {
      live = false;
      releaseFonts(new Set(doc.assets.map((o: Obj) => o.id)));
    };
  }, [request.revision]);
  const families = [...new Set((uses || []).map((u) => u.family))];
  const family = uses?.filter((u) => u.family === from) || [];
  const glyphs = [...new Set(family.map((u) => u.glyphs || "").join(""))].join(
    "",
  );
  const commands: Obj[] = [];
  if (
    !media &&
    !embed &&
    from &&
    replacement.trim() &&
    from !== replacement.trim()
  )
    commands.push({
      type: "replace_font",
      family: from,
      replacement: replacement.trim(),
    });
  if ((media || embed) && asset && !existing)
    commands.push(record("assets", asset));
  if (media && asset && image && asset.id !== image)
    commands.push({
      type: "replace_asset",
      id: image,
      replacement: asset.id,
      ...(replaceHere ? { scene_id: one.scene, element_id: one.element } : {}),
    });
  if (embed && remove)
    commands.push({ type: "delete_record", collection: "assets", id: remove });
  const scene = media
    ? one?.scene ||
      missing.find((w) => w.ids[2] === image)?.ids[0] ||
      request.scene
    : focus?.scene || request.scene;
  const preview = usePreview(props, commands, scene);
  const frame =
    preview.plan &&
    Math.min(!media ? focus?.step || 0 : 0, preview.plan.steps.length);
  async function read(file: File) {
    wait(true);
    warn("");
    setAsset(undefined);
    detach("");
    try {
      const data = media
        ? await importImage(file)
        : await call<Obj>(
            "FontFile",
            file.name,
            encodeBytes(new Uint8Array(await file.arrayBuffer())),
            allowed,
          );
      setAsset(data);
      const affected = uses?.find((u) => u.family === data.family);
      if (affected) setFocus(affected);
    } catch (e) {
      warn(message(t, e));
    } finally {
      wait(false);
    }
  }
  const all = [
    ...new Set<string>([...carried.map((a) => a.family), ...(doc.fonts || [])]),
  ];
  return (
    <ToolDialog
      tool={props}
      wide
      reason={error || preview.problem}
      disabled={
        !commands.length ||
        busy ||
        preview.pending ||
        !!preview.problem ||
        (embed && !!asset && !allowed)
      }
      apply={() => submit(props, commands)}
    >
      <div className="panel-line file-types">
        {["fontInventory", "fontEmbed", "embeddedFiles"].map((key) => (
          <button
            key={key}
            disabled={busy}
            aria-pressed={mode === key}
            onClick={() => {
              warn("");
              selectMode(key);
              setAsset(undefined);
              detach("");
            }}
          >
            {t(key)}
          </button>
        ))}
      </div>
      <div className="author-grid">
        <div className="fields">
          {media ? (
            <>
              {options.length ? (
                <>
                  <Pick
                    label={t("assetSource")}
                    value={image}
                    change={(id) => {
                      chooseTarget(id);
                      setScope("all");
                    }}
                    options={options}
                  />
                  <Pick
                    label={t("assetScope")}
                    value={active}
                    change={setScope}
                    options={[
                      [
                        "all",
                        t("replaceEverywhere") + " (" + locations.length + ")",
                      ],
                      ...places.filter((_, i) => !!locations[i]?.element),
                    ]}
                  />
                  <p className="hint">
                    {t(replaceHere ? "assetInstanceHelp" : "assetHelp")}
                  </p>
                  {locations.length > 0 && (
                    <details className="asset-locations">
                      <summary>
                        {t("affectedUses")} ·{" "}
                        {replaceHere ? 1 : locations.length}
                      </summary>
                      {(replaceHere
                        ? [places[Number(active) - 1]]
                        : places
                      ).map(([key, name]) => (
                        <p key={key}>{name}</p>
                      ))}
                    </details>
                  )}
                  <input
                    type="file"
                    accept="image/png,image/svg+xml,image/jpeg,image/webp,image/gif"
                    onChange={(e) => {
                      if (e.target.files?.[0]) read(e.target.files[0]);
                    }}
                  />
                  {missing
                    .filter((w) => w.ids[2] === image)
                    .map((w, i) => (
                      <button
                        key={i}
                        onClick={() =>
                          locate(props, { scene: w.ids[0], id: w.ids[1] })
                        }
                      >
                        {label(props, w.ids[0])} · {t("findUse")}
                      </button>
                    ))}
                </>
              ) : (
                <p>{t("noPictures")}</p>
              )}
            </>
          ) : embed ? (
            <>
              <p className="hint">{t("fontHint")}</p>
              <Check
                label={t("fontConsent")}
                value={allowed}
                change={(v) => {
                  confirm(v);
                  setAsset(undefined);
                }}
              />
              <input
                type="file"
                accept=".ttf,.otf,.woff"
                disabled={!allowed || busy}
                onChange={(e) => {
                  if (e.target.files?.[0]) read(e.target.files[0]);
                }}
              />
              {carried.length > 0 && (
                <Pick
                  label={t("removeEmbedded")}
                  value={remove}
                  options={[
                    ["", t("none")],
                    ...items(carried, (o) => o.family + " · " + o.filename),
                  ]}
                  change={(id) => {
                    detach(id);
                    setAsset(undefined);
                  }}
                />
              )}
            </>
          ) : !uses ? (
            <p>{t("fontScan")}</p>
          ) : !families.length ? (
            <p>{t("noFontUse")}</p>
          ) : (
            <>
              <Pick
                label={t("fontInventory")}
                value={from}
                options={families.map((name) => [
                  name,
                  name +
                    (uses.some((u) => u.family === name && u.code)
                      ? " · !"
                      : ""),
                ])}
                change={(name) => {
                  choose(name);
                  replace("");
                  setFocus(uses.find((u) => u.family === name));
                }}
              />
              <p>
                {t(
                  family.some((u) => u.embedded)
                    ? "fontCarry"
                    : family.some((u) => u.code === "FONT_MISSING")
                      ? "FONT_MISSING"
                      : "fontPresent",
                )}
              </p>
              {glyphs && (
                <p className="hint">
                  {t("charFallback")} · {glyphs.slice(0, 180)}
                  {glyphs.length > 180 ? "…" : ""}
                </p>
              )}
              <Field
                label={t("fontReplace")}
                value={replacement}
                list={all}
                change={replace}
                placeholder={t("pickFont")}
              />
              <p className="hint">{t("fontScope")}</p>
              <div className="fields slide-checks">
                {family.map((u) => (
                  <div key={u.scene + "." + u.id} className="panel-line">
                    <button
                      className="resource-use"
                      aria-pressed={focus === u}
                      onClick={() => setFocus(u)}
                      title={u.id}
                    >
                      {location(props, u.scene, u.step)}
                      <small>{u.id}</small>
                    </button>
                    <button onClick={() => locate(props, u)}>
                      {t("findUse")}
                    </button>
                  </div>
                ))}
              </div>
            </>
          )}
        </div>
        <div className="fields preview-field">
          <strong>
            {t("masterPreview")} · {label(props, scene)}
          </strong>
          {preview.plan && <Card plan={preview.plan} index={frame} />}
          {asset && (
            <p style={{ overflowWrap: "anywhere" }}>
              {asset.filename} · {asset.family || asset.mediaType}
            </p>
          )}
          {!media && from && (
            <p
              style={{
                fontFamily: fontStack(replacement || from),
                fontSize: 19,
              }}
            >
              Aa 书稿 0123 · {replacement || from}
            </p>
          )}
        </div>
      </div>
    </ToolDialog>
  );
}

export function Inspection(props: ToolProps) {
  const { t, doc, view, request } = props;
  const [all, checkAll] = useState(false),
    [progress, setProgress] = useState(0);
  const [issues, list] = useState<Obj[]>([]),
    [current, setCurrent] = useState(0);
  const [fit, shrink] = useState(false);
  const [failure, warn] = useState("");
  const targets: Obj[] = all ? doc.scenes : [doc.scene];
  useEffect(() => {
    let canceled = false;
    const host = document.createElement("div");
    host.className = "inspect-host";
    document.body.append(host);
    const results: Obj[] = [];
    async function scan() {
      setProgress(0);
      list([]);
      setCurrent(0);
      shrink(false);
      warn("");
      for (const entry of targets) {
        if (canceled) return;
        const scene = entry.id;
        const plan =
          scene === request.scene
            ? view.plan
            : await call<Plan>("InspectScene", scene, request.revision);
        if (canceled) return;
        await ensureFonts(plan.document.meta);
        const deck = new Deck(plan);
        const paint = new Scene(deck, host);
        try {
          const start = all ? 0 : view.index,
            end = all ? plan.steps.length : view.index;
          for (let step = start; step <= end; step++) {
            if (canceled) return;
            paint.show(step);
            await Promise.all(
              Array.from(paint.stage.querySelectorAll("img")).map((img) =>
                img.decode().catch(() => {}),
              ),
            );
            await document.fonts.ready;
            const state = deck.states[step].S;
            const { layout, bounds } = diagnostics(paint, state);
            const cam = state.camera;
            const moved =
              cam.zoom !== 1 ||
              cam.tiltX ||
              cam.tiltY ||
              cam.roll ||
              cam.x !== deck.width / 2 ||
              cam.y !== deck.height / 2;
            for (const item of layout) {
              const o = state.elements[item.id];
              if (o?.type === "group") continue;
              // Moving the lens can frame a small part of a slide on purpose.
              // A camera crop is not a page layout error.
              if (item.code === "OUTSIDE_PAGE" && moved) continue;
              const fixable =
                !o?.["x-master"] &&
                !o?.["x-containerId"] &&
                !o?.["x-locked"] &&
                !o?.parentId;
              let data: Obj | undefined;
              if (fixable && item.code === "CONTENT_OVERFLOW") {
                data = {
                  w: Math.max(o.w, Math.ceil(item.width)),
                  h: Math.max(o.h, Math.ceil(item.height)),
                };
              } else if (fixable && item.code === "OUTSIDE_PAGE") {
                const [x, y, w, h] = bounds[item.id];
                if (
                  w <= deck.width &&
                  h <= deck.height &&
                  state.camera.zoom === 1 &&
                  !state.camera.tiltX &&
                  !state.camera.tiltY &&
                  !state.camera.roll &&
                  !o.z
                ) {
                  data = {
                    x: o.x + Math.max(0, Math.min(x, deck.width - w)) - x,
                    y: o.y + Math.max(0, Math.min(y, deck.height - h)) - y,
                  };
                }
              }
              const text = paint.nodes
                .get(item.id)
                ?.textContent?.replace(/\s+/g, " ")
                .trim()
                .slice(0, 48);
              const name = o?.["x-name"] || o?.["x-alt"] || text || item.id;
              results.push({
                ...item,
                scene,
                step,
                data,
                name,
                text:
                  (!!o && o.type === "text" && !o["x-kind"]) ||
                  o?.type === "shape",
              });
            }
            if (step % 16 === 15) await new Promise((r) => setTimeout(r, 0));
          }
        } finally {
          paint.destroy();
        }
        if (canceled) return;
        setProgress((n) => n + 1);
        list([...results]);
        await new Promise((r) => setTimeout(r, 1));
      }
    }
    scan().catch((e) => {
      if (!canceled) warn(message(t, e));
    });
    return () => {
      canceled = true;
      host.remove();
    };
  }, [all, view.revision, request.scene, view.index]);
  const item = issues[current];
  const commands = item?.data
    ? [patch(item.scene, item.id, fit ? { autoFit: true } : item.data)]
    : [];
  const preview = usePreview(
    props,
    commands,
    item?.scene ?? request.scene,
    !!item,
  );
  const loading = progress < targets.length;
  return (
    <ToolDialog
      tool={props}
      wide
      action="applyPatch"
      apply={() => submit(props, commands)}
      disabled={
        !commands.length || !!preview.problem || preview.pending || loading
      }
      reason={failure || preview.problem}
      secondary={
        item && (
          <button className="side-action" onClick={() => locate(props, item)}>
            {t("locateObject")}
          </button>
        )
      }
    >
      <div className="panel-line">
        <button aria-pressed={!all} onClick={() => checkAll(false)}>
          {t("checkPage")}
        </button>
        <button aria-pressed={all} onClick={() => checkAll(true)}>
          {t("startInspection")}
        </button>
        <span className="hint">
          {loading
            ? progress + " / " + targets.length
            : t("issueCount") + " · " + issues.length}
        </span>
      </div>
      <div className="author-grid">
        <div className="fields slide-checks">
          {issues.map((item, i) => (
            <div className="panel-line" key={i}>
              <button
                title={item.id}
                className="resource-use"
                aria-pressed={current === i}
                onClick={() => {
                  setCurrent(i);
                  shrink(false);
                }}
              >
                {location(props, item.scene, item.step)}
                <small>
                  {t(item.code)} · {item.name}
                </small>
              </button>
            </div>
          ))}
          {!issues.length && (
            <p>{t(loading ? "loadingPreview" : "noIssues")}</p>
          )}
        </div>
        <div className="fields preview-field">
          {preview.pending && item && <p>{t("loadingPreview")}</p>}
          {preview.plan && item && !preview.pending && (
            <Card
              plan={preview.plan}
              index={Math.min(item.step, preview.plan.steps.length)}
            />
          )}
          {item && (
            <p className="hint">
              {item.id} · {t(item.code)}
            </p>
          )}
          {item?.data && item.code === "CONTENT_OVERFLOW" && (
            <>
              <p>
                {t("fixSize")} · {item.data.w} × {item.data.h}
              </p>
              {item.text && (
                <Check label={t("fitText")} value={fit} change={shrink} />
              )}
            </>
          )}
          {item?.data && item.code === "OUTSIDE_PAGE" && (
            <p>
              {t("keepInside")} · {Math.round(item.data.x)},{" "}
              {Math.round(item.data.y)}
            </p>
          )}
        </div>
      </div>
    </ToolDialog>
  );
}

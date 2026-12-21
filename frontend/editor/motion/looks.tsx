import { useState } from "react";
import { Check, PickMany, Rhythm, PointFields } from "./fields";
import { Field, Pick, options } from "../controls";
import type { ToolProps } from "../authoring";
import { definitions, submit } from "../authoring";
import { Preview, segment } from "./preview";
import { ToolDialog, usePreview } from "../toolDialog";
import { styles, type Style } from "../../engine/motion/types";
import type { Obj } from "../../engine/plan";

const units = [
  ["shadow", 16],
  ["stroke", 2],
  ["radius", 16],
  ["blur", 10],
  ["glow", 8],
  ["spotlight", 0.48],
  ["dash", 8],
] as const;
export function Appearance({
  t,
  look,
  change,
}: {
  t: ToolProps["t"];
  look: Obj;
  change: (o: Obj) => void;
}) {
  const set = (k: string, v: any) =>
    change({ ...look, [k]: v === "" ? undefined : v });
  return (
    <section className="fields fx-appearance">
      <p className="hint">{t("motionStatic")}</p>
      <div className="fx-grid">
        {units.map(([k, v]) => (
          <div className="fx-row" key={k}>
            <Check
              label={t("fx." + k)}
              value={!!look[k]}
              change={(on) => set(k, on ? v : 0)}
            />
            <input
              type="number"
              aria-label={t("fx." + k)}
              min={0}
              max={k === "spotlight" ? 1 : undefined}
              step={k === "spotlight" ? 0.05 : 1}
              value={look[k] ?? 0}
              onChange={(e) => set(k, Number(e.target.value))}
            />
          </div>
        ))}
        <Pick
          label={t("fx.mask")}
          options={options(
            t,
            ["none", "ellipse", "diamond", "round", "hexagon"],
            "fx.",
          )}
          value={look.mask}
          change={(v) => set("mask", v)}
        />
        <Check
          label={t("fx.gradient")}
          value={!!look.gradient}
          change={(on) => set("gradient", on ? "#accfee" : undefined)}
        />
        {["color", "strokeColor", ...(look.gradient ? ["gradient"] : [])].map(
          (key) => (
            <Field
              key={key}
              value={look[key]}
              label={t("fx." + key)}
              type="color"
              change={(v) => set(key, v)}
            />
          ),
        )}
        {look.gradient && (
          <Field
            type="number"
            label={t("fx.angle")}
            value={look.angle ?? 110}
            change={(v) => set("angle", v)}
          />
        )}
        {["depth", "parallax", "startMs", "endMs", "feather"].map((k) => (
          <Field
            type="number"
            key={k}
            label={t("fx." + k)}
            value={look[k]}
            change={(v) => set(k, v)}
          />
        ))}
        <Check
          label={t("fx.invert")}
          value={look.invert}
          change={(v) => set("invert", v)}
        />
        <Check
          label={t("fx.arrow")}
          value={look.arrow !== false}
          change={(v) => set("arrow", v)}
        />
      </div>
      {!!look.spotlight && (
        <PointFields
          t={t}
          v={look.focus}
          keys={["x", "y", "w", "h"]}
          change={(v) => set("focus", { x: 0, y: 0, ...v })}
        />
      )}
      <button onClick={() => change({})}>{t("fx.reset")}</button>
    </section>
  );
}
export function StylePanel(tool: ToolProps) {
  const { doc, request, view, t } = tool;
  const slide = doc.slides.find((o: Obj) => o.sceneId === request.scene);
  const [scope, setScope] = useState(
    request.extra?.slides ? "pages" : request.ids?.length ? "objects" : "doc",
  );
  const [pages, choose] = useState<string[]>(
    request.extra?.slides ?? [slide?.id].filter(Boolean),
  );
  const nodes = definitions(doc.scene).filter((o: Obj) =>
    request.ids?.includes(o.id),
  );
  const forScope = (key: string, selected = pages) =>
    key === "doc"
      ? [doc.meta]
      : key === "scene"
        ? [doc.scene]
        : key === "pages"
          ? doc.slides.filter((o: Obj) => selected.includes(o.id))
          : nodes;
  const read = (key: string, selected = pages) => {
    const group: Obj[] = forScope(key, selected);
    if (group.length === 1 && group[0].motionStyle) return group[0].motionStyle;
    return { style: doc.meta.motionStyle?.style ?? "Academic" };
  };
  const [v, edit] = useState<Obj>(() => read(scope));
  const [reset, clear] = useState(false);
  const [include, includeLocked] = useState(false);
  const active = (v.style ?? "Academic") as Style;
  const global = scope === "doc";
  const group: Obj[] = forScope(scope);
  const protectedCount = group.filter((o) => o.motionStyle?.locked).length;
  const affected = group.filter(
    (o) => group.length === 1 || include || !o.motionStyle?.locked,
  );
  const change = (d: Obj) => {
    edit({ ...v, ...d });
    clear(false);
  };
  const commands = affected.flatMap((o) => {
    const target =
      scope === "objects"
        ? { type: "update_content", scene_id: request.scene, element_id: o.id }
        : global
          ? { type: "set_meta" }
          : scope === "scene"
            ? { type: "set_scene", scene_id: request.scene }
            : { type: "update_slide", slide_id: o.id };
    // A preset replaces the override at this level. The model merges
    // nested patches, so remove the previous timing fields atomically.
    const entries: Obj[] = [{ ...target, unset: ["motionStyle"] }];
    if (!reset) {
      const properties = Object.fromEntries(
        Object.entries(o.motionStyle ?? {}).filter(([key]) =>
          key.startsWith("x-"),
        ),
      );
      entries.push({
        ...target,
        patch: { motionStyle: { ...properties, ...v } },
      });
    }
    return entries;
  });
  const { plan, problem, pending } = usePreview(tool, commands);
  const preview = plan ?? view.plan;
  const first = preview.steps.findIndex((s) => s.motion?.length);
  return (
    <ToolDialog
      wide
      tool={tool}
      apply={() => submit(tool, commands)}
      reason={problem}
      disabled={!commands.length || !!problem || pending}
    >
      <div className="fx-studio">
        <main className="fields">
          <Preview
            tool={tool}
            plan={preview}
            span={segment(
              preview,
              undefined,
              first < 0 ? view.index : first + 1,
            )}
          />
          <div className="fx-choices">
            {Object.entries(styles).map(([key, value]) => (
              <button
                key={key}
                aria-pressed={!reset && active === key}
                onClick={() => {
                  clear(false);
                  edit({ style: key, locked: v.locked });
                }}
              >
                {t("fx." + key)}
                <small>{value.durationMs} ms</small>
              </button>
            ))}
          </div>
          <p className="hint">{t("fx.scopeHint")}</p>
        </main>
        <section className="fields fx-sidebar">
          <Pick
            label={t("fx.scope")}
            value={scope}
            options={options(
              t,
              ["doc", "pages", "scene", ...(nodes.length ? ["objects"] : [])],
              "fx.",
            )}
            change={(s) => {
              setScope(s);
              edit(read(s));
              includeLocked(false);
              clear(false);
            }}
          />
          {scope === "pages" && (
            <PickMany
              label={t("selectedPages")}
              ids={pages}
              options={doc.slides}
              change={(p) => {
                choose(p);
                includeLocked(false);
                if (p.length === 1) edit(read(scope, p));
              }}
            />
          )}
          {group.length > 1 && protectedCount > 0 && (
            <Check
              label={t("fx.editProtected") + " (" + protectedCount + ")"}
              value={include}
              change={includeLocked}
            />
          )}
          <strong>
            {global || scope === "pages"
              ? (global
                  ? doc.slides.filter((o: Obj) => !o.motionStyle?.locked).length
                  : affected.length) +
                " " +
                t("pages")
              : scope === "scene"
                ? doc.scene.title || request.scene
                : affected.length + " " + t("fx.objects")}
          </strong>
          <Rhythm
            a={v}
            t={t}
            val={{ ...styles[active], ...v }}
            change={change}
          />
          <Field
            label={t("fx.durationMs")}
            value={v.durationMs}
            placeholder={String(styles[active]?.durationMs ?? 280)}
            type="number"
            change={(val) =>
              change({ durationMs: val === "" ? undefined : val })
            }
          />
          <Pick
            label={t("fx.direction")}
            value={v.direction}
            options={[
              ["", t("fx.inherit")],
              ...options(t, ["up", "down", "left", "right"], "fx."),
            ]}
            change={(val) => change({ direction: val || undefined })}
          />
          {scope !== "doc" && (
            <Check
              label={t("motionLock")}
              value={v.locked}
              change={(locked) => {
                if (locked && affected.length === 1) {
                  const page = scope === "pages" ? affected[0] : slide;
                  const inherited =
                    scope === "pages"
                      ? [doc.meta]
                      : scope === "scene"
                        ? [doc.meta, page]
                        : [doc.meta, page, doc.scene];
                  const base: Obj = {};
                  for (const o of inherited)
                    if (o?.motionStyle) Object.assign(base, o.motionStyle);
                  edit({ ...base, ...v, locked });
                  clear(false);
                } else change({ locked });
              }}
            />
          )}
          <button aria-pressed={reset} onClick={() => clear(!reset)}>
            {t("fx.reset")}
          </button>
        </section>
      </div>
    </ToolDialog>
  );
}

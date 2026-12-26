import { useState, type ReactNode } from "react";
import { Deck, type Obj } from "../engine/plan";
import { Pick, items } from "./controls";
import { shortName } from "./children";
import { definitions, submit, type ToolProps } from "./authoring";
import { ToolDialog, usePreview } from "./toolDialog";
import { Preview, segment } from "./motion/preview";
import "./semantic.css";
export const sceneItem = (
  scene_id: string,
  collection: string,
  record: Obj,
) => ({ type: "upsert_scene_item", scene_id, collection, record });
export const dropItem = (scene_id: string, collection: string, id: string) => ({
  type: "delete_scene_item",
  scene_id,
  collection,
  id,
});
export const setScene = (scene_id: string, patch: Obj) => ({
  type: "set_scene",
  scene_id,
  patch,
});
export function useElement(p: ToolProps) {
  const objects = definitions(p.doc.scene);
  const [id, pick] = useState(
    p.request.target || p.request.ids?.[0] || objects[0]?.id || "",
  );
  const o = objects.find((x) => x.id === id);
  const chooser = (
    <Pick
      label={p.t("semFind")}
      value={id}
      options={items(objects, shortName)}
      change={pick}
    />
  );
  return { id, o, objects, chooser };
}
export function Commands({
  p,
  commands,
  children,
  extra,
  after,
  disabled,
  select,
}: {
  p: ToolProps;
  commands: Obj[];
  children: ReactNode;
  extra?: ReactNode;
  after?: () => Promise<unknown>;
  disabled?: boolean;
  select?: string[];
}) {
  const { request, t, view } = p;
  const preview = usePreview(p, commands, request.scene, !disabled);
  const [step, seek] = useState(view.index);
  const plan = preview.plan ?? view.plan;
  const idx = Math.min(step, plan.steps.length);
  return (
    <ToolDialog
      tool={p}
      wide
      action="semApply"
      apply={async () => {
        if (after) await after();
        else await submit(p, commands, select);
      }}
      disabled={
        !!disabled ||
        preview.pending ||
        !!preview.problem ||
        (!commands.length && !after)
      }
      reason={preview.problem}
    >
      <div className="author-grid sem-work">
        <div className="fields">{children}</div>
        <div className="fields preview-field">
          <Preview tool={p} plan={plan} span={segment(plan, undefined, idx)} />
          {!!plan.steps.length && (
            <Pick
              label={t("semPreview")}
              options={[
                ["0", t("base")],
                ...plan.document.steps.map((s, i): [string, string] => [
                  String(i + 1),
                  i + 1 + " · " + (s.title || s.id),
                ]),
              ]}
              value={String(idx)}
              change={(v) => seek(Number(v))}
            />
          )}
          {extra}
        </div>
      </div>
    </ToolDialog>
  );
}
export function currentFrame(p: ToolProps) {
  return new Deck(p.view.plan).sample(p.view.index, Infinity).state;
}
export function Impact({
  p,
  objects = [],
  pages = 1,
  instances = 0,
  steps,
}: {
  p: ToolProps;
  objects?: string[];
  pages?: number;
  instances?: number;
  steps?: number;
}) {
  const { t, doc } = p;
  const ops = (doc.scene.steps as Obj[])
    .flatMap((s) => [...s.ops, ...(s.motion ?? [])])
    .filter(
      (o) =>
        objects.includes(o.targetId) ||
        o.targets?.some((id: string) => objects.includes(id)),
    );
  return (
    <section className="sem-impact">
      <b>{t("semImpact")}</b>
      <div>
        {[
          [pages, "semPages"],
          [steps ?? doc.scene.steps.length, "semSteps"],
          [instances, "semInstances"],
          [ops.length, "semRetain"],
        ].map(([count, key]) => (
          <span key={key}>
            {t(key as string)} <b>{count}</b>
          </span>
        ))}
      </div>
    </section>
  );
}
export const cleanText = (value: string) =>
  String(value ?? "").replace(/<[^>]*>/g, "");
export const escapeText = (v: string) =>
  v.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
export const stepItems = (s: Obj) =>
  items(
    s.steps,
    (v: Obj) => String(s.steps.indexOf(v) + 1) + " · " + (v.title || v.id),
  );
export const has = (d: Obj, k: string) =>
  Object.prototype.hasOwnProperty.call(d, k);
export const fieldLabel = (t: ToolProps["t"], key: string) => {
  const names: Obj = {
    "style.bg": "fill",
    "style.color": "color",
    "style.fontSize": "fontSize",
    content: "semContent",
    text: "semContent",
    label: "semContent",
    w: "width",
    h: "height",
  };
  return t(names[key] ?? key);
};

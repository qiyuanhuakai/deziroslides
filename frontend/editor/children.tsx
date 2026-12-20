import { useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { uid, record, type ToolProps } from "./authoring";
import { type Obj } from "../engine/plan";
import { endpoints } from "../engine/stages";
import { ToolDialog, usePreview } from "./toolDialog";
import { Tryout } from "./simulation";
import { Check } from "./dataset";
import { Field, Pick, items } from "./controls";
import { IconButton } from "./toolbar";
import { send } from "../bridge";

export const sceneChange = (scene_id: string, patch: Obj) => ({
  type: "set_scene",
  scene_id,
  patch,
});
export function shortName(o: Obj) {
  const text = String(
    o.title || o.name || o.content || o.text || o.alt || o.caption || "",
  )
    .replace(/<[^>]*>/g, "")
    .trim()
    .slice(0, 45);
  return text || o.id;
}
export function sceneName(doc: Obj, o: Obj) {
  return (
    o.title || doc.slides.find((s: Obj) => s.sceneId === o.id)?.title || o.id
  );
}
export function pickScene(doc: Obj, list: Obj[], t: ToolProps["t"]) {
  return items(
    list,
    (s) => (s.slideId ? t("page") : t("subscene")) + " · " + sceneName(doc, s),
  );
}
export const choices = (doc: Obj) =>
  doc.scenes.filter((s: Obj) => !s.slideId && s.id !== doc.scene.id) as Obj[];
function openEvent(id: string, target: string, sceneId: string) {
  return {
    id,
    on: { type: "activate", elementId: target },
    actions: [{ type: "openScene", sceneId, returnPolicy: "restore" }],
  };
}
export function SceneLibrary(tool: ToolProps) {
  const { doc, t, view, request } = tool;
  const scenes: Obj[] = doc.scenes;
  const [fresh, newID] = useState("");
  const [entry] = useState(() => uid("event"));
  const [id, choose] = useState(request.scene);
  const [title, rename] = useState<string>(doc.scene.title ?? "");
  const [extra, supplement] = useState(!!doc.scene.supplement);
  const [remove, del] = useState(false);
  const target = request.ids?.[0];
  const [link, attach] = useState(!!target);
  const row = scenes.find((s) => s.id === id);
  const selected = fresh || id;
  const isRoot = !fresh && !!row?.slideId;
  const current = selected === request.scene;
  const edit: Obj = { title: title.trim(), supplement: extra };
  const add = (seed: string) => {
    newID(seed);
    del(false);
    supplement(false);
    rename(t("sceneDraft"));
  };
  const pick = (key: string) => {
    const o = scenes.find((s) => s.id === key)!;
    choose(key);
    newID("");
    rename(o.title ?? "");
    supplement(!!o.supplement);
    del(false);
  };
  const refs = scenes
    .filter(
      (s) =>
        s.opens?.includes(id) || s.views?.some((v: Obj) => v.sceneId === id),
    )
    .map((s) => sceneName(doc, s));
  for (const group of doc.links ?? [])
    if (endpoints(group).some((p) => p.sceneId === id))
      refs.push(group.title || group.id);
  const from =
    view.navigator?.trail?.[0]?.id ??
    doc.slides.find((s: Obj) => s.id === view.navigator?.current)?.sceneId;
  const commands: Obj[] = [];
  if (fresh) {
    commands.push(
      record("scenes", {
        id: fresh,
        ...edit,
        base: { elements: [] },
        steps: [],
      }),
    );
    if (target && link)
      commands.push({
        type: "upsert_scene_item",
        scene_id: request.scene,
        collection: "events",
        record: openEvent(entry, target, fresh),
      });
  } else if (remove)
    commands.push({ type: "delete_record", collection: "scenes", id });
  else if (
    !isRoot &&
    (edit.title !== (row?.title ?? "") || !!row?.supplement !== extra)
  )
    commands.push(sceneChange(id, edit));
  const focus = remove ? (current ? from : request.scene) : selected;
  const preview = usePreview(tool, commands, focus);
  return (
    <ToolDialog
      tool={tool}
      wide
      action={remove ? "delete" : current ? "apply" : "sceneOpen"}
      disabled={
        preview.pending || !!preview.problem || (!!fresh && !title.trim())
      }
      reason={preview.problem}
      apply={() =>
        send("page.commands", {
          revision: request.revision,
          scene: request.scene,
          commands,
          focus_scene: focus,
        }).then(tool.close)
      }
    >
      <div className="author-grid">
        <div className="fields child-scenes">
          <Pick
            label={t("sceneChoose")}
            value={fresh ? "" : id}
            options={[
              ...(fresh ? [["", t("sceneNew")] as [string, string]] : []),
              ...pickScene(doc, scenes, t),
            ]}
            change={(k) => k && pick(k)}
          />
          <div className="panel-line">
            <button data-create="scene" onClick={() => add(uid("detail"))}>
              <Plus />
              {t("sceneNew")}
            </button>
            {!fresh && !isRoot && !refs.length && (
              <IconButton
                label={t("sceneRemove")}
                active={remove}
                onClick={() => del(!remove)}
              >
                <Trash2 />
              </IconButton>
            )}
          </div>
          {!isRoot && !remove && (
            <>
              <Field label={t("sceneTitle")} value={title} change={rename} />
              {fresh && target && (
                <Check label={t("sceneAttach")} value={link} change={attach} />
              )}
              <Check
                label={t("sceneExtra")}
                value={extra}
                change={supplement}
              />
            </>
          )}
          {remove ? (
            <span className="problem">
              {t("sceneRemove")} · {title || id}
            </span>
          ) : (
            !fresh && (
              <p>
                {row?.elements.length ?? 0} {t("sceneCount")} ·{" "}
                {row?.steps.length ?? 0} {t("step")}
              </p>
            )
          )}
          {!fresh && refs.length > 0 && (
            <div className="hint">
              {t("sceneUses")} · {refs.join(" / ")}
              <br />
              {t("sceneRefHint")}
            </div>
          )}
          <p className="hint">
            {t(fresh ? "sceneEmptyTip" : "sceneEditorTip")}
          </p>
        </div>
        <Tryout tool={tool} plan={preview.plan} readOnly />
      </div>
    </ToolDialog>
  );
}

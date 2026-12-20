import { call, send, type View } from "../bridge";
import type { Obj } from "../engine/plan";

export type Request = {
  kind: string;
  revision: number;
  scene: string;
  ids?: string[];
  target?: string;
  extra?: Obj;
};
export type ToolProps = {
  view: View;
  request: Request;
  doc: Obj;
  close: () => void;
  t: (k: string) => string;
};
export const uid = (kind: string) =>
  kind +
  "_" +
  Array.from(crypto.getRandomValues(new Uint8Array(8)), (x) =>
    x.toString(16).padStart(2, "0"),
  ).join("");
export const record = (collection: string, record: Obj) => ({
  type: "upsert_record",
  collection,
  record,
});
export const patch = (scene_id: string, element_id: string, patch: Obj) => ({
  type: "update_content",
  scene_id,
  element_id,
  patch,
});
export function tool(kind: string, target?: string, extra?: Obj) {
  window.dispatchEvent(
    new CustomEvent("open-tool", { detail: { kind, target, extra } }),
  );
}
export function definitions(scene: Obj): Obj[] {
  return [
    ...scene.base.elements,
    ...scene.steps.flatMap((s: Obj) =>
      s.ops
        .filter((o: Obj) => o.action === "create")
        .map((o: Obj) => o.element),
    ),
  ];
}
export function submit(
  { request, close }: ToolProps,
  commands: Obj[],
  select?: string[],
  focus?: string,
  step?: string,
) {
  return send("page.commands", {
    revision: request.revision,
    scene: request.scene,
    commands,
    select,
    focus,
    step,
  }).then(close);
}
export function createOrEdit(
  { view, doc, request }: ToolProps,
  element: Obj,
  edit: boolean,
) {
  const scene_id = request.scene,
    step = doc.scene.steps[view.index - 1],
    id = element.id;
  if (!step || view.scope === "global")
    return edit
      ? patch(scene_id, id, { ...element, id: undefined })
      : { type: "create_base_element", scene_id, element };
  if (!edit && view.scope === "step-only") throw Error("tempCreate");
  const created = step.ops.find((op: Obj) => op.element?.id === id);
  if (edit && created && view.scope === "from-step")
    return patch(scene_id, id, { ...element, id: undefined });
  const set = { ...element, id: undefined, type: undefined, role: undefined };
  const type = "insert_op",
    step_id = step.id,
    after_op_id = step.ops.at(-1)?.op_id ?? null;
  const op_id = uid("op");
  if (edit) {
    const last = step.ops.findLast(
      (op: Obj) =>
        op.targetId === id &&
        op.action === "update" &&
        (op.scope ?? "from-step") === view.scope,
    );
    if (last)
      return {
        type: "update_op",
        scene_id,
        step_id,
        op_id: last.op_id,
        patch: { set },
      };
    return {
      type,
      scene_id,
      step_id,
      after_op_id,
      op: {
        op_id,
        action: "update",
        scope: view.scope,
        targetId: id,
        set,
        anim: { type: "morph", duration: 260 },
      },
    };
  }
  return {
    type,
    scene_id,
    step_id,
    after_op_id,
    op: { op_id, action: "create", element, anim: { type: "fade" } },
  };
}
export function encodeBytes(bytes: Uint8Array) {
  let text = "";
  for (let at = 0; at < bytes.length; at += 16384)
    text += String.fromCharCode(...bytes.subarray(at, at + 16384));
  return btoa(text);
}
export async function importImage(file: File) {
  const data = new Uint8Array(await file.arrayBuffer());
  return call<Obj>("ImportAsset", file.name, file.type, "", encodeBytes(data));
}
export function imageURL(asset: Obj) {
  return "data:" + asset.mediaType + ";base64," + asset.data;
}
export function reorder<T>(rows: T[], index: number, to: number) {
  if (to < 0 || to >= rows.length) return rows;
  const copy = [...rows];
  const [item] = copy.splice(index, 1);
  copy.splice(to, 0, item);
  return copy;
}

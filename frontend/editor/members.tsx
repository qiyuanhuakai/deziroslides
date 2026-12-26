import { useState, type ReactNode } from "react";
import type { Obj } from "../engine/plan";
import { type ToolProps, uid } from "./authoring";
import { Field, Pick, items } from "./controls";
import { Check } from "./dataset";
import { shortName } from "./children";
import { EntryBar } from "./expression";
import { Commands, Impact, stepItems } from "./semanticTools";

export function MemberEditor({
  p,
  header,
}: {
  p: ToolProps;
  header: ReactNode;
}) {
  const { doc, request, t } = p;
  const all: Obj[] = doc.scene.base.elements.filter(
    (o: Obj) => !["edge", "group"].includes(o.type),
  );
  const selected = all.filter((o) => request.ids?.includes(o.id));
  const relations: Obj[] = (doc.scene.relations ?? []).filter(
    (r: Obj) => r.type === "arrange" && r.params?.memberLayout,
  );
  const group = relations.find((r) =>
    selected.some((o) => o.id === r.targetId || o.id === r.sourceId),
  )?.sourceId;
  const anchors = all.filter((o) => relations.some((r) => r.sourceId === o.id));
  const [anchor, choose] = useState(
    group ?? (selected.length > 0 ? "" : (anchors[0]?.id ?? "")),
  );
  const inUse = new Set(
    relations
      .filter((r) => r.sourceId !== anchor)
      .flatMap((r) => [r.targetId, r.sourceId]),
  );
  const avail = all.filter((o) => !inUse.has(o.id));
  const current = relations
    .filter((r) => r.sourceId === anchor)
    .sort((a, b) => a.params.index - b.params.index);
  const object = (id: string) => avail.find((o) => o.id === id);
  const picked = selected.filter((o) => object(o.id));
  const initial = anchor
    ? [anchor, ...current.map((r) => r.targetId)]
        .map(object)
        .filter((a): a is Obj => !!a)
    : picked.length
      ? picked
      : avail.slice(0, 2);
  return (
    <EditGroup
      key={anchor}
      {...{ p, anchor, initial, avail }}
      params={current[0]?.params ?? {}}
      header={
        <>
          {header}
          {!!anchors.length && (
            <Pick
              label={t("membersGroup")}
              options={[["", t("membersNew")], ...items(anchors, shortName)]}
              value={anchor}
              change={choose}
            />
          )}
        </>
      }
    />
  );
}

function EditGroup({
  p,
  header,
  anchor,
  initial,
  avail,
  params,
}: {
  p: ToolProps;
  header: ReactNode;
  anchor: string;
  initial: Obj[];
  avail: Obj[];
  params: Obj;
}) {
  const { doc, t, request } = p;
  const [rows, save] = useState<Obj[]>(() =>
    initial.map((o) => ({ id: o.id })),
  );
  const [i, choose] = useState(0),
    [id, pick] = useState("");
  const [del, remove] = useState(false);
  const [cols, columns] = useState(params.columns ?? 3);
  const [gap, setGap] = useState(params.gap ?? 16),
    [dy, setDY] = useState(params.rowGap ?? 16);
  const [step, seek] = useState(""),
    [delay, stagger] = useState(60);
  const object = (v: Obj) => avail.find((o) => o.id === (v.copy_from ?? v.id));
  const name = (v: Obj) =>
    (v.copy_from ? t("membersCopy") + " · " : "") +
    (object(v) ? shortName(object(v)!) : v.id);
  const leader = rows[0] && object(rows[0]);
  const choices = avail.filter(
    (o) =>
      (!leader || leader.parentId === o.parentId) &&
      !rows.some((r) => r.id === o.id),
  );
  const next = choices.find((o) => o.id === id) ?? choices[0];
  const removed = anchor
    ? initial.filter((o) => !rows.some((r) => r.id === o.id))
    : [];
  const commands = [
    {
      type: "sync_members",
      scene_id: request.scene,
      ...(anchor ? { anchor_id: anchor } : {}),
      members: rows,
      columns: cols,
      gap,
      row_gap: dy,
      ...(step ? { step_id: step, stagger_ms: delay } : {}),
      ...(del ? { remove_ids: removed.map((o) => o.id) } : {}),
    },
  ];
  const ids = rows.map((o) => o.id);
  return (
    <Commands
      p={p}
      commands={commands}
      disabled={
        rows.length < (anchor ? 1 : 2) ||
        !cols ||
        gap === "" ||
        dy === "" ||
        (!!step && String(delay) === "")
      }
      select={ids}
      extra={<Impact p={p} objects={[...ids, ...removed.map((o) => o.id)]} />}
    >
      {header}
      <p>{t("membersIntro")}</p>
      {!!rows.length && (
        <EntryBar
          label={t("membersOne")}
          rows={rows}
          i={i}
          choose={choose}
          save={save}
          name={name}
          ordered
          t={t}
          create={() => ({
            id: uid("member"),
            copy_from: rows[i].copy_from ?? rows[i].id,
          })}
        />
      )}
      {!!choices.length && (
        <div className="sem-param">
          <Pick
            label={t("membersExisting")}
            value={next.id}
            options={items(choices, shortName)}
            change={pick}
          />
          <button
            onClick={() => {
              save([...rows, { id: next.id }]);
              choose(rows.length);
            }}
          >
            {t("add")}
          </button>
        </div>
      )}
      <div className="sem-switch">
        <button onClick={() => columns(Math.max(1, rows.length))}>
          {t("membersRow")}
        </button>
        <button onClick={() => columns(1)}>{t("membersColumn")}</button>
        <Field
          type="number"
          min={1}
          max={512}
          step={1}
          label={t("columns")}
          value={cols}
          change={columns}
        />
      </div>
      <div className="pair">
        <Field
          type="number"
          min={0}
          label={t("membersX")}
          value={gap}
          change={setGap}
        />
        <Field
          type="number"
          min={0}
          label={t("membersY")}
          value={dy}
          change={setDY}
        />
      </div>
      {!!doc.scene.steps.length && (
        <Pick
          label={t("membersEntry")}
          value={step}
          options={[["", t("membersKeep")], ...stepItems(doc.scene)]}
          change={seek}
        />
      )}
      {step && (
        <Field
          type="number"
          min={0}
          max={1000}
          step={1}
          label={t("fx.staggerMs")}
          value={delay}
          change={stagger}
        />
      )}
      {!!removed.length && (
        <>
          <p>
            {t("membersDetached")} · {removed.map(shortName).join(" / ")}
          </p>
          <Check label={t("membersDelete")} value={del} change={remove} />
        </>
      )}
    </Commands>
  );
}

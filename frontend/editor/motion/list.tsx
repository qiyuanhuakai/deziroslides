import { useRef, useState } from "react";
import {
  ArrowDown,
  ArrowUp,
  Check,
  Copy,
  EyeOff,
  GripVertical,
  Lock,
  LockOpen,
  Magnet,
  Paintbrush,
  Play,
  Trash2,
  Volume2,
  VolumeX,
} from "lucide-react";
import { actions } from "../../engine/motion/types";
import type { Plan, Obj } from "../../engine/plan";
import { desc, label, defaults, type Row, planSteps } from "./model";
import { IconButton } from "../toolbar";
import { Field } from "../controls";
import { uid, reorder, type ToolProps } from "../authoring";
import { segment } from "./preview";
let brush: Row["action"] | undefined;
export function AnimationList({
  tool,
  list,
  objects,
  plan,
  advanced,
  ids,
  targets,
  choose,
  change,
  preview,
}: {
  tool: ToolProps;
  list: Row[];
  objects: Obj[];
  plan: Plan;
  advanced: boolean;
  ids: string[];
  targets: string[];
  choose: (v: string[]) => void;
  change: (v: Row[]) => void;
  preview: (id: string) => void;
}) {
  const {
    t,
    doc,
    view: {
      prefs: { language },
    },
  } = tool;
  const head = useRef<HTMLDivElement>(null);
  const [band, box] = useState<Obj>();
  const origin = useRef<{ x: number; y: number } | undefined>(undefined);
  const [paint, on] = useState(!!brush);
  const [speed, speedTo] = useState(1);
  const selection = list.filter((r) => ids.includes(r.action.id)),
    row = selection[0];
  const a = row?.action;
  const steps = planSteps(list);
  const indices = new Map(
    steps.flatMap((s, i) => s.actions.map((a) => [a.id, i + 1] as const)),
  );
  function modify(fn: (r: Row) => Row) {
    change(list.map((r) => (selection.includes(r) ? fn(r) : r)));
  }
  function move(i: number, to: number) {
    if (
      !list[i] ||
      !list[to] ||
      i === to ||
      list[i].action.locked ||
      list[to].action.locked
    )
      return;
    if (list[i].step !== list[to].step && (list[i].fixed || list[to].fixed))
      return;
    const moved = reorder(list, i, to);
    change(moved);
  }
  const spans = list.map((r) => segment(plan, r.action.id, 0));
  const max = Math.max(1, ...spans.map((s) => s.end));
  const toggle = (id: string, multiple: boolean) => {
    if (multiple)
      choose(ids.includes(id) ? ids.filter((k) => k !== id) : [...ids, id]);
    else choose([id]);
  };
  function start(e: React.PointerEvent<HTMLDivElement>) {
    if (!advanced || (e.target as Element).closest("button") || e.button !== 0)
      return;
    const root = head.current!,
      rect = root.getBoundingClientRect();
    origin.current = {
      x: e.clientX - rect.x + root.scrollLeft,
      y: e.clientY - rect.y + root.scrollTop,
    };
    root.setPointerCapture(e.pointerId);
  }
  function drag(e: React.PointerEvent<HTMLDivElement>) {
    const o = origin.current;
    if (!o) return;
    const root = head.current!,
      rect = root.getBoundingClientRect();
    const x = e.clientX - rect.x + root.scrollLeft,
      y = e.clientY - rect.y + root.scrollTop;
    const area = {
      left: Math.min(x, o.x),
      top: Math.min(y, o.y),
      width: Math.abs(o.x - x),
      height: Math.abs(o.y - y),
    };
    box(area);
    choose(
      [...root.querySelectorAll<HTMLElement>("[data-cue]")]
        .filter((el) => {
          const r = el.getBoundingClientRect();
          return (
            r.right - rect.x + root.scrollLeft >= area.left &&
            r.left - rect.x + root.scrollLeft <= area.left + area.width &&
            r.bottom - rect.y + root.scrollTop >= area.top &&
            r.top - rect.y + root.scrollTop <= area.top + area.height
          );
        })
        .map((el) => el.dataset.cue!),
    );
  }
  function finish() {
    origin.current = undefined;
    box(undefined);
  }
  const lane = (r: Row) => {
    const k = actions[r.action.kind]?.group;
    return k === "camera" || k === "layout" || k === "effects"
      ? t("mg." + k)
      : desc(objects.find((o) => o.id === r.action.targets[0])) || t("mg." + k);
  };
  const sorted = list.map((r, i) => ({ r, i, l: lane(r) }));
  if (advanced) sorted.sort((a, b) => a.l.localeCompare(b.l) || a.i - b.i);
  return (
    <>
      <div className="float fx-actions">
        <IconButton
          label={t("motionPreview")}
          disabled={!a}
          onClick={() => preview(a.id)}
        >
          <Play />
        </IconButton>
        <IconButton
          label={t("motionUp")}
          disabled={!row || list.indexOf(row) === 0 || a.locked}
          onClick={() => move(list.indexOf(row), list.indexOf(row) - 1)}
        >
          <ArrowUp />
        </IconButton>
        <IconButton
          label={t("motionDown")}
          disabled={!row || list.indexOf(row) === list.length - 1 || a.locked}
          onClick={() => move(list.indexOf(row), list.indexOf(row) + 1)}
        >
          <ArrowDown />
        </IconButton>
        <IconButton
          label={t("motionCopy")}
          disabled={!row}
          onClick={() => {
            const copies = selection.map((r) => ({
              ...r,
              step: uid("anim"),
              fixed: false,
              action: {
                ...r.action,
                id: uid("fx"),
                trigger: "click" as const,
                at: undefined,
                locked: false,
              },
            }));
            change([...list, ...copies]);
            choose(copies.map((r) => r.action.id));
          }}
        >
          <Copy />
        </IconButton>
        <IconButton
          active={paint}
          label={t(paint ? "motionBrushOn" : "motionBrush")}
          disabled={paint ? !targets.length : !a}
          onClick={() => {
            if (brush) {
              const next = {
                ...brush,
                id: uid("fx"),
                targets,
                at: undefined,
                partKey: undefined,
                locked: false,
                trigger: "click" as const,
              };
              change([
                ...list,
                {
                  action: next,
                  step: uid("anim"),
                  name: label(next.kind, language),
                },
              ]);
              choose([next.id]);
              brush = undefined;
              on(false);
            } else {
              brush = a;
              on(true);
            }
          }}
        >
          <Paintbrush />
        </IconButton>
        <IconButton
          label={t("motionLock")}
          active={!!a?.locked}
          disabled={!a}
          onClick={() => {
            modify((r) => {
              if (a.locked)
                return { ...r, action: { ...r.action, locked: false } };
              const v = defaults(
                doc,
                objects.find((o) => o.id === r.action.targets[0]),
                r.action,
              );
              return { ...r, action: { ...r.action, ...v, locked: true } };
            });
          }}
        >
          {a?.locked ? <Lock /> : <LockOpen />}
        </IconButton>
        {advanced && (
          <>
            <IconButton
              label={t("fx.muted")}
              active={a?.muted}
              disabled={!a || a.locked}
              onClick={() =>
                modify((r) =>
                  r.action.locked
                    ? r
                    : { ...r, action: { ...r.action, muted: !a.muted } },
                )
              }
            >
              {a?.muted ? <VolumeX /> : <Volume2 />}
            </IconButton>
            <IconButton
              label={t("fx.solo")}
              active={a?.solo}
              disabled={!a || a.locked}
              onClick={() =>
                modify((r) =>
                  r.action.locked
                    ? r
                    : { ...r, action: { ...r.action, solo: !a.solo } },
                )
              }
            >
              <EyeOff />
            </IconButton>
            <IconButton
              label={t("fx.align")}
              disabled={selection.length < 2}
              onClick={() => {
                const first = spans[list.indexOf(row)];
                modify((r) =>
                  r.action.locked
                    ? r
                    : {
                        ...r,
                        action: {
                          ...r.action,
                          trigger: r === row ? r.action.trigger : "with",
                          delayMs: 0,
                          at: first.start,
                        },
                      },
                );
              }}
            >
              <Magnet />
            </IconButton>
          </>
        )}
        <IconButton
          label={t("motionRemove")}
          disabled={!a || a.locked}
          onClick={() => {
            change(
              list.filter((r) => r.action.locked || !selection.includes(r)),
            );
            choose([]);
          }}
        >
          <Trash2 />
        </IconButton>
      </div>
      {paint && (
        <button
          onClick={() => {
            brush = undefined;
            on(false);
          }}
        >
          {t("motionBrushOn")}
        </button>
      )}
      {advanced && selection.length > 1 && (
        <div className="fx-row">
          <span>
            {t("fx.batch")} · {selection.length}
          </span>
          <Field
            type="number"
            label={t("fx.speed")}
            min={0.01}
            max={100}
            step={0.1}
            value={speed}
            change={speedTo}
          />
          <IconButton
            label={t("apply")}
            onClick={() =>
              modify((r) =>
                r.action.locked
                  ? r
                  : { ...r, action: { ...r.action, speed: +speed } },
              )
            }
          >
            <Check />
          </IconButton>
        </div>
      )}
      {!list.length && <p className="hint">{t("motionEmpty")}</p>}
      <div
        className={"fx-list" + (advanced ? " fx-track" : "")}
        ref={head}
        onPointerDown={start}
        onPointerMove={drag}
        onPointerUp={finish}
        onPointerCancel={finish}
      >
        {sorted.map(({ r, i, l }, idx) => {
          const { action: v } = r,
            span = spans[i];
          return (
            <div key={v.id} className="fx-strip">
              {advanced && sorted[idx - 1]?.l !== l && (
                <small className="fx-lane">{l}</small>
              )}
              <div className="fx-bar">
                <button
                  type="button"
                  data-cue={v.id}
                  draggable={!v.locked}
                  aria-pressed={ids.includes(v.id)}
                  className={"fx-item " + (v.muted ? "muted" : "")}
                  title={l + " · " + label(v.kind, language) + " · " + r.name}
                  onClick={(e) => toggle(v.id, e.shiftKey || e.ctrlKey)}
                  onDoubleClick={() => preview(v.id)}
                  onDragStart={(e) => {
                    e.dataTransfer.setData(
                      "application/x-deziro-effect",
                      String(i),
                    );
                  }}
                  onDragOver={(e) => e.preventDefault()}
                  onDrop={(e) => {
                    e.preventDefault();
                    const j = e.dataTransfer.getData(
                      "application/x-deziro-effect",
                    );
                    if (j !== "") move(+j, i);
                  }}
                >
                  <GripVertical />
                  <b>{indices.get(v.id)}</b>
                  <span>
                    {label(v.kind, language)}
                    {!advanced && <small>{l}</small>}
                  </span>
                  {v.locked ? (
                    <Lock />
                  ) : v.muted ? (
                    <VolumeX />
                  ) : v.solo ? (
                    <EyeOff />
                  ) : null}
                  {!advanced && (
                    <small>{t("fx." + (v.trigger ?? "click"))}</small>
                  )}
                </button>
                {advanced && (
                  <div className="fx-time">
                    <i
                      style={{
                        left: (span.start / max) * 100 + "%",
                        width:
                          Math.max(1, ((span.end - span.start) / max) * 100) +
                          "%",
                      }}
                    />
                    <span>
                      {span.start}–{span.end} ms
                    </span>
                  </div>
                )}
              </div>
            </div>
          );
        })}
        {band && <div className="fx-band" style={band} />}
      </div>
      <small>{t(advanced ? "motionAdvancedHelp" : "motionSelectHint")}</small>
    </>
  );
}

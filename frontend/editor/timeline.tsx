import { useState } from "react";
import { ArrowDown, ArrowUp, RotateCcw } from "lucide-react";
import type { Obj, Timeline as Sequence } from "../engine/plan";
import { IconButton } from "./toolbar";
import { ToolDialog, usePreview } from "./toolDialog";
import { definitions, submit, type ToolProps } from "./authoring";
import { Numeric, Pick, Field, options, type Translate } from "./controls";
import { Scrubber } from "./scrubber";
import { send } from "../bridge";
import { atMode, timing, sequenceMove } from "./timing";

function Effect({
  t,
  op,
  update,
  first,
}: {
  t: Translate;
  op: Obj;
  update: (op: Obj) => void;
  first: boolean;
}) {
  const [mode, delay] = atMode(op.at);
  const canDelay = ["at", "delayEnd", "delayStart"].includes(mode);
  const choices = [
    "at",
    "atEnd",
    "delayEnd",
    ...(first ? [] : ["withPrev", "afterPrev", "delayStart"]),
  ];
  const anim = op.anim;
  const easeKeys = [
    "linear",
    "inOutQuad",
    "inCubic",
    "outCubic",
    "outBounce",
    "inOutSine",
    "inOutQuart",
    "outBack",
  ];
  const ease =
    anim?.ease || (op.action === "camera" ? "outCubic" : "inOutQuad");
  if (!easeKeys.includes(ease)) easeKeys.push(ease);
  return (
    <div className="fields">
      <div className="panel-line">
        <Pick
          label={t("startTime")}
          value={mode}
          options={options(t, choices)}
          change={(v) => update({ ...op, at: timing(v, delay) })}
        />
        {canDelay && (
          <Numeric
            min={0}
            step={1}
            label={t(mode === "at" ? "at" : "delayMs")}
            value={delay}
            change={(v) => update({ ...op, at: timing(mode, v) })}
          />
        )}
      </div>
      {anim && (
        <div className="panel-line">
          <Numeric
            label={t("duration")}
            value={
              anim.duration ??
              (
                {
                  fade: 400,
                  slide: 400,
                  scale: 400,
                  flip3d: 600,
                  tilt3d: 600,
                  spawnFrom: 600,
                  camera3d: 800,
                } as Obj
              )[anim.type] ??
              500
            }
            min={0}
            step={1}
            change={(duration) =>
              update({ ...op, anim: { ...anim, duration } })
            }
          />
          <Pick
            label={t("ease")}
            value={ease}
            options={options(t, easeKeys)}
            change={(ease) => update({ ...op, anim: { ...anim, ease } })}
          />
        </div>
      )}
      {["update", "camera", "hide", "show"].includes(op.action) && (
        <Pick
          label={t("scope")}
          value={op.scope ?? "from-step"}
          options={options(t, ["from-step", "step-only"])}
          change={(scope) => update({ ...op, scope })}
        />
      )}
    </div>
  );
}
function label(op: Obj, defs: Map<string, Obj>, t: Translate) {
  const target = op.element || defs.get(op.targetId);
  return (
    (target?.name || target?.id || t("camera")) +
    " · " +
    t(op.anim?.type || op.action)
  );
}
export function Timeline(props: ToolProps) {
  const { request, view, doc, t } = props;
  const initial: Obj[] = doc.scene.steps;
  const [steps, write] = useState(initial);
  const [index, choose] = useState(view.index);
  const [active, select] = useState(0);
  const [jump, seek] = useState<{ ms: number }>();
  const commands =
    steps === initial
      ? []
      : [{ type: "set_scene", scene_id: request.scene, patch: { steps } }];
  const { plan, pending, problem } = usePreview(
    props,
    commands,
    request.scene,
    !!commands.length,
  );
  const current = commands.length ? (plan ?? view.plan) : view.plan;
  const def = new Map(definitions(doc.scene).map((o) => [o.id, o]));
  const row = current.steps[index - 1] as Sequence | undefined;
  const duration = row?.durationMs || 0;
  const step = steps[index - 1];
  const ops: Obj[] = step?.ops || [];
  const selected = ops[active];
  function go(i: number) {
    choose(i);
    select(0);
    seek(undefined);
  }
  function change(values: Obj) {
    write(steps.map((s, i) => (i === index - 1 ? { ...s, ...values } : s)));
  }
  function update(op: Obj) {
    change({ ops: ops.map((o, i) => (i === active ? op : o)) });
  }
  function move(from: number, to: number) {
    if (from === to || from < 0 || from >= ops.length) return;
    change({ ops: sequenceMove(ops, from, to) });
    select(to);
  }
  const viewing = props.request.kind === "pagePreview";
  return (
    <ToolDialog
      tool={props}
      wide
      apply={() =>
        viewing
          ? send("seek", String(index)).then(props.close)
          : submit(props, commands, undefined, undefined, step?.id ?? "")
      }
      disabled={!!(problem || pending)}
      action={viewing ? "goStop" : "apply"}
      secondary={
        !!commands.length && (
          <div className="float">
            <IconButton
              label={t("resetEdits")}
              onClick={() => {
                write(initial);
                go(view.index);
              }}
            >
              <RotateCcw />
            </IconButton>
          </div>
        )
      }
      reason={problem}
    >
      <div className={viewing ? "fields" : "author-grid timeline-grid"}>
        <div className="fields preview-field" aria-busy={pending}>
          <Pick
            label={t("stopPoint")}
            value={String(index)}
            options={[
              ["0", t("base")],
              ...steps.map((s, i): [string, string] => [
                String(i + 1),
                i + 1 + " · " + (s.title || s.id),
              ]),
            ]}
            change={(value) => go(Number(value))}
          />
          <Scrubber
            key={index}
            plan={current}
            index={index}
            t={t}
            jump={jump}
            seek={go}
          />
          {!viewing && step && (
            <Field
              label={t("stepTitle")}
              value={step.title}
              change={(title) => change({ title })}
            />
          )}
        </div>
        {!viewing && (
          <div className="fields">
            {ops.length ? (
              <>
                <div className="panel-line">
                  <strong>{t("arrangeEffects")}</strong>
                  <div className="float">
                    <IconButton
                      label={t("up")}
                      disabled={!active}
                      onClick={() => move(active, active - 1)}
                    >
                      <ArrowUp />
                    </IconButton>
                    <IconButton
                      label={t("down")}
                      disabled={active >= ops.length - 1}
                      onClick={() => move(active, active + 1)}
                    >
                      <ArrowDown />
                    </IconButton>
                  </div>
                </div>
                <div className="track-list">
                  {ops.map((op, k) => {
                    const track = row?.tracks?.find(
                      (row) => row.opId === op.op_id,
                    );
                    const start = track?.start ?? 0,
                      end = track?.end ?? 0;
                    const name = label(op, def, t);
                    return (
                      <button
                        type="button"
                        key={op.op_id}
                        aria-pressed={k === active}
                        draggable
                        title={name}
                        onDragStart={(e) =>
                          e.dataTransfer.setData(
                            "application/x-deziro-track",
                            String(k),
                          )
                        }
                        onDragOver={(e) => e.preventDefault()}
                        onDrop={(e) => {
                          e.preventDefault();
                          const raw = e.dataTransfer.getData(
                            "application/x-deziro-track",
                          );
                          if (raw) move(Number(raw), k);
                        }}
                        onClick={() => {
                          select(k);
                          seek({ ms: (start + end) / 2 });
                        }}
                      >
                        <span>{name}</span>
                        <small>
                          {start}–{end} ms
                        </small>
                        <i>
                          <b
                            style={{
                              left: (start / (duration || 1)) * 100 + "%",
                              width:
                                ((end - start) / (duration || 1)) * 100 + "%",
                            }}
                          />
                        </i>
                      </button>
                    );
                  })}
                </div>
                {selected && (
                  <Effect
                    key={selected.op_id}
                    op={selected}
                    t={t}
                    update={update}
                    first={!active}
                  />
                )}
                <p className="hint">{t("dragEffects")}</p>
              </>
            ) : (
              <p className="hint">
                {t(step ? "noMotion" : "baseTimelineHelp")}
              </p>
            )}
          </div>
        )}
      </div>
    </ToolDialog>
  );
}

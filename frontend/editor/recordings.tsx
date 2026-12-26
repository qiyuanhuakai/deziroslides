import { useEffect, useState } from "react";
import {
  Circle,
  Video,
  Mic,
  Play,
  RotateCcw,
  Trash2,
  Unlink,
  Lock,
} from "lucide-react";
import { Bridge } from "../generated";
import { type Obj } from "../engine/plan";
import { tool, type ToolProps } from "./authoring";
import { Dialog } from "./dialog";
import { Check } from "./dataset";
import { IconButton } from "./toolbar";
import "./recordings.css";

function time(ms: number) {
  const s = Math.max(0, ms || 0) / 1000;
  return Math.floor(s / 60) + ":" + (s % 60).toFixed(1).padStart(4, "0");
}

export function Recordings({ t, request, view, close }: ToolProps) {
  const [data, set] = useState<Obj>({ revision: request.revision, takes: [] });
  const [busy, block] = useState(true);
  const [warning, warn] = useState("");
  const [title, name] = useState("");
  const [cut, allow] = useState(false);
  const [sound, listen] = useState(false);
  const [choose, pick] = useState("");
  const [fix, repair] = useState("");
  const [confirm, ask] = useState("");
  const [saved, changed] = useState(false);
  const draft = data.draft,
    list: Obj[] = data.takes;
  const take: Obj | undefined = list.find((x) => x.id === choose) || list[0];
  const playSound = (v: Obj) => sound && v.voice;
  async function act(action: string, args: Obj = {}) {
    warn("");
    block(true);
    ask("");
    try {
      const info: Obj = await Bridge.recordings(
        data.revision,
        action,
        JSON.stringify(args),
      );
      if (info.launched) {
        if (["start", "current", "retake"].includes(action)) close();
        return;
      }
      set(info);
      repair("");
      allow(false);
      listen(false);
      if (info.draft)
        name(info.draft.title || t("recNew") + " " + (info.takes.length + 1));
      if (action === "save") {
        name("");
        pick(draft?.prior || args.id);
      }
      changed(!["list", "discard"].includes(action));
    } catch (e) {
      const code = String(e).match(/[A-Z][A-Z_]{3,}/)?.[0] || "";
      warn(code === "CONFLICT" ? t("recIncompatible") : t(code) || String(e));
    } finally {
      block(false);
    }
  }
  useEffect(() => {
    void act("list");
  }, []);
  const problem = (v: Obj) => !!v.issue || v.visits.some((x: Obj) => x.issue);
  const listenTo = (
    <Check label={t("recSounds")} value={sound} change={listen} />
  );
  const remove = (k: string, label: string, params: Obj) => {
    const code = k + (params.visit || params.id);
    return confirm === code ? (
      <span className="rec-buttons float">
        <button className="danger" onClick={() => act(k, params)}>
          {t(label)}
        </button>
        <button onClick={() => ask("")}>{t("cancel")}</button>
      </span>
    ) : (
      <IconButton disabled={busy} label={t(label)} onClick={() => ask(code)}>
        <Trash2 />
      </IconButton>
    );
  };
  const visits = (row: Obj, review: boolean) => (
    <ol className="rec-list">
      {row.visits.map((v: Obj, i: number) => (
        <li key={v.id}>
          <span className="rec-number">{String(i + 1).padStart(2, "0")}</span>
          <div className="rec-caption">
            <b title={v.slideId}>
              {v.page ? v.page + " · " : ""}
              {v.title || v.slideId || v.sceneId}
            </b>
            <small>
              {time(v.startMs)} – {time(v.startMs + v.durationMs)}{" "}
              {v.voice && <Mic size={13} aria-label={t("movieHasVoice")} />}
            </small>
          </div>
          {!review && (
            <div className="rec-buttons float">
              <IconButton
                label={t("recTry")}
                disabled={busy || !!v.issue || !!row.issue}
                onClick={() =>
                  act("play", { id: row.id, visit: v.id, voice: playSound(v) })
                }
              >
                <Play />
              </IconButton>
              <IconButton
                label={t("recRestart")}
                disabled={busy || !v.canRetake || !!row.issue}
                onClick={() => act("retake", { id: row.id, visit: v.id })}
              >
                <RotateCcw />
              </IconButton>
              {v.issue && v.targets?.length > 0 && (
                <IconButton
                  label={t("recRebind")}
                  disabled={busy}
                  onClick={() => repair(fix === v.id ? "" : v.id)}
                >
                  <Unlink />
                </IconButton>
              )}
              {remove("clearVisit", "recRemove", { id: row.id, visit: v.id })}
            </div>
          )}
          {v.issue && <div className="rec-warning">{t(v.issue)}</div>}
          {fix === v.id && (
            <form
              className="rec-repair float"
              onSubmit={(e) => {
                e.preventDefault();
                const fd = new FormData(e.currentTarget);
                void act("rebind", {
                  id: row.id,
                  visit: v.id,
                  stepId: fd.get("step"),
                  index: Number(fd.get("target")),
                });
              }}
            >
              <label>
                {t("recOld")}
                <select name="step">
                  {v.oldSteps.map((s: string) => (
                    <option value={s} key={s}>
                      {s || t("recBegin")}
                    </option>
                  ))}
                </select>
              </label>
              <label>
                {t("recTarget")}
                <select name="target" required defaultValue="">
                  <option value="" disabled>
                    —
                  </option>
                  {v.targets.map((x: Obj) => (
                    <option key={x.index} value={x.index}>
                      {x.step} · {x.stepId || t("recBegin")}
                    </option>
                  ))}
                </select>
              </label>
              <button type="submit" disabled={busy}>
                {t("recRebind")}
              </button>
            </form>
          )}
        </li>
      ))}
    </ol>
  );
  return (
    <Dialog
      view={view}
      title={t("recordings")}
      wide
      close={() => !busy && close()}
      footer={
        <>
          {warning && (
            <span role="alert" className="rec-warning">
              {warning}
            </span>
          )}
          {!warning && saved && <small role="status">{t("recSaved")}</small>}
          {draft ? (
            <>
              {remove("discard", "recDiscard", { id: draft.id })}
              <button
                className="primary"
                disabled={busy || !!draft.issue || (draft.cut && !cut)}
                onClick={() =>
                  act("save", { id: draft.id, title, allowCut: cut })
                }
              >
                {t(draft.retake ? "recReplace" : "recCommit")}
              </button>
            </>
          ) : (
            <button disabled={busy} onClick={close}>
              {t("close")}
            </button>
          )}
        </>
      }
    >
      <div className="rec-intro">
        <Lock size={16} />
        <span>{t("recPrivate")}</span>
      </div>
      {draft ? (
        <>
          <div className="rec-heading">
            <strong>{t(draft.retake ? "recRetakeDraft" : "recDraft")}</strong>
            <span>{time(draft.durationMs)}</span>
          </div>
          {!draft.retake && (
            <label>
              {t("recTitle")}
              <input
                maxLength={160}
                value={title}
                onChange={(e) => name(e.target.value)}
              />
            </label>
          )}
          <div className="rec-heading float">
            <button
              disabled={busy || problem(draft)}
              onClick={() =>
                act("preview", { id: draft.id, voice: playSound(draft) })
              }
            >
              <Play size={15} />
              {t("recReplay")}
            </button>
            {draft.voice && listenTo}
          </div>
          {draft.warning && (
            <span className="rec-warning">{t(draft.warning)}</span>
          )}
          {draft.issue && <span className="rec-warning">{t(draft.issue)}</span>}
          {draft.cut && (
            <div>
              <b>{t("RECORDING_EXIT_MISMATCH")}</b>
              <Check label={t("recCut")} value={cut} change={allow} />
            </div>
          )}
          {visits(draft, true)}
          {draft.retake && <span className="hint">{t("recDropHint")}</span>}
        </>
      ) : (
        <>
          <div className="rec-heading float">
            <button
              disabled={busy}
              className="primary"
              onClick={() => act("start")}
            >
              <Circle size={14} fill="currentColor" />
              {t("recFromStart")}
            </button>
            <button disabled={busy} onClick={() => act("current")}>
              {t("recFromHere")}
            </button>
          </div>
          {take && (
            <>
              <div className="rec-heading float">
                <select
                  aria-label={t("recTitle")}
                  value={take.id}
                  onChange={(e) => {
                    pick(e.target.value);
                    ask("");
                    repair("");
                    listen(false);
                  }}
                >
                  {list.map((x, i) => (
                    <option key={x.id} value={x.id}>
                      {x.title || t("recNew") + " " + (i + 1)} ·{" "}
                      {time(x.durationMs)}
                    </option>
                  ))}
                </select>
                <button
                  disabled={busy || problem(take)}
                  onClick={() =>
                    act("play", { id: take.id, voice: playSound(take) })
                  }
                >
                  <Play size={15} />
                  {t("recReplay")}
                </button>
                <button
                  disabled={busy || problem(take)}
                  onClick={() =>
                    tool("deliver", undefined, {
                      format: "mp4",
                      movie: { timing: "recording", recording: take.id },
                    })
                  }
                >
                  <Video size={16} /> MP4
                </button>
                {remove("delete", "recDelete", { id: take.id })}
              </div>
              {take.issue && (
                <span className="rec-warning">{t(take.issue)}</span>
              )}
              <div className="rec-heading">
                <b>
                  {t("recVisits")} · {take.visits.length}
                </b>
                {take.voice && listenTo}
              </div>
              {visits(take, false)}
              <span className="hint">{t("recReplayHint")}</span>
            </>
          )}
        </>
      )}
    </Dialog>
  );
}

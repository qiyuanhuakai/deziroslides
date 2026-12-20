import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
} from "react";
import { Deck, size, type Obj, type Plan } from "../engine/plan";
import { Display, replay } from "../engine/display";
import { Scene } from "../engine/scene";
import { sceneDef } from "../engine/journey";
import { duration } from "../engine/stages";
import { message, ToolDialog, usePreview } from "./toolDialog";
import { Pick } from "./controls";
import type { ToolProps } from "./authoring";

// Every change is tested against a new private compilation. Keep simulation
// input separate from the editor revision, selection and playback history.
export function Tryout({
  tool,
  plan,
  simulate,
  stage,
  selected,
  marked,
  onTarget,
  extra,
  readOnly = false,
}: {
  tool: ToolProps;
  plan?: Plan;
  simulate?: Obj;
  stage?: Obj;
  selected?: string;
  marked?: Obj[];
  onTarget?: (id: string, view?: string) => void;
  extra?: React.ReactNode;
  readOnly?: boolean;
}) {
  const { view, t, doc } = tool;
  const host = useRef<HTMLDivElement>(null);
  const [events, send] = useState<Obj[]>([]);
  const [index, seek] = useState(view.index);
  const [issue, error] = useState("");
  const [info, show] = useState<Obj>({});
  const { width, height } = size(plan ?? view.plan);
  const deck = useMemo(() => (plan ? new Deck(plan) : undefined), [plan]);
  const node = useRef<Display>(null);
  const step = Math.min(index, plan?.steps.length ?? 0);
  const push = (event: Obj) => {
    if (events.length >= 100) {
      error(t("simLimit"));
      return;
    }
    send((list) => [...list, event]);
  };
  const reset = () => {
    send([]);
    error("");
  };
  useEffect(reset, [plan]);
  useLayoutEffect(() => {
    if (!deck || !host.current) return;
    const root = host.current;
    const display = (node.current = new Display(
      new Scene(deck, root),
      view.prefs.language,
    ));
    const observe = new ResizeObserver(() =>
      display.resize(root.clientWidth / width),
    );
    observe.observe(root);
    return () => {
      observe.disconnect();
      display.destroy();
      node.current = null;
    };
  }, [deck, view.prefs.language, width]);
  const stageKey = JSON.stringify(stage);
  const markedKey = JSON.stringify(marked);
  useLayoutEffect(() => {
    if (!deck || !node.current) return;
    const display = node.current;
    try {
      const ms = duration(deck.plan, step);
      const state = replay(deck, step, ms, { ...stage, interactions: events });
      const x = state?.explore;
      display.draw(x?.index ?? step, state?.positionMs ?? ms, x, {
        interactive: !readOnly,
      });
      for (const pane of display.painted) {
        for (const [key, node] of pane.scene.nodes)
          node.classList.toggle(
            "preview-pick",
            key === selected ||
              !!marked?.some(
                (p) => p.sceneId === pane.sid && p.elementId === key,
              ),
          );
      }
      display.resize(host.current!.clientWidth / width);
      const text =
        x && (x.stack.length || x.local.sceneId !== tool.request.scene)
          ? [...x.stack.map((f) => f.local.sceneId), x.local.sceneId]
              .map(
                (id) =>
                  sceneDef(deck.plan, id).title ||
                  doc.slides.find((s: Obj) => s.sceneId === id)?.title ||
                  id,
              )
              .join(" › ")
          : "";
      const names: Record<string, string> = Object.fromEntries(
        [
          ...(deck.plan.document.meta["x-variables"] ?? []),
          ...(x ? (sceneDef(deck.plan, x.local.sceneId).variables ?? []) : []),
        ].map((v) => [v.id, v.title || v.id]),
      );
      show({
        text,
        names,
        depth: x?.stack.length,
        vars: { ...x?.shared, ...x?.local.vars },
        stage: x?.local.stageId,
      });
      error(display.issues.map((msg) => message(t, msg)).join(" · "));
    } catch (e) {
      error(message(t, e));
    }
  }, [deck, step, events, selected, stageKey, markedKey, readOnly, width]);
  const hit = (target: EventTarget | null, key?: string) => {
    if (readOnly || !(target instanceof Element)) return;
    const el = target.closest<HTMLElement>("[data-id]");
    const id = el?.dataset.id,
      viewId = target.closest<HTMLElement>("[data-view]")?.dataset.view;
    if (onTarget) {
      if (id) onTarget(id, viewId);
    } else if (
      el?.getAttribute("role") === "button" ||
      target.closest("[data-activate]")
    )
      push({ type: "activate", elementId: id, viewId, key });
  };
  return (
    <div
      className="fields preview-field tryout"
      style={{ "--ratio": width / height } as CSSProperties}
    >
      {extra}
      {plan?.steps.length && !readOnly ? (
        <Pick
          label={t("simulateStep")}
          value={String(step)}
          options={[
            ["0", t("base")],
            ...plan.document.steps.map(
              (s, i) =>
                [String(i + 1), i + 1 + " · " + (s.title || s.id)] as [
                  string,
                  string,
                ],
            ),
          ]}
          change={(v) => {
            seek(Number(v));
            reset();
          }}
        />
      ) : null}
      <div
        ref={host}
        style={{ aspectRatio: width + "/" + height }}
        className="preview-card interactive-card"
        onClick={(e) => hit(e.target)}
        onKeyDown={(e) => {
          if (e.key === "Enter" || e.key === " ") {
            e.preventDefault();
            hit(e.target, e.key);
          }
        }}
      />
      {info.text && <div className="hint scene-readout">{info.text}</div>}
      {!readOnly && !onTarget && (
        <div className="panel-line tryout-actions">
          {simulate && (
            <button type="button" data-sim="run" onClick={() => push(simulate)}>
              {t("simulateRun")}
            </button>
          )}
          {!!info.depth && (
            <button
              type="button"
              data-sim="return"
              onClick={() => push({ type: "return" })}
            >
              {t("simulateBack")}
            </button>
          )}
          <button
            type="button"
            data-sim="reset"
            disabled={!events.length}
            onClick={reset}
          >
            {t("simulateReset")}
          </button>
        </div>
      )}
      {!readOnly && !onTarget && Object.keys(info.vars ?? {}).length > 0 && (
        <div className="variable-values">
          {Object.entries(info.vars).map(([name, v]) => (
            <span key={name} title={name}>
              {info.names[name] ?? name} = {String(v)}
            </span>
          ))}
        </div>
      )}
      {!!issue && <span className="problem">{issue}</span>}
    </div>
  );
}

export function Simulation(tool: ToolProps) {
  const { t } = tool;
  const preview = usePreview(tool, []);
  return (
    <ToolDialog
      tool={tool}
      action="close"
      reason={preview.problem}
      apply={tool.close}
    >
      <Tryout
        plan={preview.plan}
        tool={tool}
        extra={<p className="hint">{t("simulateTip")}</p>}
      />
    </ToolDialog>
  );
}

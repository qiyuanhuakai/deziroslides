import { useMemo, useState } from "react";
import { Link2, Unlink } from "lucide-react";
import type { Plan, Obj } from "../../engine/plan";
import { submit, tool as openTool, type ToolProps } from "../authoring";
import { Field, Pick, items, options } from "../controls";
import { IconButton } from "../toolbar";
import { ToolDialog, usePreview } from "../toolDialog";
import { Check, PickMany } from "./fields";
import { Preview } from "./preview";
import { desc } from "./model";
import { suggestions, compatible, resolved, type Pair } from "./matches";

function joined(left: Plan, right: Plan, tr: Obj, pairs: Pair[]): Plan {
  const a = left.document.meta,
    b = right.document.meta;
  const meta = {
    ...b,
    "x-assets": { ...a["x-assets"], ...b["x-assets"] },
    "x-scenes": undefined,
    "x-subplans": undefined,
  };
  const steps = [
    ...left.steps,
    {
      tracks: [],
      durationMs: tr.type === "cut" ? 0 : tr.duration,
      transition: {
        type: tr.type,
        direction: tr.direction,
        base: right.base,
        matches: pairs,
      },
    },
    ...right.steps,
  ];
  const stops = Array.from({ length: steps.length + 1 }, (_, i) => ({
    background: (i <= left.steps.length ? a : b)["x-background"] ?? "#ffffff",
  }));
  return {
    base: left.base,
    document: {
      meta,
      steps: [
        ...left.document.steps,
        { id: "preview", ops: [] },
        ...right.document.steps,
      ],
    },
    steps,
    stops: stops as Plan["stops"],
  };
}
export function TransitionPanel(props: ToolProps) {
  const { doc, request, view, t } = props;
  const pages: Obj[] = doc.sections
    .flatMap((s: Obj) =>
      s.slideIds.map((id: string) => doc.slides.find((p: Obj) => p.id === id)),
    )
    .filter(Boolean);
  const current = pages.find((p) => p.sceneId === request.scene) ?? pages[0];
  const [selected, choose] = useState<string[]>(
    request.extra?.slides?.length ? request.extra.slides : [current.id],
  );
  const [left, source] = useState(
    () => pages.at(pages.indexOf(current) - 1)?.id ?? "",
  );
  const [v, edit] = useState<Obj>({
    type: "cut",
    direction: "left",
    duration: current.transition?.type === "morph" ? 600 : 350,
    ...current.transition,
  });
  const [hover, setHover] = useState("");
  const [sequence, preview] = useState(0);
  const [match, focus] = useState("");
  const [pairs, update] = useState<Pair[]>(current.transition?.matches ?? []);
  const page = pages.find((p) => p.id === left);
  const scenes: Obj[] = doc.scenes;
  const raw = scenes.find((s) => s.id === page?.sceneId)?.elements ?? [];
  const dest: Obj[] =
    scenes.find((s) => s.id === current.sceneId)?.elements ?? [];
  const offers = useMemo(() => suggestions(raw, dest), [raw, dest]);
  const actual = pairs.filter((m) => m.slideId === left);
  const matched = resolved(actual, offers, raw, dest);
  const [includeLocked, unlock] = useState(false);
  const all = selected.length === pages.length;
  const visible = pages.filter(
    (p) => selected.includes(p.id) && (!p.transition?.locked || includeLocked),
  );
  const commands = visible.map((p) => ({
    type: "update_slide",
    slide_id: p.id,
    patch: {
      transition: {
        type: v.type,
        duration: v.type === "cut" ? 0 : v.duration,
        direction: v.direction,
        locked: !!v.locked,
        ...(p === current ? { matches: pairs } : {}),
      },
    },
  }));
  const src = usePreview(props, [], page?.sceneId ?? request.scene, !!page);
  const tr = hover
    ? { ...v, type: hover, duration: hover === "morph" ? 600 : 350 }
    : v;
  const key = JSON.stringify([actual, tr]);
  const motion = useMemo(
    () => (src.plan ? joined(src.plan, view.plan, tr, actual) : view.plan),
    [src.plan, view.plan, key],
  );
  const index = src.plan ? src.plan.steps.length + 1 : 0;
  const list = raw.filter((o: Obj) => o.type !== "edge") as Obj[];
  const picked = match || list[0]?.id;
  const object = list.find((o) => o.id === picked);
  const candidate = offers.find((o) => o.from === picked);
  const manual = actual.find((m) => m.from === picked);
  function setPair(from: string, to: string) {
    const existing = matched.get(from);
    const next = pairs.filter(
      (p) => p.slideId !== left || (p.from !== from && p.to !== to),
    );
    if (to || existing)
      next.push({ slideId: left, from, to: to || existing!, disabled: !to });
    update(next);
    preview((s) => s + 1);
  }
  const less = matchMedia("(prefers-reduced-motion: reduce)").matches;
  const point = (o: Obj, x: number) => [
    x + 6 + Math.max(0, Math.min(1280, (o.x ?? 0) + (o.w ?? 0) / 2)) * 0.23,
    8 + Math.max(0, Math.min(720, (o.y ?? 0) + (o.h ?? 0) / 2)) * 0.23,
  ];
  const difference = [...matched].filter(
    ([from, to]) =>
      raw.some((o: Obj) => o.id === from) && dest.some((o) => o.id === to),
  );
  const status = tr.type === "morph" && !matched.size ? t("fx.noMatching") : "";
  const [warn, limit] = [
    Math.max(0, list.length - matched.size),
    Math.max(0, dest.length - matched.size),
  ];
  return (
    <ToolDialog
      tool={props}
      title="motionTransition"
      wide
      disabled={!commands.length || !!src.problem}
      apply={() => submit(props, commands)}
      reason={src.problem}
      secondary={
        <>
          <button
            onClick={() => {
              props.close();
              openTool("motionStyle", undefined, { slides: selected });
            }}
          >
            {t("motionStyle")}
          </button>
          <span className="fx-summary">
            {t("selectedPages")} · {visible.length} / {pages.length}
          </span>
        </>
      }
    >
      <div className="fx-studio">
        <main className="fields">
          {pages.length > 1 && (
            <Pick
              label={t("fx.sourcePage")}
              value={left}
              options={items(pages.filter((p) => p !== current))}
              change={(x) => {
                source(x);
                focus("");
              }}
            />
          )}
          <Preview
            tool={props}
            plan={motion}
            span={{
              step: index,
              start: 0,
              end: motion.steps[index - 1]?.durationMs ?? 0,
              key,
            }}
            auto={!less && (!!hover || sequence > 0)}
            sequence={sequence}
          />
          <div className="fx-choices">
            {[
              "cut",
              "fade",
              "slide",
              "cover",
              "morph",
              "pushIn",
              "pullOut",
            ].map((type) => (
              <button
                type="button"
                key={type}
                data-transition={type}
                aria-pressed={v.type === type}
                onFocus={() => !less && setHover(type)}
                onBlur={() => setHover("")}
                onMouseEnter={() => !less && setHover(type)}
                onMouseLeave={() => setHover("")}
                onClick={() => {
                  edit({
                    ...v,
                    type,
                    duration: type === "cut" ? 0 : type === "morph" ? 600 : 350,
                  });
                  setHover("");
                  preview((s) => s + 1);
                }}
              >
                {t(type === "cover" ? "fx.cover" : type)}
              </button>
            ))}
          </div>
          {tr.type !== "cut" && (
            <div className="fx-grid">
              <Field
                label={t("fx.durationMs")}
                min={0}
                max={600000}
                step={10}
                type="number"
                value={v.duration}
                change={(duration) => edit({ ...v, duration: +duration })}
              />
              {["slide", "cover"].includes(tr.type) && (
                <Pick
                  label={t("fx.direction")}
                  value={v.direction}
                  options={options(t, ["left", "right", "up", "down"], "fx.")}
                  change={(direction) => edit({ ...v, direction })}
                />
              )}
            </div>
          )}
          {status && <p className="hint">{status}</p>}
          {pages.length === 1 || pages.indexOf(current) === 0 ? (
            <p className="hint">{t("fx.firstPage")}</p>
          ) : null}
          <Check
            value={v.locked}
            label={t("motionLock")}
            change={(locked) => edit({ ...v, locked })}
          />
        </main>
        <section className="fields fx-sidebar">
          <Check
            label={t("allSlides")}
            value={all}
            change={(checked) =>
              choose(checked ? pages.map((o) => o.id) : [current.id])
            }
          />
          <PickMany
            label={t("selectedPages")}
            ids={selected}
            options={pages}
            change={choose}
          />
          {pages.some(
            (o) => o.transition?.locked && selected.includes(o.id),
          ) && (
            <Check
              label={t("fx.includeLocked")}
              value={includeLocked}
              change={unlock}
            />
          )}
          {v.type === "morph" && page && (
            <>
              <strong>
                {t("fx.track")} · {matched.size}
              </strong>
              <p className="hint">
                {t("fx.notLinked")} · {warn} → {limit}
              </p>
              <svg className="fx-match" viewBox="0 0 662 182">
                {[0, 356].map((x) => (
                  <rect
                    key={x}
                    x={x + 1}
                    y="4"
                    width="304"
                    height="174"
                    rx="5"
                    fill="var(--bg)"
                    stroke="var(--border)"
                  />
                ))}
                {[list, dest].map((els, i) =>
                  els.map((o) => {
                    const [x, y] = point(o, i * 356);
                    const w = Math.max(5, (o.w ?? 0) * 0.23),
                      h = Math.max(5, (o.h ?? 0) * 0.23);
                    return (
                      <rect
                        key={i + o.id}
                        x={x - w / 2}
                        y={y - h / 2}
                        width={w}
                        height={h}
                        fill="var(--accent)"
                        fillOpacity={
                          (i === 0 && o.id === picked) ||
                          (i === 1 && o.id === matched.get(picked))
                            ? 0.38
                            : 0.1
                        }
                        stroke="var(--accent)"
                        strokeOpacity=".5"
                        onClick={() => {
                          if (!i) focus(o.id);
                          else if (object && compatible(object, o))
                            setPair(picked, o.id);
                        }}
                      >
                        <title>{desc(o)}</title>
                      </rect>
                    );
                  }),
                )}
                {difference.map(([a, b]) => {
                  const [x, y] = point(
                      raw.find((o: Obj) => o.id === a),
                      0,
                    ),
                    [u, v] = point(
                      dest.find((o) => o.id === b)!,
                      356,
                    );
                  return (
                    <path
                      key={a}
                      d={
                        "M" +
                        x +
                        " " +
                        y +
                        " C315 " +
                        y +
                        " 348 " +
                        v +
                        " " +
                        u +
                        " " +
                        v
                      }
                      fill="none"
                      stroke="var(--accent)"
                      strokeWidth={picked === a ? 3 : 1}
                      opacity={picked === a ? 1 : 0.4}
                      pointerEvents="none"
                    />
                  );
                })}
              </svg>
              <Pick
                label={t("fx.start")}
                value={picked}
                options={items(list, desc)}
                change={focus}
              />
              {object && (
                <Pick
                  label={t("fx.to")}
                  value={matched.get(picked) ?? ""}
                  options={[
                    ["", t("fx.none")],
                    ...items(
                      dest.filter((o) => compatible(object, o)),
                      desc,
                    ),
                  ]}
                  change={(v) => setPair(picked, v)}
                />
              )}
              {candidate && (
                <div className="fx-row">
                  <small>
                    {t(
                      candidate.stable
                        ? "fx.stable"
                        : candidate.ambiguous
                          ? "fx.ambiguous"
                          : "fx.suggest",
                    )}{" "}
                    · {candidate.score}% ·{" "}
                    {desc(dest.find((o) => o.id === candidate.to))}
                  </small>
                  <IconButton
                    label={t("fx.link")}
                    disabled={matched.get(picked) === candidate.to}
                    onClick={() => setPair(picked, candidate.to)}
                  >
                    <Link2 />
                  </IconButton>
                  <IconButton
                    label={t("fx.cancelLink")}
                    disabled={!matched.has(picked)}
                    onClick={() => setPair(picked, "")}
                  >
                    <Unlink />
                  </IconButton>
                </div>
              )}
              <p className="hint">
                {manual && !manual.disabled ? t("fx.manual") : t("fx.nomatch")}
              </p>
              <details>
                <summary>{t("fx.notLinked")}</summary>
                <ol className="fx-plan">
                  {list
                    .filter((o) => !matched.has(o.id))
                    .map((o) => (
                      <li key={o.id}>
                        <button onClick={() => focus(o.id)}>{desc(o)}</button>
                      </li>
                    ))}
                  {dest
                    .filter((o) => ![...matched.values()].includes(o.id))
                    .map((o) => (
                      <li key={"target" + o.id}>→ {desc(o)}</li>
                    ))}
                </ol>
              </details>
            </>
          )}
        </section>
      </div>
    </ToolDialog>
  );
}

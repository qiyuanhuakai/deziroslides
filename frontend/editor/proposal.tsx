import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { call, error, on } from "../bridge";
import { Deck, type Obj, type Plan } from "../engine/plan";
import { Scene } from "../engine/scene";
import { Display, replay } from "../engine/display";
import { type ToolProps } from "./authoring";
import { Field, Pick, items, options } from "./controls";
import { Dialog } from "./dialog";
import { message } from "./toolDialog";
import { sceneName, shortName } from "./children";

function Side({
  plan,
  step,
  progress,
  lang,
}: {
  plan: Plan;
  step: number;
  progress: number;
  lang: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const layer = useRef<Display | null>(null);
  const deck = useMemo(() => new Deck(plan), [plan]);
  useLayoutEffect(() => {
    const box = ref.current!,
      d = new Display(new Scene(deck, box), lang);
    layer.current = d;
    const size = new ResizeObserver(() =>
      d.resize(box.clientWidth / deck.width),
    );
    size.observe(box);
    return () => {
      size.disconnect();
      d.destroy();
      layer.current = null;
    };
  }, [deck, lang]);
  useLayoutEffect(() => {
    const d = layer.current!,
      ms = (plan.steps[step - 1]?.durationMs ?? 0) * progress;
    let active;
    try {
      active = replay(deck, step, ms)?.explore;
    } catch {}
    d.draw(step, ms, active);
    d.resize(ref.current!.clientWidth / deck.width);
  }, [deck, step, progress, lang]);
  return (
    <div
      ref={ref}
      className="preview-card"
      style={{ aspectRatio: deck.width + "/" + deck.height }}
    />
  );
}
function Pair({ p, packet }: { p: ToolProps; packet: Obj }) {
  const { t, view } = p;
  const a: Plan = packet.before ?? packet.after,
    b: Plan = packet.after ?? packet.before;
  const [overlay, mix] = useState(false),
    [playing, play] = useState(false),
    [pos, seek] = useState(1);
  const [k, jump] = useState(Math.min(view.index, a.steps.length)),
    [m, other] = useState(0);
  const [unlinked, separate] = useState(false);
  const at = Math.min(k, a.steps.length),
    stop = at ? a.document.steps[at - 1]?.id : "";
  const found = at ? b.document.steps.findIndex((v) => v.id === stop) + 1 : 0,
    linked = !unlinked && (!at || !!found);
  const next = linked ? found : Math.min(m, b.steps.length);
  const ms = Math.max(
    a.steps[at - 1]?.durationMs ?? 0,
    b.steps[next - 1]?.durationMs ?? 0,
  );
  useEffect(() => {
    if (!playing) return;
    const start = performance.now();
    let id = 0;
    const tick = (now: number) => {
      const progress = Math.min(1, (now - start) / Math.max(1, ms));
      seek(progress);
      if (progress === 1) play(false);
      else id = requestAnimationFrame(tick);
    };
    id = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(id);
  }, [playing, ms, at, next]);
  const choices = (plan: Plan): [string, string][] => [
    ["0", t("base")],
    ...plan.document.steps.map((s, i): [string, string] => [
      String(i + 1),
      i + 1 + " · " + (s.title || s.id),
    ]),
  ];
  return (
    <div className="fields">
      <div className="sem-switch">
        <button aria-pressed={!overlay} onClick={() => mix(false)}>
          {t("reviewSide")}
        </button>
        <button aria-pressed={overlay} onClick={() => mix(true)}>
          {t("reviewOverlay")}
        </button>
        <button onClick={() => play(!playing)} disabled={!ms}>
          {t(playing ? "pause" : "reviewPlay")}
        </button>
      </div>
      <div className="pair">
        <Pick
          label={t("reviewCurrent")}
          value={String(at)}
          options={choices(a)}
          change={(v) => {
            separate(false);
            jump(Number(v));
            seek(1);
            play(false);
          }}
        />
        <Pick
          label={t("reviewCandidate")}
          value={String(next)}
          options={choices(b)}
          change={(v) => {
            const n = Number(v),
              key = n ? b.document.steps[n - 1].id : "";
            const before = n
              ? a.document.steps.findIndex((s) => s.id === key) + 1
              : 0;
            separate(!!n && !before);
            if (!n || before) jump(before);
            other(n);
            seek(1);
            play(false);
          }}
        />
      </div>
      {!linked && <small className="hint">{t("reviewSeparate")}</small>}
      <div className={"review-pair" + (overlay ? " overlay" : "")}>
        {packet.before ? (
          <Side plan={a} step={at} progress={pos} lang={view.prefs.language} />
        ) : (
          <span>{t("reviewAdded")}</span>
        )}
        {packet.after ? (
          <Side
            plan={b}
            step={next}
            progress={pos}
            lang={view.prefs.language}
          />
        ) : (
          <span>{t("reviewDeleted")}</span>
        )}
      </div>
      {!!ms && (
        <input
          aria-label={t("reviewTime")}
          type="range"
          min="0"
          max="1"
          step=".001"
          value={pos}
          onChange={(e) => {
            play(false);
            seek(e.currentTarget.valueAsNumber);
          }}
        />
      )}
    </div>
  );
}
const displayValue = (v: any): string => {
  if (v === undefined) return "—";
  if (typeof v === "string") return v.slice(0, 1800);
  if (Array.isArray(v))
    return v
      .map((n) => displayValue(n))
      .join(" · ")
      .slice(0, 1800);
  if (v && typeof v === "object")
    return Object.entries(v)
      .filter(([k]) => !["origins", "data", "bytes"].includes(k))
      .map(([k, x]) => k + " " + displayValue(x))
      .join(" · ")
      .slice(0, 1800);
  return String(v);
};
function inspectPath(path: string, doc: Obj) {
  const names = path
    .split("/")
    .slice(1)
    .map((v) =>
      v.replace(/^@/, "").replaceAll("~1", "/").replaceAll("~0", "~"),
    );
  const key = (name: string) =>
    names.includes(name) ? names[names.indexOf(name) + 1] : "";
  const sid = key("scenes"),
    scene = doc.scenes.find((s: Obj) => s.id === sid);
  const slide = scene?.slideId || key("slides");
  const section = doc.sections.find((s: Obj) => s.slideIds?.includes(slide));
  const step = key("steps"),
    beat = scene?.beats?.find((r: Obj) => r.stepIds.includes(step));
  const object = scene?.elements.find((x: Obj) => x.id === key("elements"));
  return {
    sid,
    label: [
      section?.title,
      scene && sceneName(doc, scene),
      beat?.title,
      scene?.steps.find((v: Obj) => v.id === step)?.title,
      object && shortName(object),
      names.at(-1),
    ]
      .filter(Boolean)
      .join("  /  "),
  };
}

function RepairGroup({
  p,
  group,
  run,
  done,
  issue,
}: {
  p: ToolProps;
  group: Obj;
  run: (a: string, v?: Obj) => Promise<Obj>;
  done: () => void;
  issue: (e: unknown) => void;
}) {
  const { t } = p;
  const [refs, fill] = useState<Obj[]>();
  const [mapping, remap] = useState<Obj>({});
  const [busy, wait] = useState(false);
  const edit = async (split: boolean) => {
    wait(true);
    try {
      await run("editGroup", { groups: [group.id], mapping, split });
      done();
    } catch (e) {
      issue(e);
    } finally {
      wait(false);
    }
  };
  if (!refs)
    return (
      <button
        onClick={() =>
          run("repairTargets", { groups: [group.id] })
            .then((r) => fill(r.references))
            .catch(issue)
        }
      >
        {t("reviewEditGroup")}
      </button>
    );
  return (
    <section className="sem-field">
      <b>{group.title || group.id}</b>
      <p>{t("reviewEditHint")}</p>
      {refs.map((v) => (
        <Pick
          key={v.id}
          label={(v.missing ? t("reviewCheckRef") + " · " : "") + v.key}
          options={[
            ["", t("reviewKeepRef")],
            ...items(v.choices, (o) =>
              o.name === o.id ? o.id : o.name + " · " + o.id,
            ),
          ]}
          value={mapping[v.id] ?? ""}
          change={(key) => remap({ ...mapping, [v.id]: key })}
        />
      ))}
      <div className="sem-switch">
        <button disabled={busy} onClick={() => edit(false)}>
          {t("reviewRebind")}
        </button>
        {group.operations.length > 1 && (
          <button disabled={busy} onClick={() => edit(true)}>
            {t("reviewSplit")}
          </button>
        )}
        <button
          disabled={busy}
          onClick={() => {
            remap({});
            fill(undefined);
          }}
        >
          {t("cancel")}
        </button>
      </div>
    </section>
  );
}
export function ProposalEditor(p: ToolProps) {
  const { t, doc, close, view } = p;
  const [list, fill] = useState<Obj[]>([]),
    [candidate, load] = useState<Obj>(),
    [scene, visit] = useState(p.request.scene);
  const [selection, pick] = useState<string[]>([]),
    [decisions, decide] = useState<Obj>({});
  const [busy, work] = useState(false),
    [problem, fail] = useState(""),
    [packet, response] = useState<Obj>(),
    [confirmed, confirm] = useState("");
  const [search, find] = useState(""),
    [filter, show] = useState("reviewAll"),
    [origin, setOrigin] = useState("");
  const [refresh, reload] = useState(0),
    [diagnostic, report] = useState<Obj>();
  const [version, renew] = useState(0);
  const args = {
    id: candidate?.proposal_id,
    revision: view.revision,
    digest: candidate?.digest,
    scene,
    groups: selection,
    decisions,
  };
  const raw = JSON.stringify(args);
  const request = (action: string, values: Obj = {}) =>
    call<Obj>("Reviews", action, JSON.stringify({ ...args, ...values }));
  const issue = (err: unknown) => fail(message(t, err));
  const choose = async (id: string, digest: string) => {
    fail("");
    response(undefined);
    work(true);
    try {
      const { proposal } = await request("load", { id, digest });
      load(proposal);
      pick(proposal.groups.map((g: Obj) => g.id));
      decide({});
      confirm("");
      const change = proposal.groups
        .flatMap((g: Obj) => g.changes ?? [])
        .find((d: Obj) => d.path.startsWith("/scenes/@"));
      if (change) visit(inspectPath(change.path, doc).sid);
    } catch (e) {
      issue(e);
    } finally {
      work(false);
    }
  };
  useEffect(() => {
    let alive = true;
    request("list")
      .then((o) => {
        if (!alive) return;
        fill(o.proposals);
        const first = o.proposals[0];
        if (first) choose(first.proposal_id, first.digest);
        else load(undefined);
      })
      .catch(issue);
    const off = on("reviews", () => renew((v) => v + 1));
    return () => {
      alive = false;
      off?.();
    };
  }, [version]);
  const data = packet?.key === raw ? packet : undefined;
  const reviewed = data?.review;
  const prerequisites =
    candidate?.groups
      .filter((g: Obj) => selection.includes(g.id))
      .flatMap((g: Obj) => g.requires ?? [])
      .filter((k: string) => !selection.includes(k)) ?? [];
  useEffect(() => {
    confirm("");
    report(undefined);
    fail("");
    if (!candidate || !selection.length || prerequisites.length) return;
    let alive = true;
    const id = setTimeout(
      () =>
        request("compare")
          .then((d) => {
            if (alive) response({ ...d, key: raw });
          })
          .catch((e) => {
            if (alive) issue(e);
          }),
      130,
    );
    return () => {
      alive = false;
      clearTimeout(id);
    };
  }, [raw, refresh]);
  async function act(action: string) {
    if (["discard", "reject"].includes(action) && confirmed !== action) {
      confirm(action);
      return;
    }
    work(true);
    fail("");
    try {
      const next = await request(action, {
        reviewDigest: reviewed?.review_digest,
        groups:
          action === "discard"
            ? candidate!.groups.map((g: Obj) => g.id)
            : selection,
      });
      if (action === "diagnose") {
        report({ ...next.diagnostics, key: raw });
        return;
      }
      if (next.cacheWarning) error(t("reviewCache"));
      close();
    } catch (e) {
      issue(e);
    } finally {
      work(false);
    }
  }
  const conflicts: Obj[] =
    packet?.allConflicts ?? packet?.review?.conflicts ?? [];
  const differences: Obj[] = (candidate?.groups ?? [])
    .filter((g: Obj) => selection.includes(g.id))
    .flatMap((g: Obj) =>
      (g.changes ?? []).map((d: Obj) => ({
        ...d,
        groupTitle: g.title || g.id,
      })),
    );
  const fields = differences
    .map((d): Obj => ({ ...d, ...inspectPath(d.path, doc) }))
    .filter(
      (d) =>
        (!origin || d.previous_origin === origin) &&
        (filter === "reviewAll" ||
          (filter === "reviewPreferred" && d.protection === "prefer") ||
          (filter === "reviewConflicts" &&
            conflicts.some((x) => x.path === d.path)) ||
          (filter === "reviewMotion" &&
            /\/(motion|ops|steps|beats|stops|transition)\b/.test(d.path))) &&
        (d.path + " " + d.label + " " + d.groupTitle)
          .toLowerCase()
          .includes(search.trim().toLowerCase()),
    );
  const choices: [string, string][] = list.map((row) => [
    row.proposal_id,
    row.title +
      " · " +
      new Date(row.created * 1000).toLocaleString(view.prefs.language),
  ]);
  const ready =
    !!reviewed?.review_digest &&
    selection.length > 0 &&
    !prerequisites.length &&
    !busy;
  return (
    <Dialog
      view={view}
      title={t("proposalEditor")}
      close={close}
      wide
      footer={
        <>
          {problem && (
            <span className="problem" role="alert">
              {problem}
            </span>
          )}
          <button onClick={() => renew((n) => n + 1)}>
            {t("reviewRefresh")}
          </button>
          {candidate && (
            <>
              <button
                className="danger"
                disabled={busy}
                onClick={() => act("discard")}
              >
                {t(confirmed === "discard" ? "reviewYes" : "reviewDiscard")}
              </button>
              <button
                disabled={busy || !selection.length}
                onClick={() => act("reject")}
              >
                {t(confirmed === "reject" ? "reviewYesReject" : "reviewReject")}
              </button>
              <button disabled={!ready} onClick={() => act("diagnose")}>
                {t("reviewDiagnostic")}
              </button>
              <button
                disabled={!ready}
                className="primary"
                onClick={() => act("accept")}
              >
                {t("reviewAccept")}
              </button>
            </>
          )}
        </>
      }
    >
      {!candidate ? (
        <div className="fields">
          <b>{t("reviewEmpty")}</b>
          <p>{t("reviewEmptyHint")}</p>
        </div>
      ) : (
        <div className="fields">
          <div className="pair">
            <Pick
              label={t("reviewSaved")}
              options={choices}
              value={candidate.proposal_id}
              change={(id) =>
                choose(id, list.find((o) => o.proposal_id === id)!.digest)
              }
            />
            <Pick
              label={t("reviewPage")}
              options={items(doc.scenes, (s) => sceneName(doc, s))}
              value={scene}
              change={visit}
            />
          </div>
          <p className="hint">
            {t("reviewRevision")} {candidate.base_revision} → {view.revision} ·{" "}
            {Math.round(candidate.duration_ms / 100) / 10} s ·{" "}
            {candidate.task.reason}
          </p>
          <div className="sem-switch">
            <button
              onClick={() => pick(candidate.groups.map((g: Obj) => g.id))}
            >
              {t("reviewChooseAll")}
            </button>
            <button onClick={() => pick([])}>{t("reviewClear")}</button>
            <button
              onClick={() => {
                response(undefined);
                reload((n) => n + 1);
              }}
            >
              {t("semRecheck")}
            </button>
          </div>
          <div className="sem-options">
            {candidate.groups.map((g: Obj) => (
              <label className="check" key={g.id}>
                <input
                  type="checkbox"
                  checked={selection.includes(g.id)}
                  onChange={(e) =>
                    pick(
                      e.target.checked
                        ? [...selection, g.id]
                        : selection.filter((k) => k !== g.id),
                    )
                  }
                />
                {g.title || g.id} · {g.changes?.length ?? 0}{" "}
                {g.requires?.length
                  ? " · " + t("reviewRequires") + " " + g.requires.join(", ")
                  : ""}
              </label>
            ))}
          </div>
          {selection.length === 1 &&
            candidate.groups.some((g: Obj) => g.id === selection[0]) && (
              <RepairGroup
                key={candidate.digest + selection[0]}
                p={p}
                group={candidate.groups.find((g: Obj) => g.id === selection[0])}
                run={request}
                done={() => renew((v) => v + 1)}
                issue={issue}
              />
            )}
          {!selection.length && <p>{t("reviewEmptyPick")}</p>}
          {!!prerequisites.length && (
            <p role="alert" className="problem">
              {t("reviewRequires")} {prerequisites.join(", ")}{" "}
              {prerequisites.some(
                (k: string) => !candidate.groups.some((g: Obj) => g.id === k),
              ) && t("reviewMissing")}
            </p>
          )}
          {!data && !problem && !!selection.length && !prerequisites.length && (
            <p>{t("reviewLoading")}</p>
          )}
          {data && (data.before || data.after) && (
            <Pair p={p} packet={data} key={scene} />
          )}
          {diagnostic?.key === raw && (
            <p role="status">
              {diagnostic?.ok
                ? t("reviewOK")
                : t("reviewIssues") +
                  " · " +
                  diagnostic?.layout?.issues?.length}
            </p>
          )}
          {!!reviewed?.conflicts?.length && (
            <b className="problem">
              {t("reviewConflicts")} · {reviewed.conflicts.length}
            </b>
          )}
          {conflicts.map((c) => {
            const old = decisions[c.path];
            const change = (value: Obj) =>
              decide({ ...decisions, [c.path]: value });
            return (
              <div key={c.path} className="sem-field">
                <b>{inspectPath(c.path, doc).label || c.path}</b>
                <p>
                  {t("reviewOriginal")} · {displayValue(c.base)}
                </p>
                <p>
                  {t("reviewCurrent")} · {displayValue(c.current)}
                </p>
                <p>
                  {t("reviewAfter")} · {displayValue(c.proposed)}
                </p>
                <Pick
                  label={t("reviewChoose")}
                  value={old?.use ?? ""}
                  options={[
                    ["", t("reviewChoose")],
                    ["current", t("reviewKeep")],
                    ...(!c.deleted
                      ? [["proposed", t("reviewTake")] as [string, string]]
                      : []),
                    ...(!c.deleted &&
                    ["number", "string"].includes(typeof c.current)
                      ? [["manual", t("reviewManual")] as [string, string]]
                      : []),
                  ]}
                  change={(use) => change({ use, value: c.current })}
                />
                {old?.use === "manual" && (
                  <Field
                    label={t("reviewManual")}
                    type={typeof c.current === "number" ? "number" : "text"}
                    value={old.value}
                    change={(value) => change({ use: "manual", value })}
                  />
                )}
              </div>
            );
          })}
          <div className="pair">
            <Pick
              label={t("reviewFilter")}
              value={filter}
              options={options(t, [
                "reviewAll",
                "reviewPreferred",
                "reviewMotion",
                "reviewConflicts",
              ])}
              change={show}
            />
            <Pick
              label={t("reviewFrom")}
              value={origin}
              options={[
                ["", t("reviewAll")],
                ...options(
                  t,
                  ["human", "ai", "template", "layout", "unknown"],
                  "semOrigin.",
                ),
              ]}
              change={setOrigin}
            />
          </div>
          <Field label={t("reviewSearch")} value={search} change={find} />
          {fields.length ? (
            fields.map((f, i) => (
              <div className="sem-field" key={i}>
                <button
                  disabled={!f.sid}
                  title={f.path}
                  onClick={() => visit(f.sid)}
                >
                  {f.groupTitle} · {f.label || f.path}
                </button>
                <small>
                  {t("semOrigin." + (f.previous_origin || "unknown"))} →{" "}
                  {t("semOrigin." + (f.origin || "ai"))}{" "}
                  {f.protection === "prefer" &&
                    " · " + t("reviewPreferred") + " · " + f.reason}
                </small>
                <div className="pair">
                  <span>
                    {f.added ? t("reviewAdded") : displayValue(f.before)}
                  </span>
                  <b>
                    {f.removed ? t("reviewDeleted") : displayValue(f.after)}
                  </b>
                </div>
              </div>
            ))
          ) : (
            <small>{t("reviewNone")}</small>
          )}
        </div>
      )}
    </Dialog>
  );
}

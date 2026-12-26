import { useEffect, useMemo, useState } from "react";
import {
  LockKeyhole,
  Network,
  GitFork,
  Search,
  Inbox,
  ListTree,
  ChevronRight,
} from "lucide-react";
import { call, send, on, error, type View } from "../bridge";
import type { Obj } from "../engine/plan";
import { tool } from "./authoring";
import { translate } from "../i18n";
import "./structure.css";

export const roles = [
  "title",
  "conclusion",
  "evidence",
  "source",
  "annotation",
  "subject",
  "connector",
  "datum",
  "decoration",
];
export type StructureMode =
  "structurePages" | "structureSemantic" | "structureGraph";
export function StructureTabs({
  view,
  mode,
  set,
}: {
  view: View;
  mode: StructureMode;
  set: (m: StructureMode) => void;
}) {
  const t = translate(view.prefs.language);
  return (
    <div
      className="structure-tabs"
      role="tablist"
      aria-label={t("semOverview")}
    >
      {(["structurePages", "structureSemantic", "structureGraph"] as const).map(
        (k) => (
          <button
            key={k}
            type="button"
            role="tab"
            aria-selected={k === mode}
            onClick={() => set(k)}
          >
            {t(k)}
          </button>
        ),
      )}
    </div>
  );
}
export function Structure({ view, mode }: { view: View; mode: StructureMode }) {
  const t = translate(view.prefs.language);
  const [rows, set] = useState<Obj[]>([]),
    [needle, search] = useState(""),
    [locked, lock] = useState(false),
    [local, limit] = useState(false),
    [cap, expand] = useState(75),
    [role, pickRole] = useState(""),
    [step, pickStep] = useState(""),
    [focus, choose] = useState("");
  const [pending, mark] = useState(false);
  const nav = view.navigator!;
  useEffect(() => {
    let alive = true;
    call<Obj[]>("Structure", view.revision, "{}")
      .then((list) => {
        if (alive) set(list);
      })
      .catch((e) => {
        if (alive) error(e);
      });
    call<Obj>("Reviews", "list", JSON.stringify({ revision: view.revision }))
      .then((data) => {
        if (alive) mark(!!data.proposals?.length);
      })
      .catch(() => {});
    const off = on("reviews", (v) => mark(!!v.pending));
    return () => {
      alive = false;
      off?.();
    };
  }, [view.revision]);
  useEffect(() => {
    pickStep("");
    choose("");
  }, [nav.scene]);
  const paths = useMemo(() => new Map(rows.map((o) => [o.path, o])), [rows]);
  const pages = new Map(
    nav.sections.flatMap((s) => s.pages.map((p) => [p.id, p.number] as const)),
  );
  const clean = (s: string) =>
    String(s ?? "")
      .replace(/<[^>]*>/g, " ")
      .trim() || "";
  const matches = rows.filter(
    (r) =>
      (!role || r.role === role) &&
      (!local || r.scene_id === nav.scene) &&
      (!locked || r.locked) &&
      (!step || (r.scene_id === nav.scene && r.steps?.includes(step))) &&
      [
        r.name,
        r.entity_id,
        r.element_id,
        r.role,
        t("semRole." + r.role),
        r.source,
        r.component_name,
        ...(r.steps ?? []),
      ]
        .join(" ")
        .toLowerCase()
        .includes(needle.trim().toLowerCase()),
  );
  const selected =
    rows.find(
      (o) => o.scene_id === nav.scene && view.selection?.includes(o.element_id),
    ) ??
    paths.get(focus) ??
    matches[0];
  const locate = (o: Obj) => {
    choose(o.path);
    const at =
      o.scene_id === nav.scene && step
        ? view.plan.document.steps.findIndex((s) => s.id === step) + 1
        : (o.first ?? 0);
    send("page.locate", { scene: o.scene_id, element: o.element_id, step: at });
  };
  function row(r: Obj) {
    const name = clean(r.name) || r.element_id;
    return (
      <button
        type="button"
        key={r.path}
        className="structure-row"
        aria-pressed={r === selected}
        title={name}
        onClick={() => locate(r)}
        onDoubleClick={() => tool("semanticObject", r.element_id)}
      >
        <span className="structure-icon">
          {r.locked ? (
            <LockKeyhole />
          ) : r.component_id ? (
            <Network />
          ) : (
            <span>{pages.get(r.slide_id) ?? "·"}</span>
          )}
        </span>
        <span>
          <b>{name}</b>
          <small>
            {r.role ? t("semRole." + r.role) : t(r.type)}
            {r.component_name ? " · " + r.component_name : ""}
            {r.inferred ? " · " + t("semInferred") : ""}
          </small>
        </span>
        <ChevronRight />
      </button>
    );
  }
  const link = (path: string) => {
    const r = paths.get(path);
    if (r) return row(r);
    const parts = path.split("/");
    const kind = parts.at(-2);
    return (
      <button
        type="button"
        className="structure-source"
        key={path}
        onClick={() =>
          tool(
            kind === "components" || kind === "instances"
              ? "componentEditor"
              : kind === "datasets"
                ? "relationEditor"
                : "semanticObject",
            selected?.element_id,
          )
        }
      >
        {t("src." + kind)} · {parts.at(-1)?.slice(1)}
      </button>
    );
  };
  return (
    <div className="structure-pane" onKeyDown={(e) => e.stopPropagation()}>
      <label className="structure-search">
        <Search />
        <input
          type="search"
          aria-label={t("semFilter")}
          value={needle}
          placeholder={t("semFilter")}
          onChange={(e) => search(e.target.value)}
        />
      </label>
      <div className="structure-filters">
        <select
          aria-label={t("semRole")}
          value={role}
          onChange={(e) => pickRole(e.target.value)}
        >
          <option value="">{t("semEverything")}</option>
          {roles.map((r) => (
            <option key={r} value={r}>
              {t("semRole." + r)}
            </option>
          ))}
        </select>
        <select
          aria-label={t("semSearchStep")}
          value={step}
          onChange={(e) => pickStep(e.target.value)}
        >
          <option value="">{t("semAllSteps")}</option>
          {view.plan.document.steps.map((s, i) => (
            <option key={s.id} value={s.id}>
              {i + 1} {s.title}
            </option>
          ))}
        </select>
        <label>
          <input
            type="checkbox"
            checked={local}
            onChange={() => limit(!local)}
          />
          {t("semThisPage")}
        </label>
        <label>
          <input
            type="checkbox"
            checked={locked}
            onChange={() => lock(!locked)}
          />
          {t("semLocked")}
        </label>
      </div>
      <div className="structure-list">
        {mode === "structureGraph" && selected && (
          <div className="structure-links">
            <h4>
              <GitFork />
              {t("semUp")} · {selected.upstream?.length ?? 0}
            </h4>
            {selected.upstream?.map(link)}
            <div className="structure-focus">{row(selected)}</div>
            <h4>
              <GitFork />
              {t("semDown")} · {selected.downstream?.length ?? 0}
            </h4>
            {selected.downstream?.map(link)}
            {!selected.upstream?.length && !selected.downstream?.length && (
              <small>{t("semUnlinked")}</small>
            )}
          </div>
        )}
        {matches.slice(0, cap).map(row)}
        {!matches.length && <p>{t("semNoResults")}</p>}
        {matches.length > cap && (
          <button onClick={() => expand(cap + 75)}>{t("semMore")}</button>
        )}
      </div>
      <div className="structure-foot">
        <button
          type="button"
          onClick={() => tool("briefEditor")}
          title={t("briefEditor")}
        >
          <ListTree />
          {t("semAuthor")}
        </button>
        <button
          type="button"
          className={pending ? "pending" : ""}
          onClick={() => tool("proposalEditor")}
          title={t("proposalEditor")}
        >
          <Inbox />
          {t("semReview")}
        </button>
      </div>
    </div>
  );
}

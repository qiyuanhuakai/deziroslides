import { useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  ArrowDown,
  ArrowUp,
  Crosshair,
  Focus,
  Magnet,
  Maximize2,
  Plus,
  Trash2,
  ZoomIn,
  ZoomOut,
} from "lucide-react";
import { pageMap, visibleChapters, type Tile } from "../engine/atlas";
import { AtlasView } from "../engine/atlasView";
import { ToolDialog } from "./toolDialog";
import { type ToolProps, submit, record, reorder, uid } from "./authoring";
import { IconButton } from "./toolbar";
import type { Obj } from "../engine/plan";
import { send } from "../bridge";
import "./atlas.css";

export function SpaceMap(tool: ToolProps) {
  const { doc, view, t } = tool,
    current = view.navigator?.current ?? "";
  const root = useRef<HTMLDivElement>(null),
    board = useRef<AtlasView | null>(null);
  const original = useMemo(() => pageMap(doc), [doc]);
  const [positions, set] = useState(original),
    [sections, chapters] = useState<Obj[]>(doc.sections),
    [changed, mark] = useState(new Set<string>());
  const [ids, select] = useState<string[]>([current]),
    [snap, magnet] = useState(true),
    [q, search] = useState(""),
    [scale, zoom] = useState(1);
  const [notes, memo] = useState(
    () =>
      new Map<string, string>(
        doc.slides.map((p: Obj) => [p.id, p.frame?.note ?? ""]),
      ),
  );
  const [fresh] = useState(() => ({
    id: uid("route"),
    title: t("routeNew"),
    slideIds: original.filter((p) => p.number).map((p) => p.id),
  }));
  const [all, saveRoutes] = useState<Obj[]>([...(doc.routes ?? []), fresh]);
  const [routeId, choose] = useState<string>(
    doc.activeRoute && all.some((r) => r.id === doc.activeRoute)
      ? doc.activeRoute
      : "",
  );
  const [routeDirty, dirty] = useState(new Set<string>()),
    [activate, useRoute] = useState(false);
  const route = all.find((o) => o.id === routeId);
  const path: string[] = route?.slideIds ?? fresh.slideIds;
  const by = useMemo(
    () => new Map(positions.map((p) => [p.id, p])),
    [positions],
  );
  const active = by.get(ids[0]);
  const section = sections.find((s) => s.id === active?.section);
  const [pane, tab] = useState("mapCoordinate");
  const visibles = useMemo(
    () => visibleChapters(positions, sections),
    [positions, sections],
  );
  const matches = useMemo(
    () =>
      positions.filter((p) =>
        (p.number + " " + p.chapter + " " + p.title)
          .toLocaleLowerCase()
          .includes(q.toLocaleLowerCase()),
      ),
    [positions, q],
  );
  function update(items: Tile[]) {
    const updates = new Map(items.map((p) => [p.id, p]));
    set((old) => old.map((p) => updates.get(p.id) ?? p));
    mark((old) => new Set([...old, ...updates.keys()]));
  }
  function selectTile(id: string) {
    select([id]);
    const t = by.get(id);
    if (t && !visibles.some((v) => v.id === id && !v.collapsed)) {
      chapters((ss) =>
        ss.map((s) => (s.spaceCollapsed ? { ...s, spaceCollapsed: false } : s)),
      );
    }
    requestAnimationFrame(() => board.current?.locate(id));
  }
  function changeChapter(sid: string, k: string, v: unknown) {
    chapters((ss) =>
      ss.map((s) => (s.id === sid ? { ...s, [k]: v || undefined } : s)),
    );
  }
  function changeRoute(data: Obj) {
    const key = route?.id ?? fresh.id;
    choose(key);
    saveRoutes((rs) => rs.map((r) => (r.id === key ? { ...r, ...data } : r)));
    dirty((prev) => new Set([...prev, key]));
  }
  function replace(ids: string[]) {
    changeRoute({ slideIds: ids });
  }
  useLayoutEffect(() => {
    const viewport = new AtlasView(root.current!, {
      t,
      select,
      zoom,
      move: (items) =>
        update(
          items.map((p) => ({
            ...p,
            x: Math.round(p.x * 100) / 100,
            y: Math.round(p.y * 100) / 100,
          })),
        ),
      edit: (id) => {
        select([id]);
        chapters((list) =>
          list.map((s) =>
            s.spaceCollapsed ? { ...s, spaceCollapsed: false } : s,
          ),
        );
      },
    });
    board.current = viewport;
    return () => {
      viewport.destroy();
      board.current = null;
    };
  }, []);
  useLayoutEffect(() => {
    const v = board.current!;
    v.current = current;
    v.snap = snap;
    v.update(visibles, path, ids);
  }, [current, snap, visibles, ids, path]);
  const commands: Obj[] = [];
  for (const id of changed) {
    const o = by.get(id);
    if (!o) continue;
    const frame: Obj = { x: o.x, y: o.y, w: o.w, h: o.h };
    if (o.number) {
      frame.note = notes.get(id) ?? "";
      frame.private = !!o.private;
    }
    commands.push({
      ...(o.number
        ? { type: "update_slide", slide_id: id }
        : { type: "set_scene", scene_id: o.scene }),
      patch: { frame },
    });
  }
  for (const [i, s] of sections.entries()) {
    const before = doc.sections[i];
    if (before === s) continue;
    const patch: Obj = {},
      unset: string[] = [];
    for (const k of ["spaceParentId", "spaceOverviewId", "spaceCollapsed"])
      if (s[k] !== before[k]) {
        if (!s[k]) unset.push(k);
        else patch[k] = s[k];
      }
    if (Object.keys(patch).length || unset.length)
      commands.push({ type: "update_section", section_id: s.id, patch, unset });
  }
  for (const row of all)
    if (routeDirty.has(row.id)) commands.push(record("routes", row));
  const invalid = all.some(
    (row) =>
      routeDirty.has(row.id) && (!row.slideIds.length || !row.title.trim()),
  );
  async function apply(open = false) {
    if (activate && route && route.id === fresh.id && !routeDirty.has(route.id))
      commands.push(record("routes", route));
    if (commands.length) await submit(tool, commands);
    else tool.close();
    if (activate) await send("page.route", route?.id ?? "defaultRoute");
    if (open && active?.number) await send("page.select", active.id);
  }
  function controls(
    id: string,
    Icon: typeof Plus,
    click: () => void,
    on?: boolean,
    disabled = false,
  ) {
    return (
      <IconButton label={t(id)} onClick={click} active={on} disabled={disabled}>
        <Icon size={17} />
      </IconButton>
    );
  }
  return (
    <ToolDialog
      tool={tool}
      wide
      disabled={invalid}
      reason={invalid ? t("routeNone") : ""}
      apply={() => apply()}
      secondary={
        <button
          disabled={!active?.number || invalid}
          onClick={() => apply(true)}
        >
          {t("mapGoEdit")}
        </button>
      }
    >
      <div className="atlas-controls">
        <input
          type="search"
          aria-label={t("mapFind")}
          placeholder={t("mapFind")}
          value={q}
          onChange={(e) => search(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && matches[0]) selectTile(matches[0].id);
          }}
        />
        <select
          aria-label={t("page")}
          value={active?.id ?? ""}
          onChange={(e) => selectTile(e.target.value)}
        >
          <option value="" disabled>
            {matches.length ? t("page") : t("mapNotFound")}
          </option>
          {matches.map((p) => (
            <option key={p.id} value={p.id}>
              {p.number || "◇"} {p.title}
            </option>
          ))}
        </select>
        {controls("zoomOut", ZoomOut, () => board.current?.zoom(0.8))}
        <output>{+(scale * 100).toFixed(1)}%</output>
        {controls("zoomIn", ZoomIn, () => board.current?.zoom(1.25))}
        {controls("mapFit", Maximize2, () => board.current?.fitAll())}
        {controls("mapNow", Crosshair, () => selectTile(current))}
        {controls(
          "mapFocus",
          Focus,
          () =>
            board.current?.fitAll(positions.filter((p) => ids.includes(p.id))),
          undefined,
          !ids.length,
        )}
        {controls("mapSnap", Magnet, () => magnet(!snap), snap)}
      </div>
      <div className="atlas-edit">
        <div ref={root} />
        <aside>
          <div className="atlas-tabs">
            {["mapCoordinate", "mapNest", "mapTrail"].map((k) => (
              <button aria-pressed={k === pane} key={k} onClick={() => tab(k)}>
                {t(k)}
              </button>
            ))}
          </div>
          {pane === "mapCoordinate" && (
            <>
              {active && (
                <>
                  <strong>
                    {active.title}
                    {ids.length > 1 ? "  × " + ids.length : ""}
                  </strong>
                  <div className="pair">
                    {(["x", "y"] as const).map((axis) => (
                      <label key={axis}>
                        {axis.toUpperCase()}
                        <input
                          type="number"
                          value={active[axis]}
                          step="any"
                          onChange={(e) => {
                            const delta = Number(e.target.value) - active[axis];
                            update(
                              positions
                                .filter((p) => ids.includes(p.id))
                                .map((p) => ({
                                  ...p,
                                  [axis]: p[axis] + delta,
                                })),
                            );
                          }}
                        />
                      </label>
                    ))}
                  </div>
                  {!!active.number && (
                    <>
                      <label className="check">
                        <input
                          type="checkbox"
                          checked={!!active.private}
                          onChange={(e) =>
                            update(
                              positions
                                .filter((p) => ids.includes(p.id))
                                .map((p) => ({
                                  ...p,
                                  private: e.target.checked,
                                })),
                            )
                          }
                        />
                        {t("mapPersonal")}
                      </label>
                      <label>
                        {t("mapPositionNote")}
                        <textarea
                          value={notes.get(active.id) ?? ""}
                          onChange={(e) => {
                            memo(new Map(notes).set(active.id, e.target.value));
                            mark(new Set([...changed, active.id]));
                          }}
                        />
                      </label>
                    </>
                  )}
                </>
              )}
              <button onClick={() => mark(new Set(positions.map((p) => p.id)))}>
                {t("mapCapture")} ({changed.size}/{positions.length})
              </button>
              <p className="hint">{t("mapDrag")}</p>
            </>
          )}
          {pane === "mapNest" && (
            <>
              <select
                aria-label={t("mapNest")}
                value={section?.id ?? ""}
                onChange={(e) => {
                  const s = sections.find((s) => s.id === e.target.value);
                  if (s?.slideIds.length) select([s.slideIds[0]]);
                }}
              >
                <option value="" disabled>
                  {t("section")}
                </option>
                {sections.map((s) => (
                  <option key={s.id} value={s.id} disabled={!s.slideIds.length}>
                    {s.title || s.id}
                  </option>
                ))}
              </select>
              {section && (
                <>
                  <label>
                    {t("mapParent")}
                    <select
                      value={section.spaceParentId ?? ""}
                      onChange={(e) =>
                        changeChapter(
                          section.id,
                          "spaceParentId",
                          e.target.value,
                        )
                      }
                    >
                      <option value="">{t("mapRoot")}</option>
                      {sections
                        .filter((s) => s.id !== section.id)
                        .map((s) => (
                          <option key={s.id} value={s.id}>
                            {s.title || s.id}
                          </option>
                        ))}
                    </select>
                  </label>
                  <label>
                    {t("mapOverview")}
                    <select
                      value={section.spaceOverviewId ?? ""}
                      onChange={(e) =>
                        changeChapter(
                          section.id,
                          "spaceOverviewId",
                          e.target.value,
                        )
                      }
                    >
                      <option value="">{t("mapFit")}</option>
                      {section.slideIds.map((id: string) => (
                        <option key={id} value={id}>
                          {by.get(id)?.title}
                        </option>
                      ))}
                    </select>
                  </label>
                  <label className="check">
                    <input
                      type="checkbox"
                      checked={!!section.spaceCollapsed}
                      onChange={(e) =>
                        changeChapter(
                          section.id,
                          "spaceCollapsed",
                          e.target.checked,
                        )
                      }
                    />
                    {t("mapFold")}
                  </label>
                  <button
                    onClick={() =>
                      board.current?.fitAll(
                        visibles.filter((o) => o.section === section.id),
                      )
                    }
                  >
                    {t("mapOverview")}
                  </button>
                </>
              )}
            </>
          )}
          {pane === "mapTrail" && (
            <>
              <select
                value={routeId}
                aria-label={t("mapTrail")}
                onChange={(e) => choose(e.target.value)}
              >
                <option value="">{t("defaultRoute")}</option>
                {all.map((r) => (
                  <option value={r.id} key={r.id}>
                    {r.title}
                  </option>
                ))}
              </select>
              {route && (
                <input
                  aria-label={t("routeNew")}
                  value={route.title}
                  onChange={(e) => changeRoute({ title: e.target.value })}
                />
              )}
              <label className="check">
                <input
                  type="checkbox"
                  checked={activate}
                  onChange={(e) => useRoute(e.target.checked)}
                />
                {t("mapUseRoute")}
              </label>
              <button
                disabled={!active?.number}
                onClick={() =>
                  replace([...path, ...ids.filter((id) => by.get(id)?.number)])
                }
              >
                {t("mapLink")}
              </button>
              {path.map((id, i) => (
                <div className="atlas-entry" key={i}>
                  <button
                    title={by.get(id)?.title}
                    onClick={() => selectTile(id)}
                  >
                    {i + 1} {by.get(id)?.title}
                  </button>
                  {controls(
                    "moveUpOne",
                    ArrowUp,
                    () => replace(reorder(path, i, i - 1)),
                    undefined,
                    !i,
                  )}
                  {controls(
                    "moveDownOne",
                    ArrowDown,
                    () => replace(reorder(path, i, i + 1)),
                    undefined,
                    i === path.length - 1,
                  )}
                  {controls(
                    "delete",
                    Trash2,
                    () => replace(path.filter((_, k) => k !== i)),
                    undefined,
                    path.length === 1,
                  )}
                </div>
              ))}
            </>
          )}
        </aside>
      </div>
    </ToolDialog>
  );
}

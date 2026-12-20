import { useEffect, useLayoutEffect, useRef, useState } from "react";
import {
  AlertTriangle,
  ChevronRight,
  Ellipsis,
  EyeOff,
  FolderPlus,
  MousePointerClick,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
} from "lucide-react";
import type { PageInfo, Section } from "../generated";
import { Deck, type Plan } from "../engine/plan";
import { Scene } from "../engine/scene";
import { Display } from "../engine/display";
import { call, send, type View } from "../bridge";
import { translate } from "../i18n";
import { IconButton } from "./toolbar";
import "./pages.css";

function Thumbnail({ page, view }: { page: PageInfo; view: View }) {
  const host = useRef<HTMLDivElement>(null);
  const [near, show] = useState(false);
  const { width, height } = view.plan.document.meta.viewport ?? {
    width: 1280,
    height: 720,
  };
  useEffect(() => {
    const el = host.current!;
    const observer = new IntersectionObserver(
      ([entry]) => show(entry.isIntersecting),
      { rootMargin: "220px 0px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  useEffect(() => {
    if (!near) return;
    const el = host.current!;
    let cancelled = false,
      scene: Display | undefined;
    const measure = () => {
      if (scene) scene.resize(el.clientWidth / width);
    };
    const ro = new ResizeObserver(measure);
    const render = async () => {
      const plan =
        page.id === view.navigator?.current && !view.navigator.trail?.length
          ? view.plan
          : await call<Plan>("Thumbnail", page.id, view.revision);
      if (cancelled || !plan) return;
      const deck = new Deck({ ...plan, steps: [] });
      scene = new Display(new Scene(deck, el), view.prefs.language);
      scene.still(0);
      measure();
      ro.observe(el);
    };
    render().catch((e) => {
      if (!cancelled && !String(e).includes("CONFLICT"))
        el.dataset.error = "true";
    });
    return () => {
      cancelled = true;
      ro.disconnect();
      scene?.destroy();
    };
  }, [near, page.id, view.revision, width, height, view.prefs.language]);
  return (
    <div
      className="thumbnail"
      aria-hidden
      ref={host}
      style={{ aspectRatio: width + "/" + height }}
    />
  );
}

type Context = { id: string; section: boolean; x: number; y: number };
type Rename = { id: string; section: boolean; title: string };

export function SlideList({ view }: { view: View }) {
  const nav = view.navigator!,
    t = translate(view.prefs.language);
  const [collapsed, collapse] = useState(false);
  const [menu, open] = useState<Context>();
  const [rename, edit] = useState<Rename>();
  const [picked, pick] = useState([nav.current]);
  const [over, dragOver] = useState("");
  const rail = useRef<HTMLElement>(null),
    anchor = useRef(nav.current);
  const pages = nav.sections.flatMap((s) => s.pages ?? []);
  const current = pages.findIndex((p) => p.id === nav.current);
  const locked = view.readOnly;
  useLayoutEffect(() => {
    pick((old) =>
      old.includes(nav.current)
        ? old.filter((id) => pages.some((p) => p.id === id))
        : [nav.current],
    );
    rail.current
      ?.querySelector<HTMLElement>(".page.active")
      ?.scrollIntoView({ block: "nearest" });
  }, [nav.current, collapsed, view.revision]);
  useEffect(() => {
    if (!menu) return;
    const close = (e: PointerEvent) => {
      if (!(e.target as Element).closest(".page-menu")) open(undefined);
    };
    document.addEventListener("pointerdown", close, true);
    return () => document.removeEventListener("pointerdown", close, true);
  }, [menu]);
  function context(e: React.MouseEvent, id: string, section = false) {
    e.preventDefault();
    e.stopPropagation();
    if (!section && !picked.includes(id)) {
      pick([id]);
      anchor.current = id;
    }
    rail.current?.focus({ preventScroll: true });
    open({ id, section, x: e.clientX, y: e.clientY });
  }
  function choose(e: React.MouseEvent, p: PageInfo) {
    rail.current?.focus({ preventScroll: true });
    if (e.shiftKey) {
      const start = pages.findIndex((page) => page.id === anchor.current);
      const end = pages.indexOf(p);
      pick(
        pages
          .slice(Math.max(0, Math.min(start, end)), Math.max(start, end) + 1)
          .map((page) => page.id),
      );
    } else if (e.ctrlKey || e.metaKey) {
      if (picked.includes(p.id) && picked.length > 1) {
        const rest = picked.filter((id) => id !== p.id);
        pick(rest);
        if (nav.current === p.id) send("page.select", rest[0]);
        return;
      }
      pick([...new Set([...picked, p.id])]);
    } else {
      pick([p.id]);
      anchor.current = p.id;
    }
    if (nav.current !== p.id) send("page.select", p.id);
  }
  function run(action: string, id = nav.current, section = false) {
    open(undefined);
    const entry = section
      ? nav.sections.find((s) => s.id === id)
      : pages.find((p) => p.id === id);
    if (!entry) return;
    const ids = picked.includes(id)
      ? pages.filter((p) => picked.includes(p.id)).map((p) => p.id)
      : [id];
    const cmd = (k: string, extra = {}) =>
      send("page." + k, { id, ids, ...extra });
    switch (action) {
      case "rename":
      case "sectionRename":
        edit({ id, section, title: entry.title });
        return;
      case "newSlide":
        return cmd("add");
      case "newSection":
        return cmd("section");
      case "newSectionPage":
        return cmd("add", { section: id });
      case "hideSection":
      case "showSection":
        return cmd("sectionEdit", { patch: { hidden: !entry.hidden } });
      case "sectionMoveUp":
      case "sectionMoveDown": {
        const at =
          nav.sections.findIndex((s) => s.id === id) +
          (action === "sectionMoveUp" ? -2 : 1);
        return cmd("sectionMove", { after: nav.sections[at]?.id ?? null });
      }
      case "hiddenPage":
      case "showPage":
        return cmd("edit", { patch: { hidden: !entry.hidden } });
      case "continueCopy":
        return cmd("continue");
      case "cutPage":
        return cmd("cut");
      default:
        return cmd(action);
    }
  }
  function key(e: React.KeyboardEvent) {
    if (
      e.nativeEvent.isComposing ||
      e.keyCode === 229 ||
      e.target instanceof HTMLInputElement
    )
      return;
    const ctrl = e.ctrlKey || e.metaKey;
    if (e.key === "Escape") {
      open(undefined);
      pick([nav.current]);
      return;
    }
    if (e.key === "ArrowUp" || e.key === "ArrowDown") {
      e.preventDefault();
      const go = pages[current + (e.key === "ArrowUp" ? -1 : 1)];
      if (go) {
        pick([go.id]);
        anchor.current = go.id;
        send("page.select", go.id);
      }
      return;
    }
    if (locked) return;
    if (ctrl && e.key.toLowerCase() === "a") {
      e.preventDefault();
      pick(pages.map((p) => p.id));
      return;
    }
    const op = ctrl
      ? (
          {
            m: "newSlide",
            d: "duplicate",
            c: "copy",
            v: "paste",
            x: "cutPage",
            z: e.shiftKey ? "redo" : "undo",
            y: "redo",
            s: e.shiftKey ? "saveAs" : "save",
          } as Record<string, string>
        )[e.key.toLowerCase()]
      : e.key === "Delete" || e.key === "Backspace"
        ? "delete"
        : e.key === "F2"
          ? "rename"
          : "";
    if (!op) return;
    e.preventDefault();
    if (!e.repeat) {
      if (["undo", "redo", "save", "saveAs"].includes(op)) send(op);
      else run(op);
    }
  }
  function title(item: PageInfo | Section, section = false) {
    if (rename?.id === item.id && rename.section === section) {
      const finish = (e: HTMLInputElement) => {
        if (e.dataset.finished) return;
        e.dataset.finished = "1";
        edit(undefined);
        if (e.value !== item.title)
          send(section ? "page.sectionEdit" : "page.edit", {
            id: item.id,
            patch: { title: e.value },
          });
        rail.current?.focus({ preventScroll: true });
      };
      return (
        <input
          autoFocus
          className="rename"
          aria-label={t("rename")}
          defaultValue={item.title}
          onFocus={(e) => e.target.select()}
          onClick={(e) => e.stopPropagation()}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing || e.keyCode === 229) return;
            if (e.key === "Enter") finish(e.currentTarget);
            if (e.key === "Escape") {
              e.currentTarget.dataset.finished = "1";
              edit(undefined);
            }
          }}
          onBlur={(e) => finish(e.currentTarget)}
        />
      );
    }
    return (
      <span
        className="nav-title"
        title={item.title || t("editPageTitle")}
        onDoubleClick={() => {
          if (!locked) run("rename", item.id, section);
        }}
      >
        {item.title ||
          (section
            ? t("sectionName")
            : t("page") + " " + (item as PageInfo).number)}
      </span>
    );
  }
  function drop(e: React.DragEvent, section: Section, p?: PageInfo) {
    e.preventDefault();
    dragOver("");
    const text = e.dataTransfer.getData("application/x-deziro-pages");
    if (locked || !text) return;
    const list = JSON.parse(text) as string[];
    const pos = p
      ? section.pages.indexOf(p) +
        (e.clientY >
        e.currentTarget.getBoundingClientRect().top +
          e.currentTarget.clientHeight / 2
          ? 1
          : 0)
      : 0;
    const after =
      section.pages
        .slice(0, pos)
        .filter((x) => !list.includes(x.id))
        .at(-1)?.id ?? null;
    send("page.move", { ids: list, section: section.id, after });
  }
  const hidden = menu?.section
    ? nav.sections.find((s) => s.id === menu.id)?.hidden
    : pages.find((p) => p.id === menu?.id)?.hidden;
  const options = menu?.section
    ? [
        "sectionRename",
        "newSectionPage",
        "newSection",
        "sectionMoveUp",
        "sectionMoveDown",
        hidden ? "showSection" : "hideSection",
        "sectionDelete",
      ]
    : [
        "newSlide",
        "rename",
        "duplicate",
        "continueCopy",
        "cutPage",
        "copy",
        "paste",
        hidden ? "showPage" : "hiddenPage",
        "delete",
      ];
  return (
    <aside
      className={"slide-list" + (collapsed ? " collapsed" : "")}
      ref={rail}
      tabIndex={0}
      aria-label={t("pages")}
      onKeyDown={key}
    >
      <div className="float nav-actions">
        {!collapsed && (
          <>
            <IconButton
              label={t("newSlide")}
              shortcut="Ctrl+M"
              disabled={locked}
              onClick={() => run("newSlide")}
            >
              <Plus />
            </IconButton>
            <IconButton
              label={t("newSection")}
              disabled={locked}
              onClick={() => run("newSection")}
            >
              <FolderPlus />
            </IconButton>
          </>
        )}
        <IconButton
          label={t(collapsed ? "expandPages" : "collapsePages")}
          onClick={() => collapse(!collapsed)}
        >
          {collapsed ? <PanelLeftOpen /> : <PanelLeftClose />}
        </IconButton>
      </div>
      {!collapsed && (
        <div className="page-scroll">
          {nav.sections.map((sec) => (
            <div key={sec.id}>
              <div
                className="section-heading"
                onContextMenu={(e) => context(e, sec.id, true)}
                onDragOver={(e) => e.preventDefault()}
                onDrop={(e) => drop(e, sec)}
              >
                <div className="section-name">
                  <button
                    aria-label={sec.title || t("sectionName")}
                    onClick={() =>
                      send("page.sectionEdit", {
                        id: sec.id,
                        patch: { collapsed: !sec.collapsed },
                      })
                    }
                    aria-expanded={!sec.collapsed}
                    disabled={locked}
                  >
                    <ChevronRight size={13} />
                  </button>
                  {title(sec, true)}
                </div>
                <span className="float nav-more">
                  <IconButton
                    label={t("more")}
                    disabled={locked}
                    onClick={(e) => context(e, sec.id, true)}
                  >
                    <Ellipsis />
                  </IconButton>
                </span>
              </div>
              {!sec.collapsed &&
                sec.pages.map((p) => (
                  <div
                    key={p.id}
                    className={
                      "page" +
                      (p.id === nav.current ? " active" : "") +
                      (picked.includes(p.id) ? " picked" : "") +
                      (p.hidden ? " hidden-page" : "") +
                      (p.id === over ? " drag-over" : "")
                    }
                    role="option"
                    aria-current={p.id === nav.current ? "page" : undefined}
                    aria-selected={picked.includes(p.id)}
                    aria-label={p.number + " " + p.title}
                    draggable={!locked && !rename}
                    onDragStart={(e) => {
                      const ids = picked.includes(p.id)
                        ? pages
                            .filter((q) => picked.includes(q.id))
                            .map((q) => q.id)
                        : [p.id];
                      e.dataTransfer.setData(
                        "application/x-deziro-pages",
                        JSON.stringify(ids),
                      );
                      e.dataTransfer.effectAllowed = "move";
                    }}
                    onDragEnd={() => dragOver("")}
                    onDragOver={(e) => {
                      e.preventDefault();
                      dragOver(p.id);
                    }}
                    onDrop={(e) => drop(e, sec, p)}
                    onClick={(e) => choose(e, p)}
                    onContextMenu={(e) => context(e, p.id)}
                  >
                    <div className="page-row">
                      <span>{p.number}</span>
                      {title(p)}
                      {p.hidden && (
                        <EyeOff size={13} aria-label={t("hiddenMark")} />
                      )}
                      {p.interactive && (
                        <MousePointerClick
                          size={13}
                          aria-label={t("interactive")}
                        />
                      )}
                      {p.warning && (
                        <AlertTriangle size={13} aria-label={t("warning")} />
                      )}
                      {p.steps > 0 && <small>{p.steps}</small>}
                    </div>
                    <Thumbnail page={p} view={view} />
                    <span className="float nav-more">
                      <IconButton
                        label={t("more")}
                        disabled={locked}
                        onClick={(e) => context(e, p.id)}
                      >
                        <Ellipsis />
                      </IconButton>
                    </span>
                  </div>
                ))}
            </div>
          ))}
        </div>
      )}
      {menu && !locked && (
        <div
          className="page-menu"
          role="menu"
          style={{
            left: Math.min(menu.x, innerWidth - 215),
            top: Math.max(
              4,
              Math.min(menu.y, innerHeight - 32 * options.length - 14),
            ),
          }}
        >
          {options.map((op) => (
            <button
              type="button"
              key={op}
              role="menuitem"
              disabled={
                (op === "delete" && picked.length >= pages.length) ||
                (op === "sectionDelete" && nav.sections.length === 1) ||
                (op === "sectionMoveUp" && nav.sections[0]?.id === menu.id) ||
                (op === "sectionMoveDown" &&
                  nav.sections.at(-1)?.id === menu.id)
              }
              onClick={() => run(op, menu.id, menu.section)}
            >
              {t(op)}
            </button>
          ))}
        </div>
      )}
    </aside>
  );
}

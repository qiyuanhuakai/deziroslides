import { Structure, StructureTabs, type StructureMode } from "./structure";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  AlertTriangle,
  Play,
  Presentation,
  GalleryHorizontalEnd,
  Map as SpaceMapIcon,
  ArrowUp,
  ArrowDown,
  CheckSquare,
  Copy,
  CopyPlus,
  ClipboardPaste,
  FilePlus2,
  FolderOpen,
  FolderClosed,
  Link2,
  Eye,
  Pencil,
  Scissors,
  Trash2,
  type LucideIcon,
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
import { tool } from "./authoring";
import { IconButton } from "./toolbar";
import "../menu.css";
import "./pages.css";

const actions: Record<string, [LucideIcon, string?]> = {
  playStart: [Presentation, "F5"],
  current: [Play, "Shift+F5"],
  newSlide: [FilePlus2, "Ctrl+M"],
  newSectionPage: [FilePlus2, "Ctrl+M"],
  newSection: [FolderPlus],
  rename: [Pencil, "F2"],
  sectionRename: [Pencil, "F2"],
  duplicate: [CopyPlus, "Ctrl+D"],
  sectionDuplicate: [CopyPlus, "Ctrl+D"],
  continueCopy: [Link2],
  cutPage: [Scissors, "Ctrl+X"],
  sectionCut: [Scissors, "Ctrl+X"],
  copy: [Copy, "Ctrl+C"],
  sectionCopy: [Copy, "Ctrl+C"],
  paste: [ClipboardPaste, "Ctrl+V"],
  pasteHere: [ClipboardPaste, "Ctrl+V"],
  sectionMoveUp: [ArrowUp],
  sectionMoveDown: [ArrowDown],
  collapseSection: [FolderClosed],
  expandSection: [FolderOpen],
  showPage: [Eye],
  hiddenPage: [EyeOff],
  showSection: [Eye],
  hideSection: [EyeOff],
  delete: [Trash2, "Del"],
  sectionDelete: [Trash2, "Del"],
};
function MenuItem({ id, label }: { id: string; label: string }) {
  const [Glyph, keys] = actions[id] ?? [CheckSquare];
  return (
    <>
      <Glyph size={15} aria-hidden />
      <span>{label}</span>
      {keys && <kbd aria-hidden>{keys}</kbd>}
    </>
  );
}

// Cache lightweight base plans only within the active revision. Off-screen
// media and entire subdecks are released with their rendering context.
class ThumbnailCache {
  private items = new Map<string, Promise<Plan>>();
  constructor(private revision: number) {}
  async fetch(id: string) {
    const prev = this.items.get(id);
    if (prev) {
      this.items.delete(id);
      this.items.set(id, prev);
      return prev;
    }
    const request = call<Plan>("Thumbnail", id, this.revision);
    this.items.set(id, request);
    if (this.items.size > 16)
      this.items.delete(this.items.keys().next().value!);
    try {
      const plan = await request;
      const meta = plan?.document.meta;
      if (
        (!meta || meta["x-assets"] || meta["x-subplans"]) &&
        this.items.get(id) === request
      )
        this.items.delete(id);
      return plan;
    } catch (e) {
      if (this.items.get(id) === request) this.items.delete(id);
      throw e;
    }
  }
}
function Thumbnail({
  page,
  view,
  cache,
}: {
  page: PageInfo;
  view: View;
  cache: ThumbnailCache;
}) {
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
      { root: el.closest(".page-scroll"), rootMargin: "160px 0px" },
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
    let preview: HTMLImageElement | undefined;
    const render = async () => {
      if (page.id !== view.navigator?.current) {
        const stored = await call<string>(
          "StoredPreview",
          page.id,
          view.revision,
        ).catch(() => "");
        if (cancelled) return;
        if (
          typeof stored === "string" &&
          stored.startsWith("data:image/webp;base64,")
        ) {
          preview = document.createElement("img");
          preview.className = "stored-preview";
          preview.alt = "";
          preview.src = stored;
          el.append(preview);
          return;
        }
      }
      const plan =
        page.id === view.navigator?.current && !view.navigator.trail?.length
          ? view.plan
          : await cache.fetch(page.id);
      if (cancelled || !plan) return;
      delete el.dataset.error;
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
      preview?.remove();
    };
  }, [
    near,
    page.id,
    cache,
    width,
    height,
    view.prefs.language,
    page.id === view.navigator?.current,
  ]);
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

export function SlideList({
  view,
  sorting,
  thumbScale,
  normal,
}: {
  view: View;
  sorting: boolean;
  thumbScale: number;
  normal: () => void;
}) {
  const nav = view.navigator!,
    t = translate(view.prefs.language);
  const cache = useMemo(
    () => new ThumbnailCache(view.revision),
    [view.revision],
  );
  const [compact, collapse] = useState(false);
  const collapsed = compact && !sorting;
  const [structure, setStructure] = useState<StructureMode>("structurePages");
  const useTree = !collapsed && !sorting && structure !== "structurePages";
  const [menu, open] = useState<Context>();
  const [rename, edit] = useState<Rename>();
  const [picked, pick] = useState([nav.current]);
  const [over, dragOver] = useState("");
  const [selectedSections, setSections] = useState<string[]>([]);
  const sectionAnchor = useRef("");
  const selected = nav.sections.filter((s) => selectedSections.includes(s.id));
  const selectedSlides = selected.flatMap((s) => s.pages);
  const activeSection = selectedSections.at(-1);
  const sectionIds = (id: string) =>
    selectedSections.includes(id) ? selected.map((s) => s.id) : [id];
  const visible = nav.sections.flatMap((s) =>
    !collapsed && s.collapsed ? [] : s.pages,
  );
  useLayoutEffect(() => {
    setSections([]);
    sectionAnchor.current = "";
  }, [nav.current]);
  useLayoutEffect(() => {
    setSections((old) =>
      old.filter((id) => nav.sections.some((s) => s.id === id)),
    );
  }, [view.revision]);

  const rail = useRef<HTMLElement>(null),
    anchor = useRef(nav.current);
  useLayoutEffect(() => {
    if (sorting) rail.current?.focus({ preventScroll: true });
  }, [sorting]);
  const pages = nav.sections.flatMap((s) => s.pages ?? []);

  // Resolve adjacent plans on idle without keeping their off-screen DOM alive.
  useEffect(() => {
    const i = pages.findIndex((p) => p.id === nav.current);
    const timer = setTimeout(() => {
      for (const next of [pages[i - 1], pages[i + 1]]) {
        if (next && !rail.current?.querySelectorAll(".page.active").length)
          continue;
        if (
          next &&
          !rail.current?.querySelector(
            `.page[aria-label^="${next.number} "] .thumbnail .stage`,
          )
        )
          void cache.fetch(next.id).catch(() => {});
      }
    }, 140);
    return () => clearTimeout(timer);
  }, [cache, nav.current, collapsed]);
  const popup = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = popup.current;
    if (!menu || !el) return;
    const position = () => {
      const { offsetWidth: w, offsetHeight: h } = el;
      el.style.left = Math.max(4, Math.min(menu.x, innerWidth - w - 6)) + "px";
      el.style.top = Math.max(4, Math.min(menu.y, innerHeight - h - 6)) + "px";
    };
    position();
    const resize = new ResizeObserver(position);
    resize.observe(el);
    window.addEventListener("resize", position);
    return () => {
      resize.disconnect();
      window.removeEventListener("resize", position);
    };
  }, [menu]);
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
  }, [nav.current, collapsed, view.revision, sorting, thumbScale]);
  useEffect(() => {
    if (!menu) return;
    rail.current
      ?.querySelector<HTMLButtonElement>(".page-menu button:enabled")
      ?.focus({ preventScroll: true });
    const close = (e: PointerEvent) => {
      if (!(e.target as Element).closest(".page-menu")) open(undefined);
    };
    document.addEventListener("pointerdown", close, true);
    return () => document.removeEventListener("pointerdown", close, true);
  }, [menu]);
  function context(e: React.MouseEvent, id: string, section = false) {
    e.preventDefault();
    e.stopPropagation();
    if (section) {
      if (!selectedSections.includes(id)) {
        setSections([id]);
        sectionAnchor.current = id;
      }
    } else setSections([]);
    if (!section && !picked.includes(id)) {
      pick([id]);
      anchor.current = id;
    }
    rail.current?.focus({ preventScroll: true });
    const r = e.currentTarget.getBoundingClientRect();
    open({ id, section, x: e.clientX || r.right, y: e.clientY || r.top });
  }
  function selectSection(
    e: React.MouseEvent | React.KeyboardEvent,
    id: string,
  ) {
    rail.current?.focus({ preventScroll: true });
    const keys = nav.sections.map((s) => s.id);
    const start = keys.indexOf(sectionAnchor.current),
      end = keys.indexOf(id);
    if (e.shiftKey && start >= 0) {
      const range = keys.slice(Math.min(start, end), Math.max(start, end) + 1);
      setSections(start > end ? range.reverse() : range);
    } else {
      sectionAnchor.current = id;
      if (e.ctrlKey || e.metaKey)
        setSections((values) =>
          values.includes(id)
            ? values.filter((k) => k !== id)
            : [...values, id],
        );
      else setSections([id]);
    }
  }
  function choose(e: React.MouseEvent, p: PageInfo) {
    setSections([]);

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
    rail.current?.focus({ preventScroll: true });
    const entry = section
      ? nav.sections.find((s) => s.id === id)
      : pages.find((p) => p.id === id);
    if (!entry) return;
    const ids = section
      ? sectionIds(id)
      : picked.includes(id)
        ? pages.filter((p) => picked.includes(p.id)).map((p) => p.id)
        : [id];
    const cmd = (k: string, extra = {}) =>
      send("page." + k, { id, ids, ...extra });
    switch (action) {
      case "playStart":
        return send("play");
      case "current":
        if (id === nav.current) return send("current");
        return send("page.select", id).then(() => send("current"));
      case "rename":
      case "sectionRename":
        collapse(false);
        edit({ id, section, title: entry.title });
        return;
      case "newSlide":
        return cmd("add");
      case "newSection":
        return cmd("section", section ? { section: id } : {});
      case "newSectionPage":
        return cmd("add", { section: id });
      case "expandSection":
      case "collapseSection":
        return cmd("sectionEdit", {
          patch: { collapsed: action === "collapseSection" },
        });
      case "pasteHere":
        return cmd("paste", { section: id });
      case "hideSection":
      case "showSection":
        return cmd("sectionEdit", { patch: { hidden: !entry.hidden } });
      case "sectionMoveUp":
      case "sectionMoveDown": {
        const keys = nav.sections.map((s) => s.id),
          first = keys.indexOf(ids[0]),
          last = keys.indexOf(ids.at(-1)!);
        const at = action === "sectionMoveUp" ? first - 2 : last + 1;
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
      e.preventDefault();
      if (sorting && !menu && !selected.length && picked.length <= 1) normal();
      open(undefined);
      setSections([]);
      pick([nav.current]);
      return;
    }
    if (
      sorting &&
      e.key === "Enter" &&
      !menu &&
      !activeSection &&
      !(e.target as Element).closest("button")
    ) {
      e.preventDefault();
      normal();
      return;
    }
    if (e.key === "F5") {
      e.preventDefault();
      send(e.shiftKey ? "current" : "play");
      return;
    }
    const vertical = e.key === "ArrowUp" || e.key === "ArrowDown";
    if (
      vertical ||
      (sorting && (e.key === "ArrowLeft" || e.key === "ArrowRight"))
    ) {
      e.preventDefault();
      const offset = e.key === "ArrowUp" || e.key === "ArrowLeft" ? -1 : 1;
      if (activeSection) {
        const i =
          nav.sections.findIndex((s) => s.id === activeSection) + offset;
        const next = nav.sections[i];
        if (next) {
          selectSection(e, next.id);
          rail.current
            ?.querySelectorAll(".section-heading")
            [i]?.scrollIntoView({ block: "nearest" });
        }
        return;
      }
      const current = visible.findIndex((p) => p.id === nav.current);
      let target = current + offset;
      if (sorting && vertical && current >= 0) {
        const tiles = Array.from(
          rail.current!.querySelectorAll<HTMLElement>(".page"),
        );
        const from = tiles[current];
        if (!from) return;
        while (tiles[target]?.offsetTop === from.offsetTop) target += offset;
        const next = tiles[target];
        if (!next) return;
        while (
          tiles[target + offset]?.offsetTop === next.offsetTop &&
          Math.abs(tiles[target + offset].offsetLeft - from.offsetLeft) <
            Math.abs(tiles[target].offsetLeft - from.offsetLeft)
        )
          target += offset;
      }
      const go = visible[target];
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
      if (activeSection) setSections(nav.sections.map((s) => s.id));
      else pick(pages.map((p) => p.id));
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
      else if (activeSection) {
        const commands: Record<string, string> = {
          newSlide: "newSectionPage",
          duplicate: "sectionDuplicate",
          copy: "sectionCopy",
          paste: "pasteHere",
          cutPage: "sectionCut",
          delete: "sectionDelete",
          rename: "sectionRename",
        };
        if (commands[op]) run(commands[op], activeSection, true);
      } else run(op, menu && !menu.section ? menu.id : nav.current);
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
    if (locked) return;
    const payload = (kind: string, allowed: { id: string }[]) => {
      const raw = e.dataTransfer.getData(kind);
      if (!raw) return [];
      try {
        const ids: unknown = JSON.parse(raw);
        if (!Array.isArray(ids)) return [];
        const ordered = allowed
          .filter((x) => ids.includes(x.id))
          .map((x) => x.id);
        return ordered.length === ids.length ? ordered : [];
      } catch {
        return [];
      }
    };
    const parts = payload("application/x-deziro-sections", nav.sections);
    if (parts.length) {
      if (parts.includes(section.id)) return;
      const i = nav.sections.indexOf(section);
      const below =
        e.clientY >
        e.currentTarget.getBoundingClientRect().top +
          e.currentTarget.clientHeight / 2;
      const after =
        nav.sections
          .slice(0, i + (below ? 1 : 0))
          .filter((s) => !parts.includes(s.id))
          .at(-1)?.id ?? null;
      send("page.sectionMove", { ids: parts, after });
      return;
    }
    const list = payload("application/x-deziro-pages", pages);
    if (!list.length) return;
    const rect = e.currentTarget.getBoundingClientRect();
    const afterHalf = sorting
      ? e.clientX > rect.left + rect.width / 2
      : e.clientY > rect.top + rect.height / 2;
    const pos = p ? section.pages.indexOf(p) + (afterHalf ? 1 : 0) : 0;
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
        "sectionDuplicate",
        "sectionCopy",
        "sectionCut",
        "pasteHere",
        "sectionMoveUp",
        "sectionMoveDown",
        nav.sections.find((s) => s.id === menu.id)?.collapsed
          ? "expandSection"
          : "collapseSection",
        hidden ? "showSection" : "hideSection",
        "sectionDelete",
      ]
    : [
        "newSlide",
        "rename",
        "duplicate",
        "continueCopy",
        "playStart",
        "current",
        "cutPage",
        "copy",
        "paste",
        hidden ? "showPage" : "hiddenPage",
        "delete",
      ];
  return (
    <aside
      className={
        "slide-list" + (sorting ? " sorter" : collapsed ? " collapsed" : "")
      }
      style={
        sorting
          ? ({
              "--tile": Math.round(222 * thumbScale) + "px",
            } as React.CSSProperties)
          : undefined
      }
      ref={rail}
      tabIndex={0}
      aria-label={t("pages")}
      onKeyDown={useTree ? undefined : key}
    >
      <div className="float nav-actions">
        {!collapsed && (
          <>
            <IconButton
              label={t(activeSection ? "newSectionPage" : "newSlide")}
              shortcut="Ctrl+M"
              disabled={locked}
              onClick={() =>
                activeSection
                  ? run("newSectionPage", activeSection, true)
                  : run("newSlide")
              }
            >
              <Plus />
            </IconButton>
            <IconButton
              label={t("newSection")}
              disabled={locked}
              onClick={() => run("newSection", activeSection, !!activeSection)}
            >
              <FolderPlus />
            </IconButton>
          </>
        )}
        {!collapsed && (
          <IconButton
            label={t("motionTransition")}
            disabled={locked}
            onClick={() =>
              tool("motionTransition", undefined, {
                slides: selected.length
                  ? selectedSlides.map((p) => p.id)
                  : picked,
              })
            }
          >
            <GalleryHorizontalEnd />
          </IconButton>
        )}
        {!collapsed && (
          <IconButton
            label={t("spaceMap")}
            disabled={locked}
            onClick={() => tool("spaceMap")}
          >
            <SpaceMapIcon />
          </IconButton>
        )}
        {sorting ? (
          <strong className="sorter-name">{t("sorterView")}</strong>
        ) : (
          <IconButton
            label={t(collapsed ? "expandPages" : "collapsePages")}
            onClick={() => collapse(!collapsed)}
          >
            {collapsed ? <PanelLeftOpen /> : <PanelLeftClose />}
          </IconButton>
        )}
      </div>
      {!collapsed && !sorting && (
        <StructureTabs
          view={view}
          mode={structure}
          set={(v) => {
            open(undefined);
            setStructure(v);
          }}
        />
      )}
      {useTree && <Structure view={view} mode={structure} />}
      {!useTree &&
        !collapsed &&
        (selected.length > 1 || (!selected.length && picked.length > 1)) && (
          <div className="picked-count" role="status">
            {t(selected.length ? "selectedSections" : "selectedPages")} ·{" "}
            {selected.length || picked.length}
          </div>
        )}
      <div
        className="page-scroll"
        hidden={useTree}
        role="listbox"
        aria-label={t("pages")}
        aria-multiselectable="true"
      >
        {nav.sections.map((sec) => (
          <div key={sec.id}>
            <div
              className={
                "section-heading" +
                (selectedSections.includes(sec.id) ? " picked" : "") +
                (over === "section:" + sec.id ? " drag-over" : "")
              }
              role="option"
              title={t("sectionPickHint")}
              aria-selected={selectedSections.includes(sec.id)}
              aria-label={sec.title || t("sectionName")}
              draggable={!locked && !rename}
              onClick={(e) => selectSection(e, sec.id)}
              onDragStart={(e) => {
                const ids = sectionIds(sec.id);
                setSections(ids);
                e.dataTransfer.setData(
                  "application/x-deziro-sections",
                  JSON.stringify(ids),
                );
                e.dataTransfer.effectAllowed = "move";
              }}
              onDragEnd={() => dragOver("")}
              onContextMenu={(e) => context(e, sec.id, true)}
              onDragOver={(e) => {
                e.preventDefault();
                dragOver("section:" + sec.id);
              }}
              onDrop={(e) => drop(e, sec)}
            >
              <div className="section-name">
                <span className="float disclosure">
                  <IconButton
                    label={
                      t(sec.collapsed ? "expandSection" : "collapseSection") +
                      " · " +
                      (sec.title || t("sectionName"))
                    }
                    expanded={!sec.collapsed}
                    disabled={locked}
                    onClick={(e) => {
                      e.stopPropagation();
                      send("page.sectionEdit", {
                        id: sec.id,
                        patch: { collapsed: !sec.collapsed },
                      });
                    }}
                  >
                    <ChevronRight />
                  </IconButton>
                </span>
                {title(sec, true)}
                {sec.hidden && (
                  <EyeOff size={13} aria-label={t("hiddenMark")} />
                )}
                {sec.collapsed && <small>{sec.pages.length}</small>}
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
            {(collapsed || !sec.collapsed) &&
              sec.pages.map((p) => (
                <div
                  key={p.id}
                  className={
                    "page" +
                    (p.id === nav.current ? " active" : "") +
                    ((
                      selected.length
                        ? selectedSlides.includes(p)
                        : picked.includes(p.id)
                    )
                      ? " picked"
                      : "") +
                    (p.hidden ? " hidden-page" : "") +
                    (p.id === over ? " drag-over" : "")
                  }
                  role="option"
                  aria-current={p.id === nav.current ? "page" : undefined}
                  aria-selected={
                    selected.length
                      ? selectedSlides.includes(p)
                      : picked.includes(p.id)
                  }
                  title={collapsed ? p.number + "  " + p.title : undefined}
                  aria-label={p.number + " " + p.title}
                  draggable={!locked && !rename}
                  onDragStart={(e) => {
                    setSections([]);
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
                    dragOver(
                      e.dataTransfer.types.includes(
                        "application/x-deziro-sections",
                      )
                        ? "section:" + sec.id
                        : p.id,
                    );
                  }}
                  onDrop={(e) => drop(e, sec, p)}
                  onClick={(e) => choose(e, p)}
                  onDoubleClick={(e) => {
                    if (
                      sorting &&
                      !(e.target as Element).closest("input,button")
                    )
                      normal();
                  }}
                  onContextMenu={(e) => context(e, p.id)}
                >
                  {collapsed ? (
                    <span className="mini-number">{p.number}</span>
                  ) : (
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
                  )}
                  <Thumbnail page={p} view={view} cache={cache} />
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
      {!useTree && menu && !locked && (
        <div
          ref={popup}
          className="page-menu dz-menu"
          role="menu"
          onKeyDown={(e) => {
            const buttons = Array.from(
              e.currentTarget.querySelectorAll<HTMLButtonElement>(
                "button:enabled",
              ),
            );
            const i = buttons.indexOf(
              document.activeElement as HTMLButtonElement,
            );
            if (["Escape", "Tab"].includes(e.key)) {
              open(undefined);
              rail.current?.focus({ preventScroll: true });
            } else if (
              ["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)
            ) {
              const n =
                e.key === "Home"
                  ? 0
                  : e.key === "End"
                    ? buttons.length - 1
                    : (i + (e.key === "ArrowUp" ? -1 : 1) + buttons.length) %
                      buttons.length;
              buttons[n]?.focus();
            } else {
              return;
            }
            e.preventDefault();
            e.stopPropagation();
          }}
        >
          {options.map((op) => (
            <button
              type="button"
              key={op}
              role="menuitem"
              data-op={op}
              className={
                [
                  "playStart",
                  "cutPage",
                  "duplicate",
                  "sectionDuplicate",
                  "sectionMoveUp",
                  "hiddenPage",
                  "showPage",
                  "sectionDelete",
                  "delete",
                ].includes(op)
                  ? "menu-start"
                  : undefined
              }
              disabled={
                (["delete", "cutPage"].includes(op) &&
                  picked.length >= pages.length) ||
                (["sectionCut", "sectionDelete"].includes(op) &&
                  (selected.length === nav.sections.length ||
                    selectedSlides.length >= pages.length)) ||
                (op === "sectionMoveUp" &&
                  selected[0]?.id === nav.sections[0]?.id) ||
                (op === "sectionMoveDown" &&
                  selected.at(-1)?.id === nav.sections.at(-1)?.id)
              }
              onClick={() => run(op, menu.id, menu.section)}
            >
              <MenuItem id={op} label={t(op)} />
            </button>
          ))}
        </div>
      )}
    </aside>
  );
}

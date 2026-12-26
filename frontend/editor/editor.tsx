import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import Moveable from "react-moveable";
import {
  PanelLeft,
  LayoutGrid,
  BookOpen,
  Play,
  ChevronDown,
  Minus,
  Plus,
  Maximize2,
  Copy,
  Trash2,
  Lock,
  Unlock,
  Unlink,
  TextCursorInput,
  Image as ImageIcon,
  Pencil,
  Group,
  EyeOff,
} from "lucide-react";
import { preferBackend } from "../engine/motion/effects";
import { WheelGate, ownsWheel, paperInset, paperLimit } from "../engine/wheel";
import { constrain, constraintDrag } from "../engine/constraints";
import { Deck, Obj, emptyFrame, fork } from "../engine/plan";
import { localDelta, Box } from "../engine/project";
import { Scene } from "../engine/scene";
import { Display, replay } from "../engine/display";
import { initExplore, sceneDef } from "../engine/journey";
import { releaseFonts } from "../engine/media";
import { View, send, on, call } from "../bridge";
import { theme, translate } from "../i18n";
import { Inline, finishInline } from "./rich";
import { Files, Saving } from "./files";
import { SlideList } from "./pages";
import { Starter } from "./starter";
import { Author } from "./author";
import { tool } from "./authoring";
import { containerCommand } from "./arrange";
import { Guides, useGuides } from "./guides";
import { label as effectLabel } from "./motion/model";
import { IconButton, TextColor } from "./toolbar";
import { objectColor } from "./textFormat";
import { suggest } from "./layout";
import "./editor.css";
import { openMenu, type Item } from "../overlay/menu";
const snap = (v: number) => Math.round(v * 1000) / 1000;
const dim = (b: Box) => ({ left: b[0], top: b[1], width: b[2], height: b[3] });
const act = (name: string) => () => send(name);
function command(e: KeyboardEvent) {
  const ctrl = e.ctrlKey || e.metaKey,
    k = e.key.toLowerCase();
  const id =
    k === "f5"
      ? e.shiftKey
        ? "current"
        : "play"
      : ctrl
        ? (
            {
              s: e.shiftKey ? "saveAs" : "save",
              o: "open",
              z: e.shiftKey ? "redo" : "undo",
              y: "redo",
              d: "duplicate",
              c: e.shiftKey ? "copyStyle" : "copy",
              x: "cut",
              v: e.shiftKey ? "pasteStyle" : "paste",
              g: "group",
              n: "new",
            } as Obj
          )[k]
        : k === "delete" || k === "backspace"
          ? "delete"
          : "";
  return id;
}
import { Recovery } from "./recovery";
export function Editor() {
  const [view, set] = useState<View>();
  useEffect(() => {
    const off = on("view", set);
    const offCommit = on("commitInput", (token) => {
      finishInline().then(
        () => send("files.ready", token),
        () => send("files.abort", token),
      );
    });
    on("layout", (req: Obj) => {
      try {
        call("LayoutDone", req.token, JSON.stringify(suggest(req)));
      } catch {
        call("LayoutDone", req.token, "");
      }
    });
    call<View>("View").then(set);
    return () => {
      off?.();
      offCommit?.();
    };
  }, []);
  if (!view) return null;
  return (
    <div
      className="editor"
      key={view.navigator?.workspace}
      style={theme(view.theme) as React.CSSProperties}
    >
      <Workspace view={view} />
      {!!view.navigator?.sections?.length && <Recovery view={view} />}
      {!!view.navigator?.sections?.length && <Author view={view} />}
      <Files view={view} />
    </div>
  );
}
function Workspace({ view: v }: { view: View }) {
  useLayoutEffect(() => () => releaseFonts(), []);
  const { index, prefs, revision, ortho, readOnly } = v,
    t = translate(prefs.language);
  const [overview, setOverview] = useState(false);
  const [thumbScale, setThumbScale] = useState(1);
  const sorting = overview && !!v.navigator?.sections?.length;
  const switchView = async (value: boolean) => {
    await finishInline();
    play(false);
    setOverview(value);
  };
  const presentFrom = async (action: string) => {
    await finishInline();
    play(false);
    await send(action);
  };
  const sceneId = v.navigator?.scene ?? "";
  const trail = v.navigator?.trail ?? [];
  const comparison = !!sceneDef(v.plan, sceneId).views?.length;
  const guides = useGuides(v);
  const [stack, enter] = useState<string[]>([]);
  function editObject(id: string) {
    const o = s.elements[id];
    if (v.navigator && o["x-kind"]) return tool(o["x-kind"], id);
    if (v.navigator && o["x-slotId"]?.startsWith("figure") && !o["x-filled"])
      return tool("image", id);
    if (v.navigator && o["x-slotId"]?.startsWith("chart") && !o["x-filled"])
      return tool("chart", id);
    edit(id);
  }
  const deck = useMemo(() => new Deck(v.plan), [revision, sceneId]),
    s = useMemo(
      () =>
        constrain(
          emptyFrame(deck.states[index].S),
          index,
          deck.width,
          deck.height,
        ).state,
      [deck, index],
    );
  const simpleMotion =
    !!v.navigator &&
    !comparison &&
    deck.plan.document.steps.length > 0 &&
    deck.plan.document.steps.every(
      (step: Obj) => step["x-autoMotion"] === true && !step.ops.length,
    );
  const badges = useMemo(() => {
    const anchors = new Map<
      string,
      { index: number; id: string; label: string }[]
    >();
    deck.plan.steps.forEach((s, i) =>
      s.motion?.forEach((cue) => {
        for (const id of cue.spec.targets) {
          const list = anchors.get(id) ?? [];
          if (!list.some((c) => c.index === i))
            list.push({
              index: i,
              id: cue.spec.id,
              label: effectLabel(cue.spec.kind, prefs.language),
            });
          anchors.set(id, list);
        }
      }),
    );
    return anchors;
  }, [deck, prefs.language]);
  const host = useRef<HTMLDivElement>(null),
    surface = useRef<Scene>(null),
    renderStep = useRef<((ms?: number) => void) | null>(null),
    mov = useRef<Moveable>(null);
  const [bounds, resize] = useState([innerWidth, innerHeight]),
    [pan, setPan] = useState([0, 0, 1]);
  const [editing, edit] = useState(""),
    [selection, select] = useState<string[]>(v.selection ?? []);
  const [targets, setTargets] = useState<HTMLElement[]>([]),
    [band, marquee] = useState<Box>();
  const [epoch, changed] = useState(0),
    [playing, play] = useState(false);
  const [startHidden, dismiss] = useState(-1);
  const space = useRef(false);
  const workspace = useRef<HTMLElement>(null);
  const positions = useRef(new Map<string, number[]>());
  const scrollPan = useRef(pan);
  const pageTurn = useRef<{ id: string; direction: number } | null>(null);
  useLayoutEffect(() => {
    const turn = pageTurn.current;
    pageTurn.current = null;
    if (turn && turn.id === v.navigator?.current) {
      // Keep the magnification and horizontal alignment while scrolling.
      // A normal thumbnail selection still restores the saved view.
      const [x, , z] = scrollPan.current;
      const top = paperLimit(deck.height * fit * z, bounds[1]);
      setPan([x, turn.direction * top, z]);
    } else setPan(positions.current.get(sceneId) ?? [0, 0, 1]);
    enter([]);
    play(false);
  }, [sceneId, v.navigator?.current]);
  useLayoutEffect(() => {
    scrollPan.current = pan;
    positions.current.set(sceneId, pan);
  }, [pan]);
  useLayoutEffect(() => {
    const node = workspace.current!;
    const measure = () => resize([node.clientWidth, node.clientHeight]);
    const ro = new ResizeObserver(measure);
    ro.observe(node);
    measure();
    return () => ro.disconnect();
  }, []);
  const ancestors = stack.filter((id) => s.elements[id]?.type === "group");
  const parent = ancestors.at(-1);
  function containing(id?: string) {
    if (!id || !s.elements[id] || s.elements[id]["x-master"]) return;
    let group = s.elements[id].parentId;
    while (group && group !== parent) {
      id = group;
      group = s.elements[group].parentId;
    }
    if ((group ?? undefined) !== parent) return;
    return id;
  }
  function enterGroup(id: string) {
    enter([...ancestors, id]);
    choose([]);
  }
  const ids = selection.filter(
    (id) => Object.hasOwn(s.elements, id) && !s.elements[id]["x-master"],
  );
  const fit = Math.max(
      0.01,
      Math.min(
        (bounds[0] - 86) / deck.width,
        (bounds[1] - 2 * paperInset) / deck.height,
      ),
    ),
    scale = fit * pan[2];
  const X = (bounds[0] - scale * deck.width) / 2 + pan[0],
    Y = (bounds[1] - scale * deck.height) / 2 + pan[1];
  const box = (b: Box): Box => [
    X + b[0] * scale,
    Y + b[1] * scale,
    b[2] * scale,
    b[3] * scale,
  ];
  function choose(a: string[]) {
    if (ids.join("\0") === a.join("\0")) return;
    select(a);
    send("selection", a);
  }
  useLayoutEffect(() => {
    select(v.selection ?? []);
    edit("");
  }, [JSON.stringify(v.selection), index, revision, sceneId]);
  useLayoutEffect(() => {
    preferBackend(prefs.backend);
    const scene = (surface.current = new Scene(deck, host.current!, ortho));
    const display = new Display(scene, v.prefs.language);
    renderStep.current = (time?: number) => {
      if (time == null && simpleMotion) {
        scene.draw(emptyFrame(deck.states[index].S), index);
        return;
      }
      if (v.plan.document.meta["x-scenes"]) {
        const ms = time ?? deck.plan.steps[index - 1]?.durationMs ?? 0;
        // A user must still be able to repair a failing entry action.
        // The simulator reports the problem and the canvas keeps the step.
        let start;
        try {
          start = replay(deck, index, ms);
        } catch {
          start = undefined;
        }
        const state = start?.explore;
        display.draw(
          index,
          ms,
          state &&
            !state.stack.length &&
            state.local.sceneId === sceneId &&
            state.local.step === index
            ? state
            : initExplore(deck.plan, index),
          { flat: ortho },
        );
      } else scene.show(index, time);
    };
    renderStep.current();
    changed((n) => n + 1);
    return () => display.destroy();
  }, [deck, index, ortho, v.prefs.language, prefs.backend]);
  const selected = ids.map((id) => s.elements[id]);
  const selectedColor = useMemo(() => objectColor(selected), [s, selection]);
  const first = selected[0];
  const picture = (o: Obj) => ["image", "svg", "figure"].includes(o["x-kind"]);
  const canEdit =
    ids.length === 1 &&
    !first["x-locked"] &&
    (first.type === "text" || first.type === "shape");
  const canCreate = !readOnly && v.scope !== "step-only";
  const groupable = (items: Obj[]) =>
    items.length > 0 &&
    items.every(
      (o) =>
        o.type !== "edge" &&
        !o["x-plane"] &&
        !o["x-locked"] &&
        !o["x-containerId"],
    );
  const canGroup = groupable(selected);
  // When both a group and its child are selected the group already moves the child.
  function movable(id: string) {
    const o = s.elements[id];
    if (
      !o ||
      o["x-master"] ||
      o["x-locked"] ||
      o.type === "edge" ||
      !surface.current?.geo.get(id)?.alpha
    )
      return false;
    for (
      let parent = o.parentId;
      parent;
      parent = s.elements[parent]?.parentId
    ) {
      if (ids.includes(parent)) return false;
    }
    return true;
  }
  const draft = useRef<Record<string, Obj>>({});
  const nudging = useRef<[number, number] | null>(null);
  useLayoutEffect(() => {
    nudging.current = null;
    draft.current = {};
  }, [index, revision, ortho, readOnly, sceneId]);
  const commitNudge = useEffectEvent(() => {
    if (!nudging.current) return;
    nudging.current = null;
    finish();
  });
  const down = useEffectEvent((e: KeyboardEvent) => {
    if (sorting) {
      if (
        e.defaultPrevented ||
        e.isComposing ||
        (e.target instanceof Element &&
          e.target.closest("input,textarea,select,.editor-dialog,.dz-menu"))
      )
        return;
      if (e.key === "Escape") {
        e.preventDefault();
        setOverview(false);
      }
      if (e.key === "F5") {
        e.preventDefault();
        void presentFrom(e.shiftKey ? "current" : "play");
      }
      return;
    }
    if (
      editing ||
      e.isComposing ||
      e.defaultPrevented ||
      e.keyCode === 229 ||
      (e.target instanceof Element &&
        e.target.closest(
          ".slide-list,.editor-dialog,input,textarea,select,[contenteditable=true]",
        ))
    )
      return;
    const ctrl = e.ctrlKey || e.metaKey;
    if (e.key === "Escape") {
      if (nudging.current) {
        nudging.current = null;
        draft.current = {};
        renderStep.current?.();
        changed((n) => n + 1);
      } else if (playing) play(false);
      else if (parent) {
        enter(ancestors.slice(0, -1));
        choose([parent]);
      } else if (!ids.length && trail.length > 1)
        send("page.scene", trail[trail.length - 2].id);
      else choose([]);
      return;
    }
    if (playing || e.altKey) return;
    if (ctrl && e.key === "0") {
      e.preventDefault();
      setPan([0, 0, 1]);
      return;
    }
    if (ctrl && e.key.toLowerCase() === "a") {
      e.preventDefault();
      choose(
        s.order.filter(
          (id) =>
            (s.elements[id].parentId ?? undefined) === parent &&
            !s.elements[id]["x-master"] &&
            !s.elements[id]["x-locked"] &&
            s.elements[id].type !== "edge" &&
            surface.current?.geo.get(id)?.alpha,
        ),
      );
      return;
    }
    if (!ctrl && !(e.target instanceof Element && e.target.closest("button"))) {
      if (e.key === "Enter" && ids.length === 1 && first.type === "group") {
        e.preventDefault();
        enterGroup(first.id);
        return;
      }
      if (e.code === "Space") {
        space.current = true;
        e.preventDefault();
        return;
      }
      if (!readOnly && canEdit && (e.key === "Enter" || e.key === "F2")) {
        e.preventDefault();
        if (!e.repeat) editObject(first.id);
        return;
      }
    }
    if (!readOnly && !ctrl && e.key.startsWith("Arrow") && ids.some(movable)) {
      e.preventDefault();
      const [x, y] = nudging.current ?? [0, 0];
      const step = e.shiftKey ? 10 : 1;
      const dx =
          x +
          (e.key === "ArrowLeft" ? -step : e.key === "ArrowRight" ? step : 0),
        dy =
          y + (e.key === "ArrowUp" ? -step : e.key === "ArrowDown" ? step : 0);
      nudging.current = [dx, dy];
      const state = fork(s),
        patches: Record<string, Obj> = Object.create(null);
      for (const id of ids.filter(movable)) {
        const patch = position(id, dx, dy);
        patches[id] = patch;
        state.elements[id] = { ...s.elements[id], ...patch };
      }
      draft.current = dx || dy ? patches : {};
      constraintDrag(s, index, patches, state);
      surface.current?.draw(emptyFrame(state), index);
      changed((n) => n + 1);
      return;
    }
    const id = command(e);
    if (!id) return;
    if (id === "paste" && v.navigator && !readOnly && canCreate) return;
    e.preventDefault();
    if (
      e.repeat ||
      (readOnly && !["play", "current", "open", "new"].includes(id))
    )
      return;
    if (["group", "duplicate", "paste"].includes(id) && !canCreate) return;
    if (
      (["copy", "cut", "duplicate", "delete"].includes(id) && !ids.length) ||
      (id === "group" && !canGroup)
    )
      return;
    send(id);
  });
  useEffect(() => {
    const up = (e: KeyboardEvent) => {
      if (e.code === "Space") space.current = false;
      if (e.key.startsWith("Arrow")) commitNudge();
    };
    function blur() {
      space.current = false;
      commitNudge();
    }
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    window.addEventListener("blur", blur);
    return () => {
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
      window.removeEventListener("blur", blur);
    };
  }, []);
  useEffect(() => {
    on("preview", () => play(true));
  }, []);
  useEffect(() => {
    if (!playing || !index) {
      play(false);
      renderStep.current?.();
      return;
    }
    let raf = 0;
    const start = performance.now();
    function tick(now: number) {
      const ms = now - start;
      renderStep.current?.(ms);
      if (ms < deck.plan.steps[index - 1].durationMs)
        raf = requestAnimationFrame(tick);
      else play(false);
    }
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [playing, index, deck]);
  const boxes = selected.map((o) => {
    const geo = surface.current?.geo;
    if (!geo?.has(o.id) || !geo.get(o.id)?.alpha) return;
    if (o.type !== "group") return box(geo.get(o.id)!.box);
    const parts = [...geo.entries()]
      .filter(([id]) => {
        let pid = s.elements[id]?.parentId;
        while (pid) {
          if (pid === o.id) return true;
          pid = s.elements[pid]?.parentId;
        }
        return false;
      })
      .map(([, g]) => g.box);
    if (!parts.length) return;
    const l = Math.min(...parts.map((b) => b[0])),
      t = Math.min(...parts.map((b) => b[1]));
    return box([
      l,
      t,
      Math.max(...parts.map((b) => b[0] + b[2])) - l,
      Math.max(...parts.map((b) => b[1] + b[3])) - t,
    ]);
  });
  const handles = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    setTargets(Array.from(handles.current?.children ?? []) as HTMLElement[]);
    mov.current?.updateRect();
  }, [epoch, selection, scale, X, Y, playing, editing, readOnly]);
  function position(id: string, x: number, y: number) {
    const scene = surface.current!,
      o = s.elements[id];
    const [dx, dy] = localDelta(
      x,
      y,
      o,
      scene.geo,
      ortho
        ? s.camera.zoom
        : (s.camera.zoom * s.camera.perspective) /
            Math.max(100, s.camera.perspective - scene.geo.get(id)!.depth),
    );
    return { x: snap((o.x ?? 0) + dx), y: snap((o.y ?? 0) + dy) };
  }
  function alter(events: any[], kind: string) {
    const scene = surface.current!,
      state = fork(s),
      patches: Record<string, Obj> = Object.create(null);
    for (const e of events) {
      const id = e.target.dataset.target,
        o = s.elements[id],
        move = kind === "move" ? e : e.drag;
      const patch: Obj = position(
        id,
        move.beforeTranslate[0] / scale,
        move.beforeTranslate[1] / scale,
      );
      if (kind === "size") {
        // Moveable measures a proxy, not the rendered atom. Its cumulative
        // distance is relative to the start of the gesture, never to the
        // previous frame's rounded offsetWidth / offsetHeight.
        const width = Math.max(0.01, e.width - e.dist[0]);
        const height = Math.max(0.01, e.height - e.dist[1]);
        patch.w = Math.max(1, snap((o.w * e.width) / width));
        patch.h = Math.max(1, snap((o.h * e.height) / height));
      }
      if (kind === "turn")
        patch.rotateZ = snap((o.rotateZ || 0) + e.beforeRotate);
      state.elements[id] = { ...o, ...patch };
      patches[id] = patch;
    }
    draft.current = patches;
    constraintDrag(s, index, patches, state);
    scene.draw(emptyFrame(state), index);
    if (kind === "size") {
      for (const e of events) {
        const geo = scene.geo.get(e.target.dataset.target);
        if (geo) {
          const [x, y, width, height] = box(geo.box);
          Object.assign(e.target.style, {
            left: x + "px",
            top: y + "px",
            width: width + "px",
            height: height + "px",
          });
        }
      }
    }
  }
  const commit = (patches: Record<string, Obj>) =>
    send("patch", { revision, ...constraintDrag(s, index, patches) });
  function finish() {
    const patches = draft.current;
    draft.current = {};
    if (readOnly || !Object.keys(patches).length) return;
    const moves = Object.keys(patches);
    if (!index || v.scope === "global") {
      const managed = moves.find((k) => s.elements[k]["x-containerId"]);
      if (managed) {
        const id = s.elements[managed]["x-containerId"];
        const container: Obj = v.plan.document.meta["x-containers"]?.find(
          (o: Obj) => o.id === id,
        );
        const other = container?.children?.filter(
          (k: string) => !moves.includes(k) && surface.current?.geo.has(k),
        );
        const center = (key: string) => {
          const [x, y, w, h] = surface.current!.geo.get(key)!.box;
          return [x + w / 2, y + h / 2];
        };
        if (other?.length) {
          const [x, y] = center(managed);
          const hit = other.find((key: string) => {
            const [cx, cy] = center(key),
              [, , w, h] = surface.current!.geo.get(key)!.box;
            return Math.abs(cx - x) <= w / 2 && Math.abs(cy - y) <= h / 2;
          });
          if (hit) {
            const children: string[] = [...container.children];
            const a = children.indexOf(managed),
              b = children.indexOf(hit);
            if (container.mode === "grid")
              [children[a], children[b]] = [children[b], children[a]];
            else {
              children.splice(a, 1);
              children.splice(b, 0, managed);
            }
            send("page.commands", {
              scene: sceneId,
              revision,
              commands: [containerCommand(sceneId, { ...container, children })],
              select: [managed],
            });
          }
        }
        renderStep.current?.();
        changed((n) => n + 1);
        return;
      }
    }
    commit(patches);
  }
  const menuClose = useRef<(() => void) | undefined>(undefined);
  useEffect(
    () => () => {
      menuClose.current?.();
      menuClose.current = undefined;
    },
    [revision, index, sceneId],
  );
  function context(e: React.MouseEvent<HTMLElement>) {
    const target = e.target as Element;
    if (target.closest("input,textarea,select,[contenteditable=true],.dz-menu"))
      return;
    e.preventDefault();
    if (sorting || editing || playing) return;
    const hit = comparison
      ? undefined
      : containing(target.closest<HTMLElement>("[data-id]")?.dataset.id);
    const targets =
      hit && !s.elements[hit]["x-master"]
        ? ids.includes(hit)
          ? ids
          : [hit]
        : target.closest(".moveable-control-box,.selection-tools")
          ? ids
          : [];
    choose(targets);
    const objects = targets.map((id) => s.elements[id]);
    const one = targets.length === 1 ? objects[0] : undefined;
    const locked = objects.some((o) => o["x-locked"]);
    const rows: Item[] = [];
    const cmd = (
      id: string,
      hint = "",
      run: () => void = act(id),
      disabled = false,
    ): Item => ({ id, label: t(id), run, hint, disabled });
    if (objects.length) {
      if (!readOnly && one && !locked && ["text", "shape"].includes(one.type))
        rows.push(cmd("editContent", "F2", () => editObject(one.id)));
      if (!readOnly) rows.push(cmd("cut", "Ctrl+X", act("cut"), locked));
      rows.push(cmd("copy", "Ctrl+C"));
      if (!readOnly)
        rows.push(
          cmd("duplicate", "Ctrl+D", act("duplicate"), !canCreate || locked),
        );
    } else if (!readOnly) {
      rows.push(cmd("undo", "Ctrl+Z"), cmd("redo", "Ctrl+Y"));
    }
    if (!readOnly) rows.push(cmd("paste", "Ctrl+V", act("paste"), !canCreate));
    if (!objects.length && !readOnly && !comparison && canCreate) {
      const add = [cmd("text"), cmd("shape")];
      if (v.navigator)
        for (const id of ["image", "table", "chart", "equation"])
          add.push(cmd(id, "", () => tool(id)));
      rows.push({
        id: "insertMenu",
        label: t("insertMenu"),
        group: true,
        children: add,
      });
    }
    if (objects.length && !readOnly) {
      const arrange: Item[] = [];
      if (v.navigator)
        for (const id of ["alignObjects", "frameOrder"])
          arrange.push(cmd(id, "", () => tool(id)));
      if (one?.type === "group")
        arrange.push(cmd("ungroup", "", act("ungroup"), !canCreate || locked));
      if (objects.length > 1)
        arrange.push(
          cmd(
            "group",
            "Ctrl+G",
            act("group"),
            !canCreate || !groupable(objects),
          ),
        );
      arrange.push(cmd("lockObject"));
      rows.push({
        id: "arrangeMenu",
        label: t("arrangeMenu"),
        group: true,
        children: arrange,
      });
      rows.push(cmd("delete", "Del", act("delete"), locked));
    }
    rows.push(
      { ...cmd("fit", "Ctrl+0", () => setPan([0, 0, 1])), group: true },
      { ...cmd("ortho"), checked: ortho },
      { ...cmd("playStart", "F5", act("play")), group: true },
      cmd("current", "Shift+F5"),
    );
    menuClose.current = openMenu(
      e.nativeEvent,
      rows,
      t("canvasMenu"),
      e.currentTarget.closest<HTMLElement>(".editor")!,
    );
  }
  function pointer(e: React.MouseEvent) {
    if (comparison && (e.target as Element).closest(".compare-cell")) return;
    if (
      playing ||
      editing ||
      e.button > 1 ||
      (e.target as Element).closest(".float,.inline,.moveable-control-box")
    )
      return;
    const isPan = e.button === 1 || space.current,
      id = containing(
        (e.target as Element).closest<HTMLElement>("[data-id]")?.dataset.id,
      );
    if (id && !isPan) {
      if (e.shiftKey || e.ctrlKey || e.metaKey) {
        choose(ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id]);
        return;
      }
      if (!ids.includes(id)) {
        const m = mov.current;
        choose([id]);
        if (!readOnly && movable(id))
          m?.waitToChangeTarget().then(() =>
            mov.current?.dragStart(e.nativeEvent),
          );
      } else if (!readOnly && movable(id))
        mov.current?.dragStart(e.nativeEvent);
      return;
    }
    const { clientX: x, clientY: y } = e;
    const rect = workspace.current!.getBoundingClientRect();
    let r: Box | undefined;
    function move(evt: PointerEvent) {
      const dx = evt.clientX - x,
        dy = evt.clientY - y;
      if (isPan) {
        setPan([pan[0] + dx, pan[1] + dy, pan[2]]);
        return;
      }
      r = [
        Math.min(x, evt.clientX) - rect.left,
        Math.min(y, evt.clientY) - rect.top,
        Math.abs(dx),
        Math.abs(dy),
      ];
      marquee(r);
    }
    function end() {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", end);
      if (!isPan) {
        const a: string[] = e.shiftKey ? [...ids] : [];
        if (r)
          for (const [id, g] of surface.current!.geo) {
            const [l, t, w, h] = box(g.box);
            if (
              g.alpha &&
              !s.elements[id]?.["x-master"] &&
              w &&
              l + w >= r[0] &&
              l <= r[0] + r[2] &&
              t + h >= r[1] &&
              t <= r[1] + r[3]
            ) {
              const child = containing(id);
              if (child) a.push(child);
            }
          }
        choose([...new Set(a)]);
        marquee(undefined);
      }
    }
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", end);
  }
  function zoom(f: number, x = bounds[0] / 2, y = bounds[1] / 2) {
    const z = Math.max(0.15, Math.min(Math.max(10, 1 / fit), pan[2] * f)),
      k = z / pan[2];
    setPan([
      pan[0] * k + (x - bounds[0] / 2) * (1 - k),
      pan[1] * k + (y - bounds[1] / 2) * (1 - k),
      z,
    ]);
  }
  const wheelGate = useRef(new WheelGate());
  const scrollWorkspace = useEffectEvent((e: WheelEvent) => {
    if (sorting) return;
    const host = workspace.current;
    const gate = wheelGate.current;
    if (!host || editing || !ownsWheel(e, host)) {
      gate.reset();
      return;
    }
    e.preventDefault();
    e.stopPropagation();
    if (
      e.buttons ||
      nudging.current ||
      document.querySelector("dialog[open],.page-menu")
    ) {
      gate.reset();
      return;
    }
    const rect = host.getBoundingClientRect();
    const nav = v.navigator;
    const [x, y, z] = scrollPan.current;
    const a = gate.read(e, {
      editor: !playing,
      editorPage:
        nav?.sections?.length && !trail.length && !space.current
          ? { y, limit: paperLimit(deck.height * fit * z, bounds[1]) }
          : undefined,
      wheelZoom: prefs.wheelZoom,
      reverseWheel: prefs.reverseWheel,
      pageHeight: rect.height,
    });
    if (!a) return;
    if (a.type === "zoom")
      zoom(
        Math.exp(-a.delta * 0.0015),
        e.clientX - rect.left,
        e.clientY - rect.top,
      );
    else if (a.type === "pan") {
      // Several wheel samples can arrive before the next React render.
      scrollPan.current = [x - a.x, y - a.y, z];
      setPan(scrollPan.current);
    } else if (a.type === "next" || a.type === "prev") {
      const direction = a.type === "next" ? 1 : -1;
      if (!playing && nav) {
        const pages = nav.sections.flatMap((s) =>
          s.collapsed ? s.pages.filter((p) => p.id === nav.current) : s.pages,
        );
        const current = pages.findIndex((p) => p.id === nav.current);
        const target = pages[current + direction];
        if (current < 0 || !target || pageTurn.current?.id === target.id)
          return;
        const turn = { id: target.id, direction };
        pageTurn.current = turn;
        send("page.select", target.id).catch((err) => {
          if (pageTurn.current === turn) pageTurn.current = null;
          throw err;
        });
        return;
      }
      play(false);
      send(
        "seek",
        String(
          Math.max(0, Math.min(deck.plan.steps.length, index + direction)),
        ),
      );
    }
  });
  useEffect(() => {
    const el = workspace.current;
    const fn = (e: WheelEvent) => scrollWorkspace(e);
    el?.addEventListener("wheel", fn, { passive: false });
    return () => el?.removeEventListener("wheel", fn);
  }, []);
  const b = boxes[0],
    obj = s.elements[editing];
  useLayoutEffect(() => {
    const face =
      editing &&
      b &&
      (surface.current?.nodes.get(editing)?.firstElementChild as
        HTMLElement | undefined);
    if (!face) return;
    const old = face.style.visibility;
    face.style.visibility = "hidden";
    return () => {
      face.style.visibility = old;
    };
  }, [editing, epoch, b]);
  const fileState = v.files;
  const showSaving =
    fileState &&
    !fileState.mode &&
    (fileState.progress || fileState.indexing || fileState.cancelled);
  const resizeThumb = (dir: number) =>
    setThumbScale(
      (z) => Math.round(Math.max(0.6, Math.min(1.8, z + dir * 0.2)) * 10) / 10,
    );
  return (
    <>
      <main
        ref={workspace}
        className={
          "workspace" +
          (sorting ? " sorting" : "") +
          (readOnly ? " readonly" : "") +
          (guides.show ? " ruling" : "")
        }
        style={theme(v.theme) as React.CSSProperties}
        onContextMenu={context}
        onMouseDown={pointer}
        onDoubleClick={(e) => {
          if (readOnly || playing || editing) return;
          if (comparison) {
            const slot = (e.target as Element).closest<HTMLElement>(
              "[data-view]",
            )?.dataset.view;
            const child = sceneDef(v.plan, sceneId).views.find(
              (q: Obj) => q.id === slot,
            );
            if (child && child.sceneId !== sceneId)
              send("page.scene", child.sceneId);
            return;
          }
          const id = containing(
            (e.target as Element).closest<HTMLElement>("[data-id]")?.dataset.id,
          );
          if (id && s.elements[id].type === "group") {
            enterGroup(id);
            return;
          }
          if (id && s.elements[id]["x-locked"]) return;
          if (id && ["text", "shape"].includes(s.elements[id].type)) {
            choose([id]);
            editObject(id);
          }
        }}
      >
        <div
          className="paper"
          ref={host}
          style={{
            width: deck.width,
            height: deck.height,
            transform:
              "translate(" + X + "px," + Y + "px) scale(" + scale + ")",
          }}
        />
        {!!v.navigator?.layouts?.length &&
          startHidden !== revision &&
          !readOnly &&
          !playing &&
          !editing &&
          !s.order.some((id) => !s.elements[id]["x-master"]) && (
            <Starter view={v} key={revision} hide={() => dismiss(revision)} />
          )}
        {simpleMotion &&
          !playing &&
          !editing &&
          !readOnly &&
          [...badges].map(([id, items]) => {
            const bounds = surface.current?.geo.get(id)?.box;
            if (!bounds || !bounds[2]) return null;
            const [x, y] = box(bounds);
            const order = items.map((v) => v.index + 1).join(" · ");
            const title = items
              .map((v) => v.index + 1 + "  " + v.label)
              .join(" / ");
            return (
              <button
                type="button"
                className="motion-badge"
                title={title}
                aria-label={title}
                key={id}
                style={{ left: Math.max(3, x - 25), top: Math.max(3, y - 10) }}
                onMouseDown={(e) => e.stopPropagation()}
                onDoubleClick={(e) => e.stopPropagation()}
                onClick={() => {
                  choose([id]);
                  tool("motionEditor", items[0].id);
                }}
              >
                {order.length > 9
                  ? items[0].index + 1 + " +" + (items.length - 1)
                  : order}
              </button>
            );
          })}
        <div ref={handles}>
          {!playing &&
            !readOnly &&
            !editing &&
            boxes.map(
              (b, i) =>
                b &&
                movable(ids[i]) && (
                  <div
                    className="hit"
                    data-target={ids[i]}
                    key={ids[i]}
                    style={dim(b)}
                  />
                ),
            )}
        </div>
        {!readOnly && (
          <Moveable
            ref={mov}
            target={targets}
            draggable
            checkResizableError={false}
            resizable={selected.every(
              (o) =>
                o.w && (!o["x-containerId"] || (index && v.scope !== "global")),
            )}
            keepRatio={guides.shift || selected.some((o) => o["x-ratio"])}
            rotatable={ids.length === 1}
            origin={false}
            snappable={guides.snap}
            verticalGuidelines={[
              X,
              X + (scale * deck.width) / 2,
              X + scale * deck.width,
              ...guides.lines
                .filter((g) => g.axis === "x")
                .map((g) => X + scale * g.value),
            ]}
            horizontalGuidelines={[
              Y,
              Y + (scale * deck.height) / 2,
              Y + scale * deck.height,
              ...guides.lines
                .filter((g) => g.axis === "y")
                .map((g) => Y + scale * g.value),
            ]}
            elementGuidelines={[
              ...(surface.current?.nodes.values() ?? []),
            ].filter((el) => !ids.includes(el.dataset.id!))}
            snapDirections={{
              top: true,
              left: true,
              bottom: true,
              right: true,
              center: true,
              middle: true,
            }}
            hideDefaultLines={false}
            onDrag={(e) => alter([e], "move")}
            onDragGroup={(e) => alter(e.events, "move")}
            onDragEnd={finish}
            onDragGroupEnd={finish}
            onResize={(e) => alter([e], "size")}
            onResizeGroup={(e) => alter(e.events, "size")}
            onResizeEnd={finish}
            onResizeGroupEnd={finish}
            onRotate={(e) => alter([e], "turn")}
            onRotateEnd={finish}
          />
        )}
        {band && <div className="band" style={dim(band)} />}
        {guides.show && !playing && (
          <Guides
            x={X}
            y={Y}
            width={deck.width}
            height={deck.height}
            scale={scale}
            guides={guides}
            hint={t("rulerHint")}
          />
        )}
        {guides.dialog}
        {obj && b && (
          <Inline
            preference={prefs.fontUnit}
            obj={obj}
            box={b}
            t={t}
            finish={async (html) => {
              edit("");
              if (html !== undefined)
                await commit({
                  [editing]: {
                    [obj.type === "text" ? "content" : "text"]: html,
                  },
                });
            }}
          />
        )}
        {(trail.length > 0 || comparison) &&
          !parent &&
          !playing &&
          !editing && (
            <div className="float crumbs scene-path">
              {trail.map((entry, i) => (
                <button
                  key={entry.id}
                  aria-pressed={entry.id === sceneId}
                  onClick={() => send("page.scene", entry.id)}
                >
                  {i ? "›  " : ""}
                  {entry.title || t(i ? "subscene" : "wholePage")}
                </button>
              ))}
              {!readOnly && comparison && (
                <button onClick={() => tool("compareEditor")}>
                  {t("compareEditor")}
                </button>
              )}
              {!readOnly && (
                <button onClick={() => tool("subsceneLibrary")}>
                  {t("subsceneLibrary")}
                </button>
              )}
            </div>
          )}
        {parent && !playing && !editing && (
          <div className="float crumbs">
            <button
              onClick={() => {
                enter([]);
                choose([]);
              }}
            >
              {t("wholePage")}
            </button>
            {ancestors.map((id, i) => (
              <button
                key={id}
                onClick={() => {
                  enter(ancestors.slice(0, i + 1));
                  choose([]);
                }}
                aria-pressed={parent === id}
              >
                {s.elements[id]?.["x-name"] || id}
              </button>
            ))}
            <IconButton
              label={t("leaveGroup")}
              onClick={() => {
                enter(ancestors.slice(0, -1));
                choose([parent]);
              }}
            >
              <Unlink />
            </IconButton>
          </div>
        )}
        {first && first["x-locked"] && !readOnly && !playing && (
          <div
            className="float selection-tools"
            style={{ "--center": "50%" } as React.CSSProperties}
          >
            <IconButton label={t("lockObject")} onClick={act("lockObject")}>
              <Unlock />
            </IconButton>
          </div>
        )}
        {first &&
          b &&
          !editing &&
          !playing &&
          !readOnly &&
          !first["x-plane"] &&
          !first["x-locked"] && (
            <div
              className="float selection-tools"
              role="group"
              aria-label={t("selection")}
              style={
                { "--center": b[0] + b[2] / 2 + "px" } as React.CSSProperties
              }
            >
              {canEdit && (
                <IconButton
                  label={t(
                    picture(first)
                      ? "editImage"
                      : first["x-kind"]
                        ? "editContent"
                        : "editInline",
                  )}
                  shortcut="F2"
                  onClick={() => editObject(first.id)}
                >
                  {picture(first) ? (
                    <ImageIcon />
                  ) : first["x-kind"] ? (
                    <Pencil />
                  ) : (
                    <TextCursorInput />
                  )}
                </IconButton>
              )}
              {selected.every((o) => o.type !== "group" && !picture(o)) && (
                <TextColor
                  color={selectedColor}
                  t={t}
                  change={(color) => send("style.color", color)}
                />
              )}
              {canGroup && (
                <IconButton
                  label={t("lockedLayout")}
                  active={selected.every((o) => o.meta?.lockedLayout)}
                  onClick={act("lockedLayout")}
                >
                  {selected.every((o) => o.meta?.lockedLayout) ? (
                    <Lock />
                  ) : (
                    <Unlock />
                  )}
                </IconButton>
              )}
              <span className="divider" />
              {ids.length > 1 && canGroup && (
                <IconButton
                  label={t("group")}
                  shortcut="Ctrl+G"
                  disabled={!canCreate}
                  onClick={act("group")}
                >
                  <Group />
                </IconButton>
              )}
              {ids.length === 1 && first.type === "group" && (
                <IconButton
                  label={t("ungroup")}
                  disabled={!canCreate}
                  onClick={act("ungroup")}
                >
                  <Unlink />
                </IconButton>
              )}
              <IconButton
                label={t("duplicate")}
                shortcut="Ctrl+D"
                disabled={!canCreate}
                onClick={act("duplicate")}
              >
                <Copy />
              </IconButton>
              <IconButton
                label={t(v.scope === "step-only" ? "hide" : "delete")}
                shortcut="Del"
                onClick={act("delete")}
              >
                {v.scope === "step-only" ? <EyeOff /> : <Trash2 />}
              </IconButton>
            </div>
          )}
        <div className="canvas-dock">
          {showSaving && <Saving state={fileState} t={t} />}
          <div className="dock-row">
            {!sorting && (
              <div className="canvas-info">
                <span>
                  {deck.width} × {deck.height}
                </span>
                <span>
                  {t(
                    readOnly
                      ? "readOnlyBadge"
                      : editing
                        ? "typing"
                        : v.scope === "step-only"
                          ? "stepOnlyHint"
                          : ids.some(movable)
                            ? "nudge"
                            : v.navigator?.sections?.length && !trail.length
                              ? "panPage"
                              : "pan",
                  )}
                </span>
              </div>
            )}
            <div
              className="float zoom"
              role="group"
              aria-label={t("viewBar")}
              onDoubleClick={(e) => e.stopPropagation()}
            >
              <div
                className="dock-tools"
                role="group"
                aria-label={t("slideViews")}
              >
                <IconButton
                  label={t("normalView")}
                  active={!sorting}
                  onClick={() => switchView(false)}
                >
                  <PanelLeft />
                </IconButton>
                <IconButton
                  label={t("sorterView")}
                  active={sorting}
                  disabled={!v.navigator?.sections?.length}
                  onClick={() => switchView(true)}
                >
                  <LayoutGrid />
                </IconButton>
                <IconButton
                  label={t("readingView")}
                  onClick={() => presentFrom("reading")}
                >
                  <BookOpen />
                </IconButton>
                <span className="divider" />
                <IconButton
                  label={t("current")}
                  shortcut="Shift+F5"
                  onClick={() => presentFrom("current")}
                >
                  <Play fill="currentColor" />
                </IconButton>
                <IconButton
                  label={t("showOptions")}
                  onClick={(e) => {
                    const button = e.currentTarget;
                    menuClose.current = openMenu(
                      e.nativeEvent,
                      [
                        {
                          id: "playStart",
                          label: t("playStart"),
                          hint: "F5",
                          run: () => presentFrom("play"),
                        },
                        {
                          id: "current",
                          label: t("current"),
                          hint: "Shift+F5",
                          run: () => presentFrom("current"),
                        },
                        {
                          id: "rehearse",
                          label: t("rehearse"),
                          group: true,
                          disabled: !!readOnly,
                          run: () => presentFrom("rehearse"),
                        },
                        {
                          id: "recordings",
                          label: t("recordings"),
                          disabled: !!readOnly,
                          run: () => presentFrom("recordings"),
                        },
                      ],
                      t("showOptions"),
                      button.closest<HTMLElement>(".editor")!,
                      button,
                    );
                  }}
                >
                  <ChevronDown />
                </IconButton>
              </div>
              <span className="divider dock-divider" />
              <div className="dock-tools" role="group" aria-label={t("zoom")}>
                <IconButton
                  label={t("zoomOut")}
                  disabled={sorting ? thumbScale <= 0.6 : pan[2] <= 0.15}
                  onClick={() => (sorting ? resizeThumb(-1) : zoom(1 / 1.15))}
                >
                  <Minus />
                </IconButton>
                <button
                  className="percent"
                  title={t("actualSize")}
                  aria-label={t("actualSize")}
                  onClick={() =>
                    sorting ? setThumbScale(1) : setPan([0, 0, 1 / fit])
                  }
                >
                  {Math.round((sorting ? thumbScale : scale) * 100)}%
                </button>
                <IconButton
                  label={t("zoomIn")}
                  disabled={
                    sorting
                      ? thumbScale >= 1.8
                      : pan[2] >= Math.max(10, 1 / fit)
                  }
                  onClick={() => (sorting ? resizeThumb(1) : zoom(1.15))}
                >
                  <Plus />
                </IconButton>
                {!sorting && (
                  <IconButton
                    label={t("fit")}
                    shortcut="Ctrl+0"
                    onClick={() => setPan([0, 0, 1])}
                  >
                    <Maximize2 />
                  </IconButton>
                )}
              </div>
            </div>
          </div>
        </div>
      </main>
      {!!v.navigator?.sections?.length && (
        <SlideList
          view={v}
          sorting={sorting}
          thumbScale={thumbScale}
          normal={() => setOverview(false)}
        />
      )}
    </>
  );
}

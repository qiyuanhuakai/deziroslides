import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import Moveable from "react-moveable";
import {
  Minus,
  Plus,
  Maximize2,
  Copy,
  Trash2,
  Lock,
  Unlock,
  Unlink,
  AlignCenter,
} from "lucide-react";
import { Deck, Obj, emptyFrame, fork } from "../engine/plan";
import { localDelta, Box } from "../engine/project";
import { Scene } from "../engine/scene";
import { View, send, on, call } from "../bridge";
import { theme, translate } from "../i18n";
import { Inline } from "./rich";
import { suggest } from "./layout";
import "./editor.css";
const snap = (v: number) => Math.round(v * 1000) / 1000;
const dim = (b: Box) => ({ left: b[0], top: b[1], width: b[2], height: b[3] });
const act = (name: string) => () => send(name);
function keyboard(e: KeyboardEvent) {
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
              c: "copy",
              v: "paste",
              g: "group",
              n: "new",
            } as Obj
          )[k]
        : k === "delete" || k === "backspace"
          ? "delete"
          : "";
  if (id) {
    e.preventDefault();
    if (!e.repeat) send(id);
  }
}
export function Editor() {
  const [view, set] = useState<View>();
  useEffect(() => {
    on("view", set);
    on("layout", (req: Obj) => {
      try {
        call("LayoutDone", req.token, JSON.stringify(suggest(req)));
      } catch {
        call("LayoutDone", req.token, "");
      }
    });
    call<View>("View").then(set);
  }, []);
  return view ? <Workspace view={view} /> : null;
}
function Workspace({ view: v }: { view: View }) {
  const { index, prefs, revision, ortho } = v,
    t = translate(prefs.language);
  const deck = useMemo(() => new Deck(v.plan), [revision]),
    s = deck.states[index].S;
  const host = useRef<HTMLDivElement>(null),
    surface = useRef<Scene>(null),
    mov = useRef<Moveable>(null);
  const [bounds, resize] = useState([innerWidth, innerHeight]),
    [pan, setPan] = useState([0, 0, 1]);
  const [editing, edit] = useState(""),
    [selection, select] = useState<string[]>(v.selection ?? []);
  const [targets, setTargets] = useState<HTMLElement[]>([]),
    [band, marquee] = useState<Box>();
  const [epoch, changed] = useState(0),
    [playing, play] = useState(false);
  const space = useRef(false);
  const ids = selection.filter((id) => Object.hasOwn(s.elements, id));
  const scale =
    Math.min((bounds[0] - 86) / deck.width, (bounds[1] - 90) / deck.height) *
    pan[2];
  const X = (bounds[0] - scale * deck.width) / 2 + pan[0],
    Y = (bounds[1] - scale * deck.height) / 2 + pan[1] - 5;
  const box = (b: Box): Box => [
    X + b[0] * scale,
    Y + b[1] * scale,
    b[2] * scale,
    b[3] * scale,
  ];
  function choose(a: string[]) {
    select(a);
    send("selection", a);
  }
  useLayoutEffect(() => {
    select(v.selection ?? []);
  }, [JSON.stringify(v.selection), index, revision]);
  useLayoutEffect(() => {
    const scene = (surface.current = new Scene(deck, host.current!, ortho));
    scene.show(index);
    changed((n) => n + 1);
    return () => scene.destroy();
  }, [deck, index, ortho]);
  useEffect(() => {
    const fn = () => resize([innerWidth, innerHeight]);
    window.addEventListener("resize", fn);
    const up = () => {
      space.current = false;
    };
    function down(e: KeyboardEvent) {
      if (editing) return;
      if (e.code === "Space") space.current = true;
      if (e.key === "Escape") {
        choose([]);
        play(false);
      } else keyboard(e);
    }
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    window.addEventListener("blur", up);
    return () => {
      window.removeEventListener("resize", fn);
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
      window.removeEventListener("blur", up);
    };
  }, [editing]);
  useEffect(() => {
    on("preview", () => play(true));
  }, []);
  useEffect(() => {
    if (!playing || !index) {
      play(false);
      surface.current?.show(index);
      return;
    }
    let raf = 0;
    const start = performance.now();
    function tick(now: number) {
      const ms = now - start;
      surface.current!.show(index, ms);
      if (ms < deck.plan.steps[index - 1].durationMs)
        raf = requestAnimationFrame(tick);
      else play(false);
    }
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [playing, index, deck]);
  const selected = ids.map((id) => s.elements[id]);
  const first = selected[0];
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
  }, [epoch, selection, scale, X, Y, playing, editing]);
  const draft = useRef<Record<string, Obj>>({});
  function alter(events: any[], kind: string) {
    const scene = surface.current!,
      state = fork(s),
      patches: Record<string, Obj> = Object.create(null);
    for (const e of events) {
      const id = e.target.dataset.target,
        o = s.elements[id],
        move = kind === "move" ? e : e.drag;
      const [dx, dy] = localDelta(
        move.beforeTranslate[0] / scale,
        move.beforeTranslate[1] / scale,
        o,
        scene.geo,
        ortho
          ? s.camera.zoom
          : (s.camera.zoom * s.camera.perspective) /
              Math.max(100, s.camera.perspective - scene.geo.get(id)!.depth),
      );
      const patch: Obj = { x: snap(o.x + dx), y: snap(o.y + dy) };
      if (kind === "size") {
        patch.w = Math.max(1, snap((o.w * e.width) / e.target.offsetWidth));
        patch.h = Math.max(1, snap((o.h * e.height) / e.target.offsetHeight));
      }
      if (kind === "turn")
        patch.rotateZ = snap((o.rotateZ || 0) + e.beforeRotate);
      state.elements[id] = { ...o, ...patch };
      patches[id] = patch;
    }
    draft.current = patches;
    scene.draw(emptyFrame(state), index);
  }
  const commit = (patches: Record<string, Obj>, lock = false) =>
    send("patch", { revision, patches, lock });
  function finish() {
    if (Object.keys(draft.current).length) commit(draft.current, true);
    draft.current = {};
  }
  function pointer(e: React.MouseEvent) {
    if (
      playing ||
      editing ||
      (e.target as Element).closest(".float,.inline,.moveable-control-box")
    )
      return;
    const isPan = e.button === 1 || space.current,
      id = (e.target as Element).closest<HTMLElement>("[data-id]")?.dataset.id;
    if (id && !isPan) {
      if (e.shiftKey || e.ctrlKey) {
        choose(ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id]);
        return;
      }
      if (!ids.includes(id)) {
        const m = mov.current;
        choose([id]);
        if (s.elements[id].type !== "edge")
          m?.waitToChangeTarget().then(() =>
            mov.current?.dragStart(e.nativeEvent),
          );
      } else if (s.elements[id].type !== "edge")
        mov.current?.dragStart(e.nativeEvent);
      return;
    }
    const { clientX: x, clientY: y } = e;
    let r: Box | undefined;
    function move(evt: PointerEvent) {
      const dx = evt.clientX - x,
        dy = evt.clientY - y;
      if (isPan) {
        setPan([pan[0] + dx, pan[1] + dy, pan[2]]);
        return;
      }
      r = [
        Math.min(x, evt.clientX),
        Math.min(y, evt.clientY),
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
              w &&
              l + w >= r[0] &&
              l <= r[0] + r[2] &&
              t + h >= r[1] &&
              t <= r[1] + r[3]
            )
              a.push(id);
          }
        choose([...new Set(a)]);
        marquee(undefined);
      }
    }
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", end);
  }
  function zoom(f: number, x = bounds[0] / 2, y = bounds[1] / 2) {
    const z = Math.max(0.15, Math.min(10, pan[2] * f)),
      k = z / pan[2];
    setPan([
      pan[0] * k + (x - bounds[0] / 2) * (1 - k),
      pan[1] * k + (y - bounds[1] / 2 + 5) * (1 - k),
      z,
    ]);
  }
  const b = boxes[0],
    obj = s.elements[editing];
  return (
    <main
      className="workspace"
      style={theme(v.theme) as React.CSSProperties}
      onMouseDown={pointer}
      onDoubleClick={(e) => {
        const id = (e.target as Element).closest<HTMLElement>("[data-id]")
          ?.dataset.id;
        if (id && ["text", "shape"].includes(s.elements[id].type)) {
          choose([id]);
          edit(id);
        }
      }}
      onWheel={(e) => zoom(Math.exp(-e.deltaY * 0.0015), e.clientX, e.clientY)}
    >
      <div
        className="paper"
        ref={host}
        style={{
          width: deck.width,
          height: deck.height,
          transform: "translate(" + X + "px," + Y + "px) scale(" + scale + ")",
        }}
      />
      <div ref={handles}>
        {!playing &&
          !editing &&
          boxes.map(
            (b, i) =>
              b && (
                <div
                  className="hit"
                  data-target={ids[i]}
                  key={ids[i]}
                  style={dim(b)}
                />
              ),
          )}
      </div>
      <Moveable
        ref={mov}
        target={targets}
        draggable
        resizable={selected.every((o) => o.w)}
        rotatable={ids.length === 1}
        origin={false}
        snappable
        verticalGuidelines={[
          X,
          X + (scale * deck.width) / 2,
          X + scale * deck.width,
        ]}
        horizontalGuidelines={[
          Y,
          Y + (scale * deck.height) / 2,
          Y + scale * deck.height,
        ]}
        elementGuidelines={[...(surface.current?.nodes.values() ?? [])].filter(
          (el) => !ids.includes(el.dataset.id!),
        )}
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
      {band && <div className="band" style={dim(band)} />}
      {obj && b && (
        <Inline
          obj={obj}
          box={b}
          t={t}
          finish={(html) => {
            edit("");
            if (html !== undefined)
              commit({
                [editing]: { [obj.type === "text" ? "content" : "text"]: html },
              });
          }}
        />
      )}
      {first && b && !editing && !playing && (
        <div
          className="float"
          style={{
            left: Math.max(6, Math.min(bounds[0] - 180, b[0] + b[2] / 2 - 85)),
            top: 5,
          }}
        >
          {first.type !== "group" && (
            <>
              <input
                title={t("color")}
                type="color"
                defaultValue={first.style?.color ?? "#182338"}
                onChange={(e) => send("style.color", e.target.value)}
              />
              <button
                title={t("align")}
                onClick={() =>
                  send(
                    "style.textAlign",
                    first.style?.textAlign === "center" ? "left" : "center",
                  )
                }
              >
                <AlignCenter />
              </button>
            </>
          )}
          <button title={t("lockedLayout")} onClick={act("lockedLayout")}>
            {first.meta?.lockedLayout ? <Lock /> : <Unlock />}
          </button>
          {first.type === "group" ? (
            <button title={t("ungroup")} onClick={act("ungroup")}>
              <Unlink />
            </button>
          ) : (
            <button title={t("duplicate")} onClick={act("duplicate")}>
              <Copy />
            </button>
          )}
          <button title={t("delete")} onClick={act("delete")}>
            <Trash2 />
          </button>
        </div>
      )}
      <div className="canvas-info">
        <span>
          {deck.width} × {deck.height}
        </span>
        <span>{t("pan")}</span>
        <span>{t("edit")}</span>
      </div>
      <div className="float zoom">
        <button onClick={() => zoom(0.85)}>
          <Minus />
        </button>
        <button onClick={() => setPan([0, 0, 1])}>
          {Math.round(scale * 100)}%
        </button>
        <button onClick={() => zoom(1.15)}>
          <Plus />
        </button>
        <button title={t("fit")} onClick={() => setPan([0, 0, 1])}>
          <Maximize2 />
        </button>
      </div>
    </main>
  );
}

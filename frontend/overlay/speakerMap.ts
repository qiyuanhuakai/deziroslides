import { noteAt } from "./notes";
import { AtlasView } from "../engine/atlasView";
import { playbackMap } from "../engine/atlas";
import type { Deck, Obj } from "../engine/plan";
import { Display } from "../engine/display";
import { Scene } from "../engine/scene";
import { sampleTime, type State } from "./protocol";
import { translate } from "../i18n";
import "./speakerMap.css";
import { openMenu } from "./menu";

type MapOptions = {
  deck: Deck;
  presenter: boolean;
  language: string;
  index: number;
  visited: Set<number>;
  state: () => State;
  title: (i: number) => string;
  event: (e: Obj) => void;
  go: (i: number) => void;
  close: () => void;
};
function append<K extends keyof HTMLElementTagNameMap>(
  p: HTMLElement,
  tag: K,
  cls = "",
  text = "",
) {
  const n = document.createElement(tag);
  n.className = cls;
  n.textContent = text;
  p.append(n);
  return n;
}
export function openPresenterMap(opt: MapOptions) {
  const { deck, presenter, index, visited } = opt,
    p = deck.plan,
    stops = p.stops!,
    t = translate(opt.language);
  const data = playbackMap(p),
    order = data.rows.map((q) => q.id);
  const dlg = append(document.body, "dialog", "speaker-map");
  dlg.setAttribute("aria-label", t("spaceMap"));
  const top = append(dlg, "header");
  append(top, "strong", "", t(presenter ? "mapLocal" : "mapPreview"));
  const timer = append(top, "time");
  const button = (
    parent: HTMLElement,
    key: string,
    fn: () => void,
    icon?: string,
  ) => {
    const b = append(parent, "button", "", icon ?? t(key));
    b.title = t(key);
    b.setAttribute("aria-label", t(key));
    b.dataset.mapAction = key;
    b.onclick = fn;
    return b;
  };
  button(top, "close", () => dlg.close(), "×");
  const tools = append(dlg, "div", "map-tools");
  const search = append(tools, "input");
  search.type = "search";
  search.placeholder = t("mapFind");
  search.setAttribute("aria-label", t("mapFind"));
  button(tools, "zoomOut", () => field.zoom(0.8), "−");
  button(tools, "zoomIn", () => field.zoom(1.25), "+");
  button(tools, "mapFit", () => field.fitAll());
  button(tools, "mapNow", () => {
    select(cursor);
    field.locate(current);
  });
  const layout = append(dlg, "div", "map-body");
  const main = append(layout, "div"),
    side = append(layout, "aside");
  const preview = append(side, "div", "map-thumb");
  const info = append(side, "strong", "map-name");
  const route = append(side, "select");
  route.setAttribute("aria-label", t("mapRouteIndex"));
  const steps = append(side, "select");
  steps.setAttribute("aria-label", t("step"));
  const next = append(side, "div", "map-next");
  const notes = append(side, "article", "map-notes");
  notes.hidden = !presenter;
  const bottom = append(dlg, "footer");
  const back = button(bottom, "mapReturn", () => {
    dlg.close();
    opt.event({ type: "return" });
  });
  const chapter = button(bottom, "mapOverview", () => {
    const id = stops[chosen].slideId;
    const q = data.rows.find((a) => a.id === id);
    const rows = data.rows.filter((a) => a.section === q?.section);
    const o = rows.find((a) => a.id === q?.overview) ?? rows[0];
    if (o) {
      select(o.index);
      field.fitAll(rows);
    }
  });
  const jump = (temporary: boolean) => {
    if (chosen < 0) return;
    dlg.close();
    if (temporary) opt.event({ type: "visitPage", index: chosen });
    else opt.go(chosen);
  };
  const visit = button(bottom, "mapTemp", () => jump(true));
  const go = button(bottom, "mapGo", () => jump(false));
  go.classList.add("primary");
  dlg.oncontextmenu = (e) => {
    if ((e.target as Element).closest("input,select")) return;
    const id = (e.target as Element).closest<HTMLElement>("[data-tile]")
      ?.dataset.tile;
    if (id) selectTile(id);
    openMenu(
      e,
      [
        {
          id: "mapGo",
          label: t("mapGo"),
          hint: "Enter",
          disabled: go.disabled,
          run: () => jump(false),
        },
        {
          id: "mapTemp",
          label: t("mapTemp"),
          hint: "Shift+Enter",
          disabled: visit.disabled,
          run: () => jump(true),
        },
        {
          id: "mapReturn",
          label: t("mapReturn"),
          disabled: back.disabled,
          run: () => back.click(),
        },
        {
          id: "mapOverview",
          label: t("mapOverview"),
          disabled: chapter.disabled,
          run: () => chapter.click(),
        },
        {
          id: "close",
          label: t("close"),
          hint: "Esc",
          group: true,
          run: () => dlg.close(),
        },
      ],
      t("spaceMap"),
      t("menuBack"),
      dlg,
    );
  };
  let chosen = -1,
    cursor = index,
    current = stops[index].slideId,
    closed = false;
  const display = new Display(new Scene(deck, preview), opt.language);
  const resize = new ResizeObserver(() =>
    display.resize(preview.clientWidth / deck.width),
  );
  resize.observe(preview);
  const field = new AtlasView(main, {
    t,
    select: ([id]) => selectTile(id),
    preview: (o) => selectTile(o.id),
  });
  function selectTile(id: string) {
    const q = data.rows.filter((row) => row.id === id);
    if (!q.length) return;
    const dest =
      q.find((a) => stops[a.index].routeIndex === stops[cursor].routeIndex) ??
      q.find((a) => a.index >= cursor) ??
      q[0];
    select(dest.index);
  }
  function select(i: number) {
    if (closed || i === chosen) return;
    chosen = i;
    const stop = stops[i];
    visit.disabled = go.disabled = chapter.disabled = !stop;
    field.update(data.tiles, order, stop ? [stop.slideId] : []);
    steps.replaceChildren();
    if (!stop) {
      info.textContent = t("mapNotFound");
      notes.textContent = "";
      preview.hidden = true;
      return;
    }
    preview.hidden = false;
    for (const [k, s] of stops.entries())
      if (s.routeIndex === stop.routeIndex)
        steps.add(
          new Option(
            s.stepIndex
              ? s.stepIndex +
                  "   " +
                  (p.document.steps[k - 1]?.title || t("step"))
              : t("base"),
            String(k),
          ),
        );
    steps.value = String(i);
    route.value = String(data.rows[stop.routeIndex].index);
    info.textContent = stop.number + "  " + stop.title;
    display.still(i);
    display.resize(preview.clientWidth / deck.width);
    // Notes stay in the local speaker document. A single-screen map never
    // receives the speaker's text, even if opened during an active talk.
    if (presenter) notes.textContent = noteAt(p, i) ?? "";
  }
  function filter() {
    const key = search.value.trim().toLocaleLowerCase();
    route.replaceChildren();
    const rows = data.rows.filter((a) =>
      [a.title, a.chapter, String(a.number)].some((s) =>
        s.toLocaleLowerCase().includes(key),
      ),
    );
    for (const a of rows)
      route.add(
        new Option(
          stops[a.index].routeIndex + 1 + "   " + a.title,
          String(a.index),
        ),
      );
    if (key) {
      const i = rows[0]?.index ?? -1;
      select(i);
      if (rows.length) field.fitAll(rows);
    } else {
      route.value = String(data.rows[stops[cursor].routeIndex].index);
      select(cursor);
    }
  }
  search.oninput = filter;
  route.onchange = () => {
    select(+route.value);
    field.locate(stops[+route.value].slideId);
  };
  steps.onchange = () => select(+steps.value);
  dlg.addEventListener("keydown", (e) => {
    if (e.isComposing) return;
    if (
      e.key === "Enter" &&
      !(e.target as HTMLElement)?.closest("select,button:not([data-tile])")
    ) {
      e.preventDefault();
      e.stopPropagation();
      jump(e.shiftKey);
    }
  });
  function update(i: number) {
    if (!stops[i] || closed) return;
    cursor = i;
    current = stops[i].slideId;
    field.current = current;
    field.done = new Set(
      [...visited].flatMap((k) => (stops[k] ? [stops[k].slideId] : [])),
    );
    field.schedule();
    back.disabled = !(opt.state().explore?.stack as unknown[])?.length;
    const nextIndex = i + 1 + (p.steps[i + 1]?.enter ? 1 : 0);
    next.textContent =
      t("mapNext") +
      "  " +
      (nextIndex < stops.length ? opt.title(nextIndex) : t("end"));
  }
  const tick = () => {
    const time = sampleTime(opt.state(), performance.now()).valueMs;
    timer.textContent = [
      Math.floor(time / 3600000),
      Math.floor(time / 60000) % 60,
      Math.floor(time / 1000) % 60,
    ]
      .map((a) => String(a).padStart(2, "0"))
      .join(":");
  };
  const clock = window.setInterval(tick, 500);
  dlg.onclose = () => {
    closed = true;
    clearInterval(clock);
    resize.disconnect();
    field.destroy();
    display.destroy();
    dlg.remove();
    opt.close();
  };
  dlg.showModal();
  tick();
  filter();
  update(cursor);
  search.focus();
  return { update, close: () => dlg.close() };
}

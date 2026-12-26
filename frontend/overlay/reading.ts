import { type Obj } from "../engine/plan";
import type { Leader } from "./protocol";
import type { Show } from "./show";
import { translate } from "../i18n";
import "./reading.css";
import { openMenu, selectionItems } from "./menu";

type Unit = {
  first: number;
  last: number;
  page: number;
  title?: string;
  slide?: string;
  section?: string;
  text?: string;
  sources?: string[];
  captions?: string[];
};
function append<K extends keyof HTMLElementTagNameMap>(
  parent: HTMLElement,
  tag: K,
  text?: string,
) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  parent.append(node);
  return node;
}
function cite(el: HTMLElement, source: string) {
  const p = append(el, "p");
  let i = 0;
  for (const m of source.matchAll(/https?:\/\/[^\s<>"，。]+/g)) {
    p.append(source.slice(i, m.index));
    const a = append(p, "a", m[0]);
    a.href = m[0];
    a.target = "_blank";
    a.rel = "noreferrer noopener";
    i = m.index! + m[0].length;
  }
  p.append(source.slice(i));
}
// Retain the existing Show and Leader when entering or leaving the article.
// The live figure therefore uses exactly the same constraints, cameras,
// interactions and playback time as presentation mode.
export function createReader(
  leader: Leader,
  show: Show,
  prefs: Obj,
  sync: () => void,
  present: () => void,
) {
  const meta = leader.plan.document.meta,
    t = translate(prefs.language);
  const items = (meta["x-reading"] as Unit[] | undefined) ?? [];
  if (!items.length) return;
  let live = false,
    at = -1,
    anim = 0,
    running = false,
    time = 0,
    total = 0,
    frame = -1;
  const app = document.getElementById("app")!;
  const page = append(document.body, "div");
  page.id = "reader";
  page.hidden = true;
  const head = append(page, "header"),
    contents = append(head, "details"),
    summary = append(contents, "summary", t("readIndex"));
  summary.setAttribute("aria-label", t("readIndex"));
  const toc = append(contents, "nav");
  append(head, "strong", meta.title || "DeziroSlides");
  const button = (parent: HTMLElement, k: string, fn: () => void) => {
    const b = append(parent, "button", t(k));
    b.type = "button";
    b.dataset.read = k;
    b.onclick = fn;
    return b;
  };
  const returnButton = button(head, "readSwitch", exit);
  returnButton.className = "primary";
  const main = append(page, "main"),
    figure = append(main, "figure"),
    sheet = append(figure, "div");
  sheet.className = "reader-sheet";
  sheet.style.aspectRatio = show.deck.width + "/" + show.deck.height;
  const tools = append(figure, "div");
  tools.className = "read-tools";
  const previous = button(tools, "readPrevious", () => focus(at - 1, true));
  const play = button(tools, "readPlay", toggle);
  const range = append(tools, "input");
  range.type = "range";
  range.min = "0";
  range.max = "1000";
  range.step = "1";
  range.value = "1000";
  range.setAttribute("aria-label", t("readScrub"));
  const next = button(tools, "readNext", () => focus(at + 1, true));
  const enlarge = button(tools, "readEnlarge", () => zoom());
  const magnify = append(tools, "input");
  magnify.type = "range";
  magnify.min = "1";
  magnify.max = "4";
  magnify.step = ".25";
  magnify.value = "1";
  magnify.hidden = true;
  magnify.setAttribute("aria-label", t("readEnlarge"));
  const resizeImage = () => {
    const factor = Number(magnify.value);
    const x =
      (sheet.scrollLeft + sheet.clientWidth * 0.5) /
      Math.max(1, sheet.scrollWidth);
    const y =
      (sheet.scrollTop + sheet.clientHeight * 0.5) /
      Math.max(1, sheet.scrollHeight);
    app.style.width = factor * 100 + "%";
    app.style.height =
      Math.max(
        100,
        (100 * sheet.clientWidth * factor * show.deck.height) /
          (sheet.clientHeight * show.deck.width),
      ) + "%";
    sheet.scrollLeft = x * sheet.scrollWidth - sheet.clientWidth * 0.5;
    sheet.scrollTop = y * sheet.scrollHeight - sheet.clientHeight * 0.5;
    show.current.fit();
  };
  magnify.oninput = resizeImage;
  document.addEventListener("contextmenu", (e) => {
    if (!live || document.querySelector("dialog[open]")) return;
    const rows = selectionItems(e, t, (msg) => show.tip(msg));
    for (const b of [previous, play, next, enlarge, returnButton])
      rows.push({
        id: b.dataset.read!,
        label: b.textContent ?? "",
        group: b === returnButton,
        disabled: b.disabled,
        run: () => b.click(),
      });
    openMenu(e, rows, t("readMode"));
  });
  const label = append(figure, "figcaption");
  const story = append(main, "article");
  const sections: HTMLElement[] = [],
    links: HTMLAnchorElement[] = [];
  const address = (i: number) => "chapter-" + String(i + 1);
  let chapter = "";
  for (const [i, item] of items.entries()) {
    const title = item.title || item.slide || t("page") + " " + item.page;
    const link = append(
      toc,
      "a",
      String(i + 1).padStart(2, "0") + "　" + title,
    );
    link.href = "#" + address(i);
    links.push(link);
    link.onclick = (e) => {
      e.preventDefault();
      contents.open = false;
      focus(i, true);
    };
    const section = append(story, "section");
    sections.push(section);
    section.id = address(i);
    section.setAttribute("aria-label", title);
    const name = [item.section, item.slide !== title ? item.slide : ""]
      .filter(Boolean)
      .join(" · ");
    if (chapter !== name) {
      chapter = name;
      if (chapter) append(section, "small", name);
    }
    const heading = append(section, "h2");
    const anchor = append(heading, "a", title);
    anchor.href = link.href;
    anchor.onclick = link.onclick;
    if (item.text) append(section, "p", item.text);
    for (const cap of item.captions ?? [])
      append(section, "p", cap).className = "reader-caption";
    if (item.sources?.length) {
      const refs = append(section, "footer");
      append(refs, "b", t("readSource"));
      for (const s of item.sources) cite(refs, s);
    }
    if (item.last > item.first) {
      const anchors = append(section, "ol");
      for (let n = item.first; n <= item.last; n++) {
        const step = leader.plan.stops?.[n],
          text = n > 0 ? leader.plan.document.steps[n - 1]?.title : "";
        if (step?.stepIndex === 0 || !n || (!text && n === item.first))
          continue;
        const li = append(anchors, "li");
        const point = button(li, "readOpen", () => {
          focus(i, true);
          let t = 0;
          for (let j = item.first; j < n; j++) t += duration(j) + 450;
          sample(t + duration(n));
          pause();
        });
        point.textContent = text || t("step") + " " + (step?.stepIndex ?? n);
        point.dataset.at = String(n);
      }
    } else if (items.length > 1)
      button(section, "readOpen", () => focus(i, true));
  }
  const duration = (idx: number) => leader.plan.steps[idx - 1]?.durationMs ?? 0;
  function durationIn(item: Unit) {
    let ms = 0;
    for (let i = item.first; i <= item.last; i++)
      ms += duration(i) + (i === item.last ? 0 : 450);
    return ms;
  }
  function pause() {
    running = false;
    cancelAnimationFrame(anim);
    play.textContent = t(time >= total ? "readReplay" : "readPlay");
  }
  function zoom(force?: boolean) {
    const active = force ?? !page.classList.contains("large");
    page.classList.toggle("large", active);
    enlarge.textContent = t(active ? "readReduce" : "readEnlarge");
    enlarge.setAttribute("aria-pressed", String(active));
    magnify.hidden = !active;
    if (active) {
      magnify.value = innerWidth <= 860 ? "2.25" : "1";
      resizeImage();
    } else {
      app.style.removeProperty("width");
      app.style.removeProperty("height");
      if (live && at >= 0)
        window.scrollBy({
          top: sections[at].getBoundingClientRect().top - guide(),
          behavior: "instant",
        });
    }
    show.current.fit();
  }
  function mark() {
    if (at < 0) return;
    for (const btn of sections[at].querySelectorAll<HTMLButtonElement>(
      "[data-at]",
    )) {
      btn.setAttribute(
        "aria-pressed",
        String(Number(btn.dataset.at) === leader.index),
      );
    }
  }
  function locate() {
    mark();
    try {
      history.replaceState(null, "", "#" + address(at));
    } catch {}
    label.textContent = [
      t("readFigure") + " " + (at + 1) + " / " + items.length,
      items[at].title,
    ]
      .filter(Boolean)
      .join(" · ");
  }
  function sample(ms: number) {
    time = Math.max(0, Math.min(ms, total));
    range.value = String(Math.round(total ? (time / total) * 1000 : 1000));
    const item = items[at];
    let idx = item.first,
      pos = time;
    while (idx < item.last && pos >= duration(idx) + 450) {
      pos -= duration(idx) + 450;
      idx++;
    }
    if (
      frame !== idx ||
      leader.index !== idx ||
      (leader.state.explore?.stack as unknown[] | undefined)?.length
    ) {
      leader.seek(idx, true);
      frame = idx;
      mark();
    }
    const s = leader.state;
    s.positionMs = Math.min(s.durationMs, pos);
    s.direction = "forward";
    s.sentAt = performance.now();
    s.status = s.positionMs < s.durationMs ? "paused" : "idle";
    s.automatic = false;
    sync();
  }
  function toggle() {
    if (running) {
      pause();
      return;
    }
    if (total <= 0) return;
    running = true;
    play.textContent = t("readPause");
    const started = performance.now() - (time >= total ? 0 : time);
    const tick = (now: number) => {
      if (!live || !running) return;
      sample(now - started);
      if (time >= total) pause();
      else anim = requestAnimationFrame(tick);
    };
    anim = requestAnimationFrame(tick);
  }
  range.oninput = () => {
    pause();
    sample((Number(range.value) * total) / 1000);
    pause();
  };
  function focus(i: number, scroll = false, keep = false) {
    if (i < 0 || i >= items.length) return;
    if (at >= 0) {
      sections[at].removeAttribute("aria-current");
      links[at].removeAttribute("aria-current");
    }
    at = i;
    const item = items[i];
    sections[i].setAttribute("aria-current", "true");
    links[i].setAttribute("aria-current", "true");
    total = durationIn(item);
    frame = -1;
    if (keep) {
      frame = leader.index;
      time = leader.state.positionMs;
      for (let n = item.first; n < frame; n++) time += duration(n) + 450;
      range.value = String(Math.round(total ? (time / total) * 1000 : 1000));
    } else sample(total);
    pause();
    previous.disabled = i === 0;
    next.disabled = i === items.length - 1;
    play.disabled = range.disabled = !total;
    locate();
    if (scroll && !page.classList.contains("large")) {
      const delta = sections[i].getBoundingClientRect().top - guide();
      window.scrollBy({ top: delta, behavior: "instant" });
    }
  }
  function guide() {
    return Math.max(
      head.getBoundingClientRect().bottom + 22,
      window.innerWidth <= 860
        ? figure.getBoundingClientRect().bottom + 24
        : innerHeight * 0.3,
    );
  }
  let pending = false;
  let priorWidth = innerWidth,
    priorHeight = innerHeight;
  function resize() {
    priorWidth = innerWidth;
    priorHeight = innerHeight;
    if (!live || at < 0) return;
    if (page.classList.contains("large")) {
      resizeImage();
      return;
    }
    window.scrollBy({
      top: sections[at].getBoundingClientRect().top - guide(),
      behavior: "instant",
    });
  }
  window.addEventListener("resize", resize);
  function scroll() {
    if (!live || pending || page.classList.contains("large")) return;
    pending = true;
    requestAnimationFrame(() => {
      pending = false;
      if (!live || page.classList.contains("large")) return;
      if (innerWidth !== priorWidth || innerHeight !== priorHeight) {
        resize();
        return;
      }
      let lo = 0,
        hi = sections.length;
      const edge = guide() + 2;
      while (lo + 1 < hi) {
        const mid = (lo + hi) >> 1;
        if (sections[mid].getBoundingClientRect().top <= edge) lo = mid;
        else hi = mid;
      }
      if (lo !== at) focus(lo);
    });
  }
  function open(initial = -1) {
    if (live) return;
    if ("scrollRestoration" in history) history.scrollRestoration = "manual";
    live = true;
    show.reading = true;
    if (document.fullscreenElement)
      void document.exitFullscreen().catch(() => {});
    const state = leader.state;
    leader.advance(performance.now());
    state.automatic = false;
    if (state.status === "playing") state.status = "paused";
    state.timer.running = false;
    if (state.blackout !== "none") state.blackout = "none";
    document.documentElement.classList.add("is-reading");
    page.hidden = false;
    sheet.append(app);
    show.current.fit();
    let k =
      initial >= 0
        ? initial
        : items.findIndex(
            (it) => it.first <= leader.index && it.last >= leader.index,
          );
    k = k < 0 || k >= items.length ? 0 : k;
    focus(
      k,
      true,
      initial < 0 &&
        leader.index >= items[k].first &&
        leader.index <= items[k].last,
    );
    if (initial >= 0) {
      requestAnimationFrame(() =>
        requestAnimationFrame(() => {
          if (live && at === k)
            window.scrollBy({
              top: sections[k].getBoundingClientRect().top - guide(),
              behavior: "instant",
            });
        }),
      );
    }
    sync();
  }
  function exit() {
    if (!live) return;
    pause();
    zoom(false);
    live = false;
    show.reading = false;
    contents.open = false;
    document.body.prepend(app);
    page.hidden = true;
    document.documentElement.classList.remove("is-reading");
    try {
      history.replaceState(null, "", location.href.split("#")[0]);
    } catch {}
    window.scrollTo(0, 0);
    show.current.fit();
    present();
    sync();
  }
  window.addEventListener("scroll", scroll, { passive: true });
  window.addEventListener("hashchange", () => {
    if (!live) return;
    const i = sections.findIndex((el) => location.hash === "#" + el.id);
    if (i >= 0) focus(i, true);
  });
  document.addEventListener(
    "keydown",
    (e) => {
      if (
        !live ||
        e.key !== "Escape" ||
        document.querySelector(".playback-menu,dialog[open]")
      )
        return;
      if (contents.open) contents.open = false;
      else if (page.classList.contains("large")) zoom(false);
      else exit();
      e.preventDefault();
      e.stopImmediatePropagation();
    },
    true,
  );
  app.addEventListener(
    "pointerdown",
    () => {
      if (live) pause();
    },
    { capture: true },
  );
  const nav = app.querySelector<HTMLElement>(".stage-nav");
  if (nav) {
    const btn = button(nav, "readMode", () => open());
    btn.title = t("readMode");
    btn.dataset.playbackCommand = "reader";
    btn.setAttribute("aria-label", t("readMode"));
    btn.textContent = "";
    btn.innerHTML =
      '<svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M3 4q6-1 9 2 3-3 9-2v15q-5-1-9 2-4-3-9-2zM12 6v15"/></svg>';
  }
  return {
    open,
    exit,
    pause,
    get active() {
      return live;
    },
  };
}

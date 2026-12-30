import { preferBackend, modes } from "../engine/motion/effects";
import { WheelGate, ownsWheel, zoomAt } from "../engine/wheel";
import { Deck } from "../engine/browser";
import type { Obj } from "../engine/plan";
import { Scene } from "../engine/scene";
import { rich } from "../engine/content";
import { translate, theme } from "../i18n";
import {
  dialogPicker,
  editMenu,
  openMenu,
  selectionItems,
  type Item,
} from "./menu";
import { Action, State, sampleTime, uid } from "./protocol";
import { noteAt as readNote } from "./notes";
import { Movie } from "./movie";
import { Display, subdeck } from "../engine/display";
import { openPresenterMap } from "./speakerMap";
import {
  Journey,
  sceneDef,
  initExplore,
  localTimeline,
} from "../engine/browser";
import { schedule } from "../engine/timing";
import { PaintBudget } from "../engine/semantics";
import { Controls, exploration } from "./controls";
import "./show.css";
export const $ = (id: string) => document.getElementById(id)!;
function make(tag: string, parent: HTMLElement, cls = "") {
  const el = document.createElement(tag);
  el.className = cls;
  parent.append(el);
  return el;
}
const fmt = (ms: number) =>
  [Math.floor(ms / 60000), Math.floor(ms / 1000) % 60]
    .map((v) => String(v).padStart(2, "0"))
    .join(":");
export class Surface {
  frame: HTMLElement;
  canvas: HTMLElement;
  scene: Scene;
  display: Display;
  svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  resize: ResizeObserver;
  scale = 1;
  constructor(
    readonly host: HTMLElement,
    readonly deck: Deck,
    language = "en",
  ) {
    this.frame = make("div", host, "frame");
    this.canvas = make("div", this.frame, "view");
    this.scene = new Scene(deck, this.canvas);
    this.display = new Display(this.scene, language);
    this.svg.setAttribute("viewBox", "0 0 " + deck.width + " " + deck.height);
    this.svg.classList.add("ink");
    this.frame.append(this.svg);
    Object.assign(this.frame.style, {
      width: deck.width + "px",
      height: deck.height + "px",
    });
    this.resize = new ResizeObserver(() => this.fit());
    this.resize.observe(host);
    this.fit();
  }
  fit() {
    const w = this.host.clientWidth,
      h = this.host.clientHeight,
      k = Math.min(w / this.deck.width, h / this.deck.height);
    if (k > 0) this.scale = k;
    this.frame.style.transform =
      "translate(" +
      (w - k * this.deck.width) / 2 +
      "px," +
      (h - k * this.deck.height) / 2 +
      "px) scale(" +
      k +
      ")";
  }
  destroy() {
    this.display.destroy();
    this.resize.disconnect();
    this.frame.remove();
  }
  private last = "";
  private lastLight = "";
  private view = "";
  annotate(s: State) {
    const v = s.view,
      key = JSON.stringify(v);
    if (this.view !== key) {
      this.canvas.style.transition =
        v.zoom === 1 && !matchMedia("(prefers-reduced-motion: reduce)").matches
          ? "transform 200ms ease-out"
          : "none";
      this.canvas.style.transform =
        "translate(" +
        (50 - 100 * v.center[0] * v.zoom) +
        "%," +
        (50 - 100 * v.center[1] * v.zoom) +
        "%) scale(" +
        v.zoom +
        ")";
      this.canvas.style.transformOrigin = "0 0";
      this.view = key;
    }
    const l = s.laser,
      light = l.active ? l.x + "," + l.y : "";
    if (light !== this.lastLight) {
      const prev = this.frame.querySelector<HTMLElement>(".light.live");
      if (prev) {
        prev.classList.remove("live");
        prev.style.animation = "";
        setTimeout(() => prev.remove(), 430);
      }
      if (light) {
        const dot = make("div", this.frame, "light live");
        Object.assign(dot.style, {
          left: l.x * 100 + "%",
          top: l.y * 100 + "%",
          animation: "none",
        });
      }
      this.lastLight = light;
    }
    this.frame.toggleAttribute(
      "data-laser",
      l.active && s.blackout === "none" && s.status !== "ended",
    );
    this.frame.dataset.tool = s.tool;
    const last = s.strokes.at(-1),
      token =
        s.strokes.length +
        ":" +
        (last?.id ?? "") +
        ":" +
        (last?.points.length ?? 0);
    if (this.last === token) return;
    if (!last && s.tool !== "eraser" && this.svg.childElementCount) {
      const old = this.svg.cloneNode(true) as SVGElement;
      old.style.animation = "vanish .24s forwards";
      this.frame.append(old);
      setTimeout(() => old.remove(), 250);
    }
    this.last = token;
    this.svg.replaceChildren();
    for (const st of s.strokes) {
      const el = document.createElementNS(this.svg.namespaceURI, "polyline"),
        pen = st.tool === "pen";
      el.setAttribute(
        "points",
        (st.points.length === 1 ? [st.points[0], st.points[0]] : st.points)
          .map((p) => p[0] * this.deck.width + "," + p[1] * this.deck.height)
          .join(" "),
      );
      el.setAttribute("stroke", pen ? "#fe4256" : "#ffe234");
      el.setAttribute("stroke-width", pen ? "4" : "20");
      el.setAttribute("opacity", pen ? "1" : ".5");
      el.setAttribute("fill", "none");
      el.setAttribute("stroke-linecap", "round");
      el.setAttribute("stroke-linejoin", "round");
      this.svg.append(el);
    }
  }
}
const toolbar = [
  "prev",
  "next",
  "laser",
  "pen",
  "highlighter",
  "eraser",
  "clear",
  "black",
  "white",
  "grid",
  "reset",
];
export class Show {
  reading = false;
  private movie: Movie;
  private controls: Controls;
  private predictor: Journey;
  private budget = new PaintBudget();
  private sequence = 0;
  private invalidated = 0;
  private dropped = 0;
  private invalidate = () => {
    if (this.invalidated) this.dropped++;
    this.invalidated++;
  };
  private readonly flat = !CSS.supports(
    "transform",
    "matrix3d(1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1)",
  );
  private readonly reduced = window.matchMedia(
    "(prefers-reduced-motion: reduce)",
  );
  private previewKey = "";
  private pathKey = "";
  private noteKey = "";
  current: Surface;
  next?: Surface;
  snapshot?: State;
  offset = 0;
  private index = 0;
  private dest = -1;
  private last = "";
  private font = 19;
  private tipTimer = 0;
  private toolsTimer = 0;
  private views: Surface[] = [];
  private jump = "";
  private t;
  private stepMap = new Map<string, number>();
  private stroke = false;
  private ctrlLaser = false;
  private timed = false;
  private visited = new Set<number>();
  private map?: ReturnType<typeof openPresenterMap>;
  constructor(
    readonly deck: Deck,
    readonly prefs: Obj,
    readonly presenter: boolean,
    readonly dispatch: (a: Action) => void,
    readonly toggleFullscreen?: () => void,
    readonly fetchNote?: () => Promise<string>,
  ) {
    document.body.classList.add("playback");
    preferBackend(prefs.backend);
    this.t = translate(prefs.language);
    if (prefs.menuTheme) {
      for (const [k, v] of Object.entries(theme(prefs.menuTheme)))
        if (
          k.startsWith("--menu-") ||
          k.startsWith("--tool-") ||
          [
            "--bg",
            "--border",
            "--muted",
            "--ink",
            "--radius",
            "--blur",
            "--selected",
            "--panel",
            "--accent",
          ].includes(k)
        )
          document.body.style.setProperty(k, String(v));
    }
    this.timed = schedule(deck.plan).some((v) => v > 0);
    deck.plan.document.steps.forEach((step, i) =>
      this.stepMap.set(step.id, i + 1),
    );
    const t = this.t;
    $("app").innerHTML = presenter
      ? `<main id="console">
  <div class="header"><strong id="heading"></strong><div class="line timers"><span class="time" id="clock"></span><span class="time" id="duration"></span>
  <button data-cmd="up"></button><input id="remaining" min="1" max="1440" type="number" value="10"><button data-cmd="down"></button>
  <button id="toggle" data-cmd="timer"></button><button data-cmd="restart"></button></div></div>
  <div class="body"><section class="left"><div class="viewport" id="main"></div><div class="tools" id="tools"></div></section>
  <section class="right"><div class="viewport" id="next"></div><div class="line"><strong id="notesTitle"></strong><div class="btns"><button data-cmd="smaller">A−</button><button data-cmd="larger">A+</button></div></div><article class="notes" id="notes"></article></section></div>
  <div id="steps" class="strip"></div><div class="bottom line"><button data-cmd="prev"></button><span id="counter"></span><button data-cmd="exit"></button><button class="primary" data-cmd="next"></button></div></main>`
      : `<div id="screen" class="viewport"></div><aside id="floating" class="notes" hidden><div class="line"><strong id="floatingTitle"></strong><button data-cmd="notes">×</button></div><article id="floatingText"></article></aside><div id="mask" hidden></div>`;
    $("app").insertAdjacentHTML(
      "beforeend",
      '<div id="overview" hidden></div><div id="tip" class="tip" role="status" hidden></div>',
    );
    if (!presenter) {
      $("floatingTitle").textContent = t("notes");
      $("floating")
        .querySelector("button")!
        .setAttribute("aria-label", t("close"));
    } else $("remaining").setAttribute("aria-label", t("down"));
    this.current = new Surface(
      $(presenter ? "main" : "screen"),
      deck,
      prefs.language,
    );
    this.current.canvas.addEventListener("repaintframe", this.invalidate);
    document.addEventListener("visibilitychange", this.invalidate);
    document.addEventListener("fullscreenchange", this.invalidate);
    this.predictor = new Journey(deck.plan, prefs.keep);
    this.controls = new Controls(
      deck.plan,
      this.current.display,
      presenter,
      t,
      (event) => this.dispatch({ inputId: uid(), type: "event", event }),
      (text) => this.tip(text),
    );
    this.movie = new Movie(
      this.current.frame,
      deck.plan.document.meta["x-assets"] ?? {},
      presenter,
      (key) => this.tip(t(key)),
      t("movieHelp"),
    );
    if (presenter) {
      const line = make(
        "div",
        document.querySelector<HTMLElement>(".right")!,
        "speaker-path",
      );
      line.id = "path";
      line.hidden = true;
      $("notes").before(line);
      for (const k of toolbar.slice(2)) {
        const b = make("button", $("tools"));
        b.dataset.cmd = k;
      }
      $("notesTitle").textContent = t("notes");
      const status = make(
        "span",
        document.querySelector<HTMLElement>(".bottom")!,
        "pace-status",
      );
      status.id = "pace";
      status.hidden = true;
      $("counter").after(status);
      if (this.timed) {
        const button = make("button", $("tools"));
        button.dataset.cmd = "auto";
        button.textContent = t("timingAuto") + "  A";
      }
      const steps = $("steps");
      new ResizeObserver(() => {
        steps
          .querySelector(".on")
          ?.scrollIntoView({ block: "nearest", inline: "nearest" });
      }).observe(steps);
      for (let i = 0; i < deck.plan.steps.length + 1; i++) {
        const b = make("button", $("steps"));
        b.dataset.step = String(i);
        b.textContent = this.multi
          ? this.title(i)
          : i
            ? i + "  " + this.title(i)
            : t("base");
        b.title = b.textContent ?? "";
        b.onclick = () => this.go("jump", i);
      }
    }
    for (const b of document.querySelectorAll<HTMLElement>("[data-cmd]")) {
      const k = b.dataset.cmd!;
      if (!b.textContent) b.textContent = t(k === "restart" ? "reset" : k);
      b.onclick = () => this.command(k);
    }
    window.addEventListener("keydown", (e) => {
      if (!this.reading) this.key(e);
    });
    window.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      if (this.reading) editMenu(e, this.t, (text) => this.tip(text));
      else this.context(e);
    });
    this.pointing();
    this.navigation();
    requestAnimationFrame(this.draw);
  }
  get multi() {
    return !!this.deck.plan.stops?.at(-1)?.routeIndex;
  }
  title(i: number) {
    const p = this.deck.plan.stops?.[i];
    if (p && this.multi)
      return (
        p.number +
        (p.stepIndex ? "." + p.stepIndex : "") +
        "  " +
        ((p.stepIndex && this.deck.plan.document.steps[i - 1]?.title) ||
          p.title ||
          this.t("page") + " " + p.number)
      );
    return i
      ? this.deck.plan.document.steps[i - 1].title || this.t("step") + " " + i
      : this.t("base");
  }
  go(type: string, value?: number, point?: number[], tool?: string) {
    this.dispatch({ type, value, point, tool, inputId: uid() });
  }
  tip(msg: string, delay = 2400) {
    $("tip").textContent = msg;
    $("tip").hidden = false;
    clearTimeout(this.tipTimer);
    this.tipTimer = window.setTimeout(() => ($("tip").hidden = true), delay);
  }
  accept(s: State) {
    const prev = this.snapshot;
    if (
      prev &&
      (s.sessionId !== prev.sessionId ||
        s.revision !== prev.revision ||
        s.sequence <= prev.sequence)
    )
      return;
    this.snapshot = s;
    const hidden = this.controls.bar.hidden;
    this.controls.update(s);
    if (!this.presenter && hidden && !this.controls.bar.hidden)
      this.wakeTools();
    const x = exploration(s),
      nested = localTimeline(this.deck.plan, x);
    const deck = nested ? subdeck(this.deck, x!.local.sceneId) : this.deck;
    this.index = s.stepId === null ? 0 : this.stepMap.get(s.stepId)!;
    if (!nested) this.visited.add(this.index);
    this.map?.update(this.index);
    const i = nested ? x!.local.step : this.index;
    const dest =
      !x?.local.soloClock && s.status === "playing" && s.direction === "reverse"
        ? Math.max(0, i - 1)
        : i;
    if (!this.presenter) {
      $("mask").hidden = s.blackout === "none";
      $("mask").style.backgroundColor = s.blackout;
    }
    if (s.status === "ended" && prev?.status !== "ended")
      this.tip(this.t("end"));
    this.current.annotate(s);
    for (const b of document.querySelectorAll<HTMLElement>("[data-cmd]"))
      b.classList.toggle(
        "on",
        [s.tool, s.timer.mode, s.blackout].includes(b.dataset.cmd!),
      );
    if (this.presenter) {
      const button =
        document.querySelector<HTMLButtonElement>("[data-cmd=auto]");
      if (button) {
        button.hidden = !!s.rehearsing;
        button.classList.toggle("on", !!s.automatic);
        button.setAttribute("aria-pressed", String(!!s.automatic));
      }
      $("pace").hidden = !(s.rehearsing || s.automatic);
      $("pace").textContent = s.rehearsing
        ? this.t("rehearse")
        : this.t("timingAuto") +
          " · " +
          (s.remainingMs
            ? Math.ceil(s.remainingMs / 1000) + "s"
            : this.t("timingManual"));
    }
    if (prev && s.automatic !== prev.automatic && this.timed && !s.rehearsing)
      this.tip(this.t(s.automatic ? "timingOn" : "timingOff"));
    if (this.presenter)
      $("toggle").textContent = this.t(s.timer.running ? "pause" : "resume");
    const solo =
      x?.local.mode === "single"
        ? x.local.columns[x.local.active[0]]
        : undefined;
    const noteKey = [
      dest,
      x?.local.sceneId,
      nested ?? 0,
      solo?.sceneId,
      solo?.step,
      solo?.missing,
    ].join("/");
    if (noteKey !== this.noteKey) {
      this.noteKey = noteKey;
      this.dest = dest;
      const notesDeck =
        solo && !solo.missing ? subdeck(this.deck, solo.sceneId) : deck;
      const noteAt = solo && !solo.missing ? solo.step : dest;
      this.note = readNote(notesDeck.plan, noteAt);
      this.renderNote();
      if (this.presenter) {
        const p = this.deck.plan.stops?.[nested ? this.index : dest];
        $("counter").textContent =
          p && this.multi
            ? p.routeIndex +
              1 +
              " / " +
              (1 + this.deck.plan.stops!.at(-1)!.routeIndex) +
              (p.stepCount
                ? "   ·   " +
                  this.t("step") +
                  " " +
                  p.stepIndex +
                  " / " +
                  p.stepCount
                : "")
            : dest + " / " + this.deck.plan.steps.length;
        const path = x
          ? [...x.stack.map((f) => f.local.sceneId), x.local.sceneId]
              .map((id) => sceneDef(this.deck.plan, id).title || id)
              .join("  ›  ")
          : "";
        if (nested)
          $("counter").textContent =
            this.t("step") + " " + dest + " / " + deck.plan.steps.length;
        $("heading").textContent = nested
          ? path
          : (p?.section ? p.section + "   /   " : "") + this.title(dest);
        if (p?.section && !nested && this.multi) {
          const members = this.deck.plan.stops!.filter(
            (q) => q.section === p.section && !q.stepIndex,
          );
          const at = members.findIndex((q) => q.routeIndex === p.routeIndex);
          if (at >= 0)
            $("heading").textContent =
              p.section +
              "  " +
              (at + 1) +
              "/" +
              members.length +
              "   ·   " +
              this.title(dest);
        }
        $("heading").title = $("heading").textContent ?? "";
        for (const b of document.querySelectorAll<HTMLElement>("[data-step]")) {
          const cur = b.dataset.step === String(nested ? this.index : dest);
          b.classList.toggle("on", cur);
          if (cur) b.scrollIntoView({ block: "nearest", inline: "nearest" });
        }
      }
      const description = x
        ? sceneDef(this.deck.plan, x.local.sceneId).spatial?.description
        : "";
      if (description && (this.flat || this.reduced.matches))
        this.tip(description, 4600);
    }
    const prediction = [noteKey, x?.serial, s.status, s.direction].join("/");
    if (this.presenter && prediction !== this.previewKey) {
      this.previewKey = prediction;
      this.preview(s);
    }
    this.paint();
    this.movie.apply(s, this.offset);
  }
  private branches(s: State) {
    const x = exploration(s);
    if (!x) return;
    const choices = new Map<string, Obj>();
    for (const pane of this.current.display.painted)
      for (const rule of pane.events) {
        const { type, elementId, key } = rule.on;
        if (!["click", "activate", "key", "hover"].includes(type)) continue;
        if (
          elementId &&
          pane.scene.nodes.get(elementId)?.getAttribute("role") !== "button"
        )
          continue;
        const event = {
          type: type === "click" ? "activate" : type,
          elementId,
          key,
          viewId: pane.id || undefined,
        };
        for (const a of rule.actions)
          if (a.type === "openScene" && !choices.has(a.sceneId)) {
            if (rule.when !== undefined) {
              const simulated = this.predictor.run(s, {
                type: "event",
                event,
              }).data.explore;
              if (simulated.problem || simulated.local.sceneId !== a.sceneId)
                continue;
            }
            choices.set(a.sceneId, event);
          }
      }
    const ids = x.stack.length
      ? [...x.stack.map((f) => f.local.sceneId), x.local.sceneId]
      : [];
    const key = JSON.stringify([ids, [...choices]]);
    if (key === this.pathKey) return;
    this.pathKey = key;
    const line = $("path");
    const title = (id: string) => sceneDef(this.deck.plan, id).title || id;
    line.replaceChildren();
    if (ids.length) line.textContent = ids.map(title).join("  ›  ");
    for (const [id, event] of choices) {
      const button = make("button", line);
      button.dataset.branch = id;
      button.textContent = "↗ " + title(id);
      button.onclick = () =>
        this.dispatch({ inputId: uid(), type: "event", event });
    }
    line.hidden = !ids.length && !choices.size;
  }
  private preview(s: State) {
    let next = this.predictor.run(
      s.explore
        ? s
        : { ...s, explore: initExplore(this.deck.plan, this.index) },
      { type: "next" },
    ).data;
    if (next.status === "playing")
      next = this.predictor.run(next, { type: "settle" }).data;
    if (s.status === "ended" || next.status === "ended") {
      this.next?.destroy();
      this.next = undefined;
      $("next").textContent = this.t("end");
      return;
    }
    if (!this.next) {
      $("next").replaceChildren();
      this.next = new Surface($("next"), this.deck, this.prefs.language);
    }
    this.next.display.draw(next.explore.index, next.positionMs, next.explore, {
      flat: this.flat,
      parallax: this.reduced.matches ? [0, 0] : undefined,
    });
  }
  repaintStage() {
    this.last = "";
    this.paint();
  }
  private paint() {
    const s = this.snapshot;
    if (!s) return;
    const { positionMs, valueMs } = sampleTime(
      s,
      performance.now() + this.offset,
    );
    const x = exploration(s);
    const moving = s.status === "playing";
    const sample =
      moving && this.reduced.matches
        ? s.direction === "reverse"
          ? 0
          : s.durationMs
        : positionMs;
    const outputScale = this.current.scale * (devicePixelRatio || 1);
    const key = [
      this.index,
      s.status,
      s.direction,
      Math.floor(sample),
      x?.serial,
      outputScale,
    ].join("/");
    if (this.invalidated || this.last !== key) {
      this.invalidated = 0;
      const now = performance.now();
      this.current.display.draw(this.index, sample, x, {
        interactive: true,
        flat: this.flat,
        parallax: this.reduced.matches ? [0, 0] : undefined,
        continuous: moving || !!x?.local.camera,
        quality: moving ? this.budget.sample(now) : this.budget.quality,
        outputScale,
      });
      this.controls.issues();
      this.controls.sampleVariables(this.current.display.variables);
      if (x?.local.followMs || x?.local.soloClock)
        this.controls.timeline(sample);
      if (this.presenter) this.branches(s);
      // Expose the last frame actually drawn to desktop and browser UI tests.
      // Diagnostics contain no slide content or screenshots. Only successful,
      // synchronous submissions advance the visible generation and hit clock.
      const metric = this.current.display.metrics;
      const data = this.current.frame.dataset;
      data.frameSeq = String(++this.sequence);
      data.targetMs = String(sample);
      data.evalMs = metric.evaluate.toFixed(2);
      data.paintMs = metric.paint.toFixed(2);
      data.commitMs = metric.commit.toFixed(2);
      data.bufferBytes = String(metric.bytes);
      data.dropped = String(this.dropped);
      data.quality = String(this.budget.quality);
      this.current.frame.dataset.stepIndex = String(this.index);
      this.current.frame.dataset.positionMs = String(positionMs);
      this.current.frame.dataset.playback = s.status;
      this.current.frame.dataset.scene = x?.local.sceneId ?? "";
      this.current.frame.dataset.depth = String(x?.stack.length ?? 0);
      this.current.frame.dataset.serial = String(x?.serial ?? 0);
      this.last = key;
    }
    if (this.presenter) {
      const time = fmt(valueMs);
      if ($("duration").textContent !== time) {
        $("duration").textContent = time;
        $("clock").textContent = new Date().toLocaleTimeString([], {
          hour: "2-digit",
          minute: "2-digit",
          hour12: false,
        });
      }
    }
  }
  private draw = () => {
    this.paint();
    requestAnimationFrame(this.draw);
  };
  private grid() {
    const grid = $("overview");
    grid.hidden = !grid.hidden;
    if (grid.hidden) {
      this.views.forEach((v) => v.destroy());
      this.views = [];
      grid.replaceChildren();
      return;
    }
    let section = "";
    for (let i = 0; i < this.deck.plan.steps.length + 1; i++) {
      const p = this.deck.plan.stops?.[i];
      if (p && this.multi) {
        if (p.stepIndex) continue;
        if (section !== p.section) {
          section = p.section;
          make("h3", grid).textContent = section;
        }
      }
      const b = make("button", grid),
        thumb = make("div", b, "thumb");
      const surface = new Surface(thumb, this.deck, this.prefs.language);
      surface.display.still(this.deck.plan.steps[i]?.enter ? i + 1 : i);
      this.views.push(surface);
      b.append(this.multi ? this.title(i) : i + "  " + this.title(i));
      b.onclick = () => {
        this.go("jump", i);
        this.grid();
      };
    }
  }
  private note?: string;
  private noteRequest = 0;
  private renderNote() {
    const token = ++this.noteRequest;
    const el = $(this.presenter ? "notes" : "floatingText");
    if (!this.presenter && $("floating").hidden) {
      el.replaceChildren();
      return;
    }
    const paint = (value?: string) => {
      if (this.noteRequest !== token) return;
      if (value?.trim()) el.innerHTML = rich(value, true);
      else
        el.textContent = this.t(
          value === undefined ? "notesMissing" : "emptyNote",
        );
      el.scrollTop = 0;
    };
    if (!this.presenter && this.fetchNote) {
      el.textContent = "…";
      void this.fetchNote().then(paint, () => paint());
    } else paint(this.note);
  }
  command(k: string) {
    if (k === "spaceMap" && this.deck.plan.stops?.length) {
      if (this.map || this.snapshot?.blackout !== "none") return;
      if (!$("overview").hidden) this.grid();
      this.map = openPresenterMap({
        deck: this.deck,
        presenter: this.presenter,
        language: this.prefs.language,
        index: this.index,
        visited: this.visited,
        title: (i) => this.title(i),
        state: () => this.snapshot!,
        event: (event) =>
          this.dispatch({ type: "event", inputId: uid(), event }),
        go: (i) => this.go("jump", i),
        close: () => {
          this.map = undefined;
        },
      });
      return;
    }
    if (k === "grid") {
      this.grid();
      return;
    }
    if (k === "notes" && !this.presenter) {
      $("floating").hidden = !$("floating").hidden;
      this.renderNote();
      return;
    }
    if (k === "smaller" || k === "larger") {
      this.font = Math.max(
        12,
        Math.min(50, this.font + (k === "smaller" ? -2 : 2)),
      );
      $("notes").style.fontSize = this.font + "px";
      return;
    }
    if (["pen", "highlighter", "eraser", "laser"].includes(k)) {
      this.go(
        "tool",
        undefined,
        undefined,
        this.snapshot?.tool === k ? "pointer" : k,
      );
      return;
    }
    if (k === "down") {
      this.go(
        k,
        Math.max(
          1,
          Math.min(
            1440,
            Number(($("remaining") as HTMLInputElement).value) || 10,
          ),
        ) * 60000,
      );
      return;
    }
    this.go(k);
  }
  private locate(value: string, temporary = false) {
    const [page, step = 0] = value.split(".").map(Number);
    const idx = this.multi
      ? this.deck.plan.stops!.findIndex(
          (p) => p.number === page && p.stepIndex === step,
        )
      : page;
    if (
      idx < 0 ||
      idx >= this.deck.plan.steps.length + 1 ||
      !Number.isInteger(idx)
    ) {
      this.tip(this.t("offRoute"));
      return false;
    }
    if (temporary) this.controls.send({ type: "visitPage", index: idx });
    else this.go("jump", idx);
    $("tip").hidden = true;
    if (!$("overview").hidden) this.grid();
    return true;
  }
  private locateDialog() {
    const t = this.t,
      dlg = make("dialog", document.body, "locate-dialog") as HTMLDialogElement;
    const form = make("form", dlg);
    const label = make("label", form);
    label.textContent = t(this.multi ? "jumpPageStep" : "jumpStep");
    const input = make("input", label) as HTMLInputElement;
    input.required = true;
    input.inputMode = this.multi ? "decimal" : "numeric";
    input.pattern = this.multi ? "[0-9]+([.][0-9]+)?" : "[0-9]+";
    input.maxLength = 11;
    input.placeholder = this.multi ? "3.1" : "0";
    const add = (key: string) => {
      const b = make("button", form) as HTMLButtonElement;
      b.type = "submit";
      b.value = key;
      b.textContent = t(key);
      return b;
    };
    add("mapGo");
    if (this.multi) add("mapTemp");
    const cancel = add("cancel");
    cancel.type = "button";
    cancel.onclick = () => dlg.close();
    form.onsubmit = (e) => {
      e.preventDefault();
      if (
        this.locate(
          input.value,
          (e.submitter as HTMLButtonElement)?.value === "mapTemp",
        )
      )
        dlg.close();
      else {
        input.setCustomValidity(t("offRoute"));
        input.reportValidity();
      }
    };
    input.oninput = () => input.setCustomValidity("");
    dlg.onclose = () => dlg.remove();
    dlg.showModal();
    input.focus();
  }
  private context(e: MouseEvent) {
    const s = this.snapshot,
      t = this.t;
    if (editMenu(e, t, (text) => this.tip(text)) || !s) return;
    this.jump = "";
    $("tip").hidden = true;
    const item = (
      id: string,
      hint = "",
      run = () => this.command(id),
    ): Item => ({ id, label: t(id), hint, run });
    const full = () =>
      item(
        document.fullscreenElement ? "exitFullscreen" : "enterFullscreen",
        "F",
        this.toggleFullscreen,
      );
    const root: Item[] =
      s.blackout === "none" ? selectionItems(e, t, (msg) => this.tip(msg)) : [];
    const showMenu = () => openMenu(e, root, t("playbackMenu"));
    if (
      this.toggleFullscreen &&
      document.querySelector("body > .bar:not([hidden])")
    ) {
      root.push(
        full(),
        item("startWindowed", "", () =>
          document
            .querySelector<HTMLButtonElement>('.bar [data-cmd="startWindowed"]')
            ?.click(),
        ),
        item("presenter", "S", () =>
          document
            .querySelector<HTMLButtonElement>('.bar [data-cmd="presenter"]')
            ?.click(),
        ),
      );
      return showMenu();
    }
    if (s.blackout !== "none") {
      root.push(
        item("menuUnmask", s.blackout === "black" ? "B" : "W", () =>
          this.command(s.blackout),
        ),
        item("menuExit", "Esc", () => this.command("exit")),
      );
      return showMenu();
    }
    if (!$("overview").hidden) {
      root.push(
        item("close", "Esc", () => this.grid()),
        item("menuJump", "", () => this.locateDialog()),
      );
      return showMenu();
    }
    const bounds = this.current.frame.getBoundingClientRect();
    const point = [
      (e.clientX - bounds.left) / bounds.width,
      (e.clientY - bounds.top) / bounds.height,
    ];
    const inside = point.every((x) => x >= 0 && x <= 1);
    const zoom = (delta: number) =>
      this.changeView(
        "zoom",
        delta,
        inside ? point : [0.5, 0.5],
        inside ? e : undefined,
      );
    const space = [
      item("zoomIn", `Ctrl+${t("menuWheel")} ↑`, () => zoom(-100)),
      item("zoomOut", `Ctrl+${t("menuWheel")} ↓`, () => zoom(100)),
      item("menuReset", "R", () => this.command("reset")),
    ];
    const nav = [
      item("menuJump", "", () => this.locateDialog()),
      item("grid", "G"),
      item("playStart", "", () => this.go("jump", 0)),
    ];
    if (this.deck.plan.stops?.length) nav.splice(1, 0, item("spaceMap", "M"));
    for (const [id, key, step] of [
      ["next", "→", 1],
      ["prev", "←", -1],
    ] as const)
      root.push(
        item(id, key, () => {
          if (!this.controls.columnStep(step)) this.command(id);
        }),
      );
    if (exploration(s) && ["playing", "paused"].includes(s.status))
      root.push(
        item(s.status === "paused" ? "resumeFrame" : "holdFrame", "K", () =>
          this.controls.send({ type: "hold" }),
        ),
      );
    root.push({
      id: "menuNavigate",
      label: t("menuNavigate"),
      children: nav,
      group: true,
    });
    this.controls.menuItems(e, space, root);
    root.push({ id: "menuSpace", label: t("menuSpace"), children: space });
    const tools: Item[] = [
      {
        ...item("menuPointer", "", () =>
          this.go("tool", undefined, undefined, "pointer"),
        ),
        checked: s.tool === "pointer",
      },
    ];
    for (const [id, hint] of [
      ["laser", "L"],
      ["pen", "P"],
      ["highlighter", "H"],
      ["eraser", "Shift+E"],
    ])
      tools.push({ ...item(id, hint), checked: s.tool === id });
    tools.push({
      ...item("menuClear", "E", () => this.command("clear")),
      group: true,
    });
    const screen = [item("black", "B"), item("white", "W")];
    if (!this.presenter)
      screen.push(
        {
          ...item("presenter", "S", () => this.command("speaker")),
          group: true,
        },
        {
          ...item("menuNotes", "N", () => this.command("notes")),
          checked: !$("floating").hidden,
        },
      );
    screen.push(
      item("wheelSettings", "", () =>
        document
          .querySelector<HTMLButtonElement>(
            '[data-playback-command="wheelSettings"]',
          )
          ?.click(),
      ),
    );
    root.push(
      { id: "menuTools", label: t("menuTools"), children: tools, group: true },
      { id: "menuDisplay", label: t("menuDisplay"), children: screen },
    );
    if (this.toggleFullscreen) root.push(full());
    root.push({
      ...item("menuExit", "Esc", () => this.command("exit")),
      group: true,
    });
    showMenu();
  }
  private key(e: KeyboardEvent) {
    if (e.isComposing || e.repeat || document.querySelector("dialog[open]"))
      return;
    // Some browsers consume Escape themselves, others also deliver keydown.
    // Neither should reset the deck as a side effect of leaving fullscreen.
    if (
      e.key === "Escape" &&
      this.toggleFullscreen &&
      document.fullscreenElement
    ) {
      e.preventDefault();
      this.toggleFullscreen();
      return;
    }
    if (e.key === "Escape" && !$("overview").hidden) {
      this.grid();
      e.preventDefault();
      return;
    }
    if (
      !this.jump &&
      e.target instanceof HTMLButtonElement &&
      [" ", "Enter"].includes(e.key)
    )
      return;
    if (
      e.key === "Escape" &&
      this.snapshot?.tool !== "pointer" &&
      this.snapshot
    ) {
      this.stroke = false;
      this.go("tool", undefined, undefined, "pointer");
      e.preventDefault();
      return;
    }
    if ($("overview").hidden && !this.jump && this.controls.key(e)) {
      e.preventDefault();
      return;
    }
    if (
      e.repeat ||
      e.isComposing ||
      e.target instanceof HTMLInputElement ||
      e.target instanceof HTMLSelectElement ||
      e.ctrlKey ||
      e.metaKey ||
      e.altKey
    )
      return;
    const k = e.key.toLowerCase();
    if (k === "f" && this.toggleFullscreen && !e.shiftKey) {
      e.preventDefault();
      this.toggleFullscreen();
      return;
    }
    if (k === "v" && $("overview").hidden) {
      const a = this.movie.choose(null, e.shiftKey);
      if (a) {
        e.preventDefault();
        this.dispatch({ ...a, inputId: uid() });
      }
      return;
    }
    if (
      /^[0-9]$/.test(k) ||
      (this.multi && k === "." && this.jump && !this.jump.includes("."))
    ) {
      this.jump = (this.jump + k).slice(0, 11);
      this.tip(this.jump);
      return;
    }
    if (k === "backspace" && this.jump) {
      this.jump = this.jump.slice(0, -1);
      this.tip(this.jump);
      e.preventDefault();
      return;
    }
    if (k === "escape" && this.jump) {
      this.jump = "";
      $("tip").hidden = true;
      return;
    }
    if (k === "enter" && this.jump) {
      this.locate(this.jump);
      this.jump = "";
      e.preventDefault();
      return;
    }
    this.jump = "";
    if (k === "escape" && !$("overview").hidden) {
      this.grid();
      return;
    }
    const cmd: Obj = {
      arrowright: "next",
      pagedown: "next",
      " ": "next",
      arrowleft: "prev",
      pageup: "prev",
      g: "grid",
      m: "spaceMap",
      r: "reset",
      b: "black",
      w: "white",
      l: "laser",
      p: "pen",
      h: "highlighter",
      e: e.shiftKey ? "eraser" : "clear",
      n: "notes",
      escape: "exit",
      s: "speaker",
      a: this.timed && !this.snapshot?.rehearsing ? "auto" : undefined,
    };
    if (cmd[k]) {
      e.preventDefault();
      this.command(cmd[k]);
    }
  }
  private changeView(
    type: "zoom" | "fan",
    delta: number,
    point: number[],
    e?: MouseEvent,
  ) {
    if (this.controls.wheel(type, delta, point, e) || type === "fan") return;
    const v = this.snapshot?.view;
    if (v) {
      const to = zoomAt(v, Math.exp(-delta * 0.002), point);
      this.go("zoom", to.zoom, to.center);
    }
  }
  private wakeTools() {
    const app = $("app");
    app.classList.add("tools-awake");
    clearTimeout(this.toolsTimer);
    this.toolsTimer = window.setTimeout(() => {
      if (document.querySelector(".playback-menu")) {
        this.wakeTools();
        return;
      }
      app.classList.remove("tools-awake");
    }, 2200);
  }
  private navigation() {
    const t = this.t,
      bar = make("nav", this.presenter ? $("tools") : $("app"), "stage-nav");
    bar.setAttribute("aria-label", t("wheelSettings"));
    const btn = (key: string, icon: string, fn: () => void) => {
      const b = make("button", bar) as HTMLButtonElement;
      b.type = "button";
      b.dataset.playbackCommand = key;
      b.title = t(key);
      b.setAttribute("aria-label", t(key));
      b.textContent = icon;
      b.onclick = () => {
        fn();
        b.blur();
      };
      return b;
    };
    if (!this.presenter) btn("prev", "‹", () => this.command("prev"));
    btn("zoomOut", "−", () => this.changeView("zoom", 92, [0.5, 0.5]));
    btn("zoomIn", "+", () => this.changeView("zoom", -92, [0.5, 0.5]));
    if (!this.presenter) btn("reset", "↺", () => this.command("reset"));
    if (this.toggleFullscreen) {
      const button = btn("fullscreen", "", this.toggleFullscreen);
      button.setAttribute("aria-keyshortcuts", "F");
      const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
      svg.setAttribute("viewBox", "0 0 24 24");
      svg.setAttribute("width", "20");
      svg.setAttribute("height", "20");
      svg.setAttribute("aria-hidden", "true");
      const path = document.createElementNS(svg.namespaceURI, "path");
      path.setAttribute("stroke", "currentColor");
      path.setAttribute("fill", "none");
      path.setAttribute("stroke-width", "2");
      path.setAttribute("stroke-linecap", "round");
      path.setAttribute("stroke-linejoin", "round");
      svg.append(path);
      button.append(svg);
      const update = () => {
        const full = !!document.fullscreenElement;
        const label = t(full ? "exitFullscreen" : "enterFullscreen");
        button.title = label + " (F)";
        button.setAttribute("aria-label", label);
        path.setAttribute(
          "d",
          full
            ? "M8 3v5H3m13-5v5h5M3 16h5v5m13-5h-5v5"
            : "M8 3H3v5m13-5h5v5M3 16v5h5m13-5v5h-5",
        );
      };
      update();
      document.addEventListener("fullscreenchange", update);
    }
    if (this.deck.plan.stops?.length)
      btn("spaceMap", this.presenter ? t("spaceMap") + "  M" : "⌖", () =>
        this.command("spaceMap"),
      );
    const more = btn("wheelSettings", "⋯", () => dlg.showModal());
    more.title = t("wheelHint");
    if (!this.presenter) btn("next", "›", () => this.command("next"));
    const dlg = make("dialog", $("app"), "wheel-settings") as HTMLDialogElement;
    dlg.setAttribute("aria-label", t("wheelSettings"));
    make("strong", dlg).textContent = t("wheelSettings");
    make("p", dlg).textContent = t("wheelHint");
    for (const key of ["wheelZoom", "reverseWheel"]) {
      const label = make("label", dlg);
      const input = make("input", label) as HTMLInputElement;
      input.type = "checkbox";
      input.dataset.setting = key;
      input.checked = !!this.prefs[key];
      input.onchange = () => {
        this.prefs[key] = input.checked;
      };
      label.append(t(key));
    }
    const label = make("label", dlg);
    label.textContent = t("graphicsBackend");
    const diagnostic = make("p", dlg);
    const status = () => {
      const backends = new Set(
        [
          ...this.current.canvas.querySelectorAll<HTMLElement>(
            "[data-backend]",
          ),
        ].map((el) =>
          [el.dataset.denseBackend, el.dataset.backend, el.dataset.fallback]
            .filter(Boolean)
            .join(" · "),
        ),
      );
      diagnostic.textContent =
        t("actualBackend") + "  " + ([...backends].join(" + ") || "SVG");
    };
    const backend = dialogPicker(label, t("graphicsBackend"), (id) => {
      this.prefs.backend = id;
      preferBackend(id);
      this.last = "";
      this.paint();
      status();
    });
    backend.button.dataset.setting = "backend";
    backend.update(
      this.prefs.backend || "autoGPU",
      modes.map((id) => ({ id, label: t(id) })),
    );
    more.onclick = () => {
      status();
      dlg.showModal();
    };
    const close = make("button", dlg) as HTMLButtonElement;
    close.textContent = t("close");
    close.onclick = () => dlg.close();
    if (!this.presenter) {
      const live = this.controls.bar;
      for (const tools of [live, bar]) {
        // Keep the hit targets stable while hovering, dragging or using a picker.
        tools.addEventListener("pointerenter", (e) => {
          if (e.pointerType !== "touch") clearTimeout(this.toolsTimer);
        });
        tools.addEventListener("pointerleave", () => this.wakeTools());
        tools.addEventListener("lostpointercapture", () => this.wakeTools());
      }
      window.addEventListener("pointermove", (e) => {
        if (e.buttons || e.pointerType === "touch" || this.stroke) return;
        if (
          e.target instanceof Element &&
          e.target.closest(".live-controls,.stage-nav,.playback-menu")
        )
          return;
        if (e.clientY >= window.innerHeight - 64) this.wakeTools();
      });
      // The first tap on the lower edge reveals the tools without also
      // advancing the slide. Leave ink gestures and existing controls alone.
      $("screen").addEventListener(
        "pointerdown",
        (e) => {
          if (
            this.reading ||
            e.pointerType !== "touch" ||
            !e.isPrimary ||
            this.snapshot?.tool !== "pointer" ||
            e.clientY < window.innerHeight - 48 ||
            $("app").classList.contains("tools-awake")
          )
            return;
          e.stopPropagation();
          e.preventDefault();
          this.wakeTools();
        },
        true,
      );
    }
  }
  private pointing() {
    const f = this.current.frame;
    const point = (e: MouseEvent) => {
      const b = f.getBoundingClientRect(),
        x = (e.clientX - b.left) / b.width,
        y = (e.clientY - b.top) / b.height;
      if (x >= 0 && x <= 1 && y >= 0 && y <= 1) return [x, y];
    };
    let previous: number[] | undefined;
    // Test the swept eraser against the ink in frame coordinates, not the zoomed scene.
    const erase = (xy: number[]) => {
      const { width: w, height: h } = f.getBoundingClientRect();
      const px = (v: number[]) => [v[0] * w, v[1] * h];
      const start = px(previous ?? xy),
        end = px(xy);
      previous = xy;
      for (const stroke of this.snapshot!.strokes) {
        const radius =
          9 + ((stroke.tool === "pen" ? 2 : 10) * w) / this.deck.width;
        let a = px(stroke.points[0]);
        for (const pt of stroke.points) {
          const b = px(pt);
          if (intersectsInk(start, end, a, b, radius)) {
            this.dispatch({
              type: "erase",
              strokeId: stroke.id,
              inputId: uid(),
            });
            break;
          }
          a = b;
        }
      }
    };
    f.onpointerdown = (e) => {
      const xy = point(e);
      if (!xy || !this.snapshot || e.button !== 0) return;
      f.setPointerCapture(e.pointerId);
      this.ctrlLaser = e.ctrlKey;
      if (this.ctrlLaser || this.snapshot.tool === "laser")
        this.go("laser", undefined, xy);
      else if (this.snapshot.tool !== "pointer") {
        this.stroke = true;
        if (this.snapshot.tool === "eraser") {
          previous = undefined;
          erase(xy);
        } else this.go("stroke", undefined, xy);
      } else {
        const a = this.movie.choose(e.target);
        if (a) this.dispatch({ ...a, inputId: uid() });
        else if (!this.controls.start(e)) this.go("next");
      }
    };
    f.onpointermove = (e) => {
      if (document.querySelector(".playback-menu")) return;
      const xy = point(e);
      if (!xy) return;
      if (this.ctrlLaser || this.snapshot?.tool === "laser")
        this.go("laser", undefined, xy);
      else if (this.stroke && this.snapshot?.tool === "eraser") erase(xy);
      else if (this.stroke) this.go("point", undefined, xy);
      else if (this.snapshot?.tool === "pointer") this.controls.move(e, xy);
    };
    f.onpointerup = f.onpointercancel = (e: PointerEvent) => {
      if (
        previous &&
        this.stroke &&
        this.snapshot?.tool === "eraser" &&
        e.type === "pointerup"
      ) {
        const xy = point(e);
        if (xy) erase(xy);
      }
      previous = undefined;
      if (this.controls.end(e) === "next") this.go("next");
      if (this.ctrlLaser) this.go("off");
      this.ctrlLaser = this.stroke = false;
    };
    f.onpointerleave = () => {
      if (this.snapshot?.laser.active) this.go("off");
    };
    const gate = new WheelGate();
    f.addEventListener(
      "wheel",
      (e) => {
        if (this.reading || !ownsWheel(e, f)) return;
        const xy = point(e),
          s = this.snapshot;
        if (!xy || !s) return;
        e.preventDefault();
        e.stopPropagation();
        if (
          this.stroke ||
          this.ctrlLaser ||
          e.buttons ||
          this.controls.dragging ||
          s.blackout !== "none" ||
          !$("overview").hidden ||
          document.querySelector("dialog[open]")
        ) {
          gate.reset();
          return;
        }
        const intent = gate.read(e, {
          ...this.prefs,
          spread: this.controls.expanding,
          pageHeight: f.getBoundingClientRect().height,
        });
        if (!intent) return;
        if (intent.type === "prev" || intent.type === "next")
          this.command(intent.type);
        else if (intent.type === "zoom" || intent.type === "fan") {
          if (this.presenter && intent.type === "zoom")
            this.tip(this.t("wheelAudience"), 1050);
          this.changeView(intent.type, intent.delta, xy, e);
        }
      },
      { passive: false },
    );
  }
}

function intersectsInk(
  a: number[],
  b: number[],
  c: number[],
  d: number[],
  r: number,
) {
  const near = (p: number[], q: number[], x: number[]) => {
    const dx = q[0] - p[0],
      dy = q[1] - p[1];
    const u = Math.max(
      0,
      Math.min(
        1,
        ((x[0] - p[0]) * dx + (x[1] - p[1]) * dy) / (dx * dx + dy * dy || 1),
      ),
    );
    return (p[0] + u * dx - x[0]) ** 2 + (p[1] + u * dy - x[1]) ** 2 <= r * r;
  };
  const side = (p: number[], q: number[], x: number[]) =>
    (q[0] - p[0]) * (x[1] - p[1]) - (q[1] - p[1]) * (x[0] - p[0]);
  return (
    (side(a, b, c) * side(a, b, d) < 0 && side(c, d, a) * side(c, d, b) < 0) ||
    near(a, b, c) ||
    near(a, b, d) ||
    near(c, d, a) ||
    near(c, d, b)
  );
}

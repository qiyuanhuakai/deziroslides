import { Deck, Obj } from "../engine/plan";
import { Scene } from "../engine/scene";
import { rich } from "../engine/content";
import { translate } from "../i18n";
import { Action, State, sampleTime, uid } from "./protocol";
import { Movie } from "./movie";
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
  svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  resize: ResizeObserver;
  constructor(
    readonly host: HTMLElement,
    readonly deck: Deck,
  ) {
    this.frame = make("div", host, "frame");
    this.canvas = make("div", this.frame, "view");
    this.scene = new Scene(deck, this.canvas);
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
        v.zoom === 1 ? "transform 200ms ease-out" : "none";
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
      const prev = this.frame.querySelector<HTMLElement>(".live");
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
    const last = s.strokes.at(-1),
      token = (last?.id ?? "") + ":" + (last?.points.length ?? 0);
    if (this.last === token) return;
    if (!last && this.svg.childElementCount) {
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
        st.points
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
  "clear",
  "black",
  "white",
  "grid",
  "reset",
];
export class Show {
  private movie: Movie;
  current: Surface;
  next?: Surface;
  snapshot?: State;
  offset = 0;
  private index = 0;
  private dest = -1;
  private last = "";
  private font = 19;
  private tipTimer = 0;
  private views: Surface[] = [];
  private jump = "";
  private t;
  private stepMap = new Map<string, number>();
  private stroke = false;
  private ctrlLaser = false;
  constructor(
    readonly deck: Deck,
    readonly prefs: Obj,
    readonly presenter: boolean,
    readonly dispatch: (a: Action) => void,
  ) {
    this.t = translate(prefs.language);
    deck.plan.document.steps.forEach((step, i) =>
      this.stepMap.set(step.id, i + 1),
    );
    const t = this.t;
    $("app").innerHTML = presenter
      ? `<main id="console">
  <div class="header"><strong id="heading"></strong><div class="line"><span class="time" id="clock"></span><span class="time" id="duration"></span>
  <button data-cmd="up"></button><input id="remaining" min="1" max="1440" type="number" value="10"><button data-cmd="down"></button>
  <button id="toggle" data-cmd="timer"></button><button data-cmd="restart"></button></div></div>
  <div class="body"><section class="left"><div class="viewport" id="main"></div><div class="tools" id="tools"></div></section>
  <section class="right"><div class="viewport" id="next"></div><div class="line"><strong id="notesTitle"></strong><div class="btns"><button data-cmd="smaller">A−</button><button data-cmd="larger">A+</button></div></div><article class="notes" id="notes"></article></section></div>
  <div id="steps" class="strip"></div><div class="bottom line"><button data-cmd="prev"></button><span id="counter"></span><button data-cmd="exit"></button><button class="primary" data-cmd="next"></button></div></main>`
      : `<div id="screen" class="viewport"></div><article id="floating" class="notes" hidden></article><div id="mask" hidden></div>`;
    $("app").insertAdjacentHTML(
      "beforeend",
      '<div id="overview" hidden></div><div id="tip" class="tip" hidden></div>',
    );
    this.current = new Surface($(presenter ? "main" : "screen"), deck);
    this.movie = new Movie(
      this.current.frame,
      deck.plan.document.meta["x-assets"] ?? {},
      presenter,
      (key) => this.tip(t(key)),
      t("movieHelp"),
    );
    if (presenter) {
      for (const k of toolbar.slice(2)) {
        const b = make("button", $("tools"));
        b.dataset.cmd = k;
      }
      $("notesTitle").textContent = t("notes");
      for (let i = 0; i < deck.states.length; i++) {
        const b = make("button", $("steps"));
        b.dataset.step = String(i);
        b.textContent = this.multi
          ? this.title(i)
          : i
            ? i + "  " + this.title(i)
            : t("base");
        b.onclick = () => this.go("jump", i);
      }
    }
    for (const b of document.querySelectorAll<HTMLElement>("[data-cmd]")) {
      const k = b.dataset.cmd!;
      if (!b.textContent) b.textContent = t(k === "restart" ? "reset" : k);
      b.onclick = () => this.command(k);
    }
    window.addEventListener("keydown", (e) => this.key(e));
    this.pointing();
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
    this.index = s.stepId === null ? 0 : this.stepMap.get(s.stepId)!;
    const dest =
      s.status === "playing" && s.direction === "reverse"
        ? this.index - 1
        : this.index;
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
    if (this.presenter)
      $("toggle").textContent = this.t(s.timer.running ? "pause" : "resume");
    if (dest !== this.dest) {
      this.dest = dest;
      const notes =
        this.deck.plan.document.steps[dest - 1]?.note ??
        (dest
          ? ""
          : (this.deck.plan.document.meta["x-baseNote"] ??
            (this.deck.plan.document.meta.title || this.title(1))));
      const el = $(this.presenter ? "notes" : "floating");
      el.innerHTML = rich(notes, true);
      el.scrollTop = 0;
      if (this.presenter) {
        const p = this.deck.plan.stops?.[dest];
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
        $("heading").textContent =
          (p?.section ? p.section + "   /   " : "") + this.title(dest);
        for (const b of document.querySelectorAll<HTMLElement>("[data-step]")) {
          const cur = b.dataset.step === String(dest);
          b.classList.toggle("on", cur);
          if (cur) b.scrollIntoView({ block: "nearest", inline: "nearest" });
        }
        this.next?.destroy();
        $("next").replaceChildren();
        if (dest < this.deck.plan.steps.length) {
          this.next = new Surface($("next"), this.deck);
          this.next.scene.show(dest + 1);
        } else $("next").textContent = this.t("end");
      }
    }
    this.paint();
    this.movie.apply(s, this.offset);
  }
  private paint() {
    const s = this.snapshot;
    if (!s) return;
    const { positionMs, valueMs } = sampleTime(
      s,
      performance.now() + this.offset,
    );
    const key = this.index + "/" + s.status + "/" + Math.floor(positionMs);
    if (this.last !== key) {
      this.current.scene.show(
        this.index,
        s.status === "playing" ? positionMs : undefined,
      );
      // Expose the last frame actually drawn to desktop and browser UI tests.
      this.current.frame.dataset.stepIndex = String(this.index);
      this.current.frame.dataset.positionMs = String(positionMs);
      this.current.frame.dataset.playback = s.status;
      this.last = key;
    }
    if (this.presenter) {
      const time = fmt(valueMs);
      if ($("duration").textContent !== time) {
        $("duration").textContent = time;
        $("clock").textContent = new Date().toLocaleTimeString();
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
    for (let i = 0; i < this.deck.states.length; i++) {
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
      const surface = new Surface(thumb, this.deck);
      surface.scene.show(i);
      this.views.push(surface);
      b.append(this.multi ? this.title(i) : i + "  " + this.title(i));
      b.onclick = () => {
        this.go("jump", i);
        this.grid();
      };
    }
  }
  command(k: string) {
    if (k === "grid") {
      this.grid();
      return;
    }
    if (k === "notes" && !this.presenter) {
      $("floating").hidden = !$("floating").hidden;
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
    if (["pen", "highlighter", "laser"].includes(k)) {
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
  private key(e: KeyboardEvent) {
    if (
      e.repeat ||
      e.isComposing ||
      e.target instanceof HTMLInputElement ||
      e.ctrlKey ||
      e.metaKey ||
      e.altKey
    )
      return;
    const k = e.key.toLowerCase();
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
      const [page, step = 0] = this.jump.split(".").map(Number);
      const idx = this.multi
        ? this.deck.plan.stops!.findIndex(
            (p) => p.number === page && p.stepIndex === step,
          )
        : page;
      if (idx < 0 || idx >= this.deck.states.length)
        this.tip(this.t("offRoute"));
      else {
        this.go("jump", idx);
        $("tip").hidden = true;
        if (!$("overview").hidden) this.grid();
      }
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
      r: "reset",
      b: "black",
      w: "white",
      l: "laser",
      p: "pen",
      h: "highlighter",
      e: "clear",
      n: "notes",
      escape: "exit",
      s: "speaker",
    };
    if (cmd[k]) {
      e.preventDefault();
      this.command(cmd[k]);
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
    f.onpointerdown = (e) => {
      const xy = point(e);
      if (!xy || !this.snapshot || e.button !== 0) return;
      f.setPointerCapture(e.pointerId);
      this.ctrlLaser = e.ctrlKey;
      if (this.ctrlLaser || this.snapshot.tool === "laser")
        this.go("laser", undefined, xy);
      else if (this.snapshot.tool !== "pointer") {
        this.stroke = true;
        this.go("stroke", undefined, xy);
      } else {
        const a = this.movie.choose(e.target);
        if (a) this.dispatch({ ...a, inputId: uid() });
        else this.go("next");
      }
    };
    f.onpointermove = (e) => {
      const xy = point(e);
      if (!xy) return;
      if (this.ctrlLaser || this.snapshot?.tool === "laser")
        this.go("laser", undefined, xy);
      else if (this.stroke) this.go("point", undefined, xy);
    };
    f.onpointerup = f.onpointercancel = () => {
      if (this.ctrlLaser) this.go("off");
      this.ctrlLaser = this.stroke = false;
    };
    f.onpointerleave = () => {
      if (this.snapshot?.laser.active) this.go("off");
    };
    f.onwheel = (e) => {
      const xy = point(e),
        v = this.snapshot?.view;
      if (!xy || !v) return;
      e.preventDefault();
      const z = Math.min(8, Math.max(1, v.zoom * Math.exp(-e.deltaY * 0.002)));
      this.go(
        "zoom",
        z,
        xy.map((n, i) =>
          Math.max(
            0,
            Math.min(1, v.center[i] + (n - 0.5) * (1 / v.zoom - 1 / z)),
          ),
        ),
      );
    };
  }
}

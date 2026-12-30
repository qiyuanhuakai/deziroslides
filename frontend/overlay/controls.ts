import { openMenu, type Item } from "./menu";
import { sceneDef, type Exploration } from "../engine/browser";
import { type Obj, type Plan } from "../engine/plan";
import { type Display, type Painted } from "../engine/display";
import {
  atStageTime,
  duration,
  localPlan,
  rows,
  stages,
} from "../engine/browser";
import type { Mode } from "../engine/plan";
import { clamp } from "../engine/motion/types";
import { type State, uid } from "./protocol";
type Hit = { viewId?: string; elementId?: string };
type Handle = { spec: Obj; start: number; distance: number };
type Drag = Hit & {
  handle?: Handle;
  pointer: number;
  x: number;
  y: number;
  pose: Obj;
  fan: number;
  moved: boolean;
  gesture: string;
  shift: boolean;
};
export const exploration = (s?: State) => s?.explore as Exploration | undefined;

const icons = new Map([
  ["liveReset", "M3 11a9 9 0 1 1 2.2 7M3 5v6h6"],
  ["cameraLink", "M3 6h11v12H3zM14 10l7-4v12l-7-4"],
  ["sync.stage", "M3 18h5v-6h6V6h7M16 3l5 3-5 3"],
  ["sync.time", "M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M12 7v5l3 2"],
  ["sync.highlight", "M4 16 16 4l4 4L8 20H4zM12 8l4 4M12 20h8"],
  ["liveUndo", "M9 4 3 10l6 6M3 10h11a7 7 0 0 1 7 7v2"],
  [
    "lockTrack",
    "M6 10h12q2 0 2 2v7q0 2-2 2H6q-2 0-2-2v-7q0-2 2-2M7 10V7a5 5 0 0 1 10 0M12 14v3",
  ],
  [
    "unlockTrack",
    "M6 10h12q2 0 2 2v7q0 2-2 2H6q-2 0-2-2v-7q0-2 2-2M7 10V7a5 5 0 0 1 9.5-2M12 14v3",
  ],
]);
export class Controls {
  readonly bar = document.createElement("nav");
  private current?: Exploration;
  private widgets: Array<(x: Exploration) => void> = [];
  private controlsKey = "";
  private gesture?: Drag;
  private hover = "";
  private spread = false;
  private selectedView = "";
  private slider?: HTMLInputElement;
  private phase?: (value: string) => void;
  private stepLabel?: HTMLSpanElement;
  private closePicker?: () => void;
  private pending?: State;
  private progressKey = "";
  private wheelTime = 0;
  private wheelKey = "";
  private wheelValue = 0;
  private wheelChannel = "";
  get dragging() {
    return !!this.gesture;
  }
  get expanding() {
    return this.spread;
  }
  private fanSlider?: HTMLInputElement;
  private oldIssues = "";
  private viewMode?: Mode;
  constructor(
    readonly plan: Plan,
    private display: Display,
    readonly presenter: boolean,
    readonly t: (key: string) => string,
    readonly send: (event: Obj) => void,
    readonly tip: (message: string) => void,
  ) {
    this.bar.className = "live-controls";
    this.bar.hidden = true;
    this.bar.setAttribute("aria-label", t("slideExplore"));
    const parent = document.querySelector(presenter ? ".left" : "#app")!;
    if (presenter)
      parent.insertBefore(this.bar, document.getElementById("tools"));
    else parent.append(this.bar);
  }
  private get scene() {
    return sceneDef(this.plan, this.current?.local.sceneId ?? "");
  }
  private get spatial() {
    return !!(
      this.scene.planes?.length ||
      this.scene.spatial ||
      rows(this.scene).length
    );
  }
  private button(
    label: string,
    fn: (event: MouseEvent) => void,
    hot = false,
    text = this.t(label),
  ) {
    const el = document.createElement("button");
    el.type = "button";
    el.title = this.t(label);
    const path = icons.get(label);
    if (path) {
      const link = label === "cameraLink" || label.startsWith("sync.");
      el.className = link ? "live-link" : "live-icon";
      el.setAttribute("aria-label", el.title);
      if (label === "liveReset") el.title += " (R)";
      if (label === "liveUndo") el.title += " (Ctrl+Z)";
      if (label === "lockTrack" || label === "unlockTrack") el.title += " (T)";
      el.innerHTML = `<svg aria-hidden="true" width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${path}"/></svg>`;
      if (link) {
        const caption = document.createElement("span");
        caption.textContent = text;
        el.append(caption);
      }
    } else el.textContent = text;
    el.dataset.live = label;
    el.classList.toggle("on", hot);
    if (
      label === "cameraLink" ||
      label.startsWith("sync.") ||
      label === "fanTool" ||
      label === "layers"
    )
      el.setAttribute("aria-pressed", String(hot));
    el.onclick = (event) => {
      fn(event);
      el.blur();
    };
    this.bar.append(el);
    return el;
  }
  private field(
    label: string,
    choices: Obj[],
    value: string,
    change: (id: string) => void,
  ) {
    const el = document.createElement("button");
    const title = this.t(label);
    el.type = "button";
    el.dataset.live = label;
    el.className = "live-picker";
    el.setAttribute("aria-haspopup", "menu");
    el.setAttribute("aria-expanded", "false");
    const caption = document.createElement("span");
    el.append(caption);
    const set = (id: string) => {
      if (el.value === id && caption.textContent) return;
      el.value = id;
      caption.textContent =
        choices.find((c) => c.id === id)?.title || id || title;
      el.title = title + " · " + caption.textContent;
      el.setAttribute("aria-label", el.title);
    };
    set(value);
    el.onclick = (event) => {
      if (el.getAttribute("aria-expanded") === "true") {
        this.closePicker?.();
        return;
      }
      el.setAttribute("aria-expanded", "true");
      const items = choices.map(({ id, title }) => ({
        id,
        label: title || id,
        checked: id === el.value,
        run: () => {
          if (el.value !== id) change(id);
        },
      }));
      this.closePicker = openMenu(event, items, title, document.body, {
        anchor: el,
        kind: "picker",
        onClose: () => {
          el.setAttribute("aria-expanded", "false");
          this.closePicker = undefined;
          const pending = this.pending;
          this.pending = undefined;
          if (pending) {
            const focused = document.activeElement === el;
            this.update(pending);
            if (focused && !el.isConnected)
              this.bar
                .querySelector<HTMLButtonElement>(`[data-live="${label}"]`)
                ?.focus({ preventScroll: true });
          }
        },
      });
    };
    el.onkeydown = (e) => {
      if (e.key === "ArrowDown" || e.key === "ArrowUp") {
        e.preventDefault();
        e.stopPropagation();
        el.click();
      }
    };
    this.bar.append(el);
    return set;
  }
  private text(value: string) {
    const el = document.createElement("span");
    el.textContent = value;
    this.bar.append(el);
    return el;
  }
  private toggleFan() {
    this.spread = !this.spread;
    const fan = this.bar.querySelector('[data-live="fanTool"]');
    fan?.classList.toggle("on", this.spread);
    fan?.setAttribute("aria-pressed", String(this.spread));
    if (this.fanSlider) this.fanSlider.hidden = !this.spread;
    this.tip(this.t(this.spread ? "expandHint" : "orbitHint"));
  }
  private firstOfPair = "";
  private pairHint = document.createElement("span");
  private markFirst(id = "") {
    this.firstOfPair = id;
    this.display.markPairStart(id);
    this.pairHint.remove();
    for (const button of this.bar.querySelectorAll<HTMLElement>(
      "[data-focus-view]",
    )) {
      const pressed = button.dataset.focusView === id;
      button.classList.toggle("on", pressed);
      button.setAttribute("aria-pressed", String(pressed));
    }
    if (!id) return;
    // Keep the instruction outside the projected content, even on narrow screens.
    this.pairHint.dataset.live = "secondOfPair";
    this.pairHint.setAttribute("role", "status");
    this.pairHint.textContent = this.t("secondOfPair");
    this.bar.prepend(this.pairHint);
    if (!this.pairHint.classList.contains("sr-hint")) this.bar.scrollLeft = 0;
  }
  private pickPane(id: string, pair: boolean, fromButton = false) {
    if (pair && (!this.firstOfPair || this.firstOfPair === id)) {
      // Numbered buttons already show selection. Keep the next target under the pointer.
      this.pairHint.classList.toggle("sr-hint", fromButton);
      this.markFirst(this.firstOfPair ? "" : id);
      return;
    }
    this.selectedView = id;
    if (pair) this.arrange("pair", [this.firstOfPair, id]);
    else this.arrange("single", [id]);
  }
  private arrange(mode: Mode, ids?: string[], linked?: boolean) {
    if (this.firstOfPair) this.markFirst();
    this.send({ type: "compare", mode, ids, linked });
  }
  get hasViews() {
    return !!this.current && rows(this.scene).length > 0;
  }
  get focusedStep() {
    const l = this.current?.local;
    const column = l?.mode === "single" ? l.columns[l.active[0]] : undefined;
    if (!column) return;
    const plan = localPlan(this.plan, column.sceneId);
    if (plan.steps.length)
      return {
        step: column.step,
        total: plan.steps.length,
        title: plan.document.steps[column.step - 1]?.title,
      };
  }
  onFocusedStep?: () => void;
  columnStep(delta: number) {
    const l = this.current?.local;
    if (l?.mode !== "single" || !l.active.length) return false;
    const viewId = l.active[0],
      column = l.columns[viewId];
    const step = column.step + delta;
    if (
      !l.soloClock &&
      (step < 0 || step > localPlan(this.plan, column.sceneId).steps.length)
    )
      return false;
    this.send({ type: "columnStep", viewId, step, play: true });
    return true;
  }
  private group(selector: string) {
    const items = this.bar.querySelectorAll(selector);
    if (!items.length) return;
    const group = document.createElement("div");
    group.className = "control-cluster";
    items[0].before(group);
    group.append(...items);
  }
  private comparison(x: Exploration) {
    const l = x.local,
      views = rows(this.scene);
    const name = (v: Obj) =>
      v.title || sceneDef(this.plan, v.sceneId).title || v.id;
    const options = views.map((v) => ({ id: v.id, title: name(v) }));
    this.field(
      "compareViews",
      (
        [
          "single",
          "pair",
          "four",
          "overview",
          "focus",
          "summary",
          "row",
        ] as Mode[]
      )
        .filter((k) => k !== "four" || views.length > 2)
        .map((id) => ({ id, title: this.t("compare_" + id) })),
      l.mode,
      (mode) =>
        this.arrange(mode as Mode, [
          this.selectedView || l.active[0],
          ...l.active,
        ]),
    );
    if (l.beforeSolo && l.mode !== "single")
      this.button(
        "backToCompare",
        () => this.send({ type: "compare", returnToGroup: true }),
        false,
        "↶",
      );
    if (["single", "pair"].includes(l.mode)) {
      for (const [i, id] of l.active.entries()) {
        this.field("viewLabel" + (i + 1), options, id, (a) => {
          const next = l.active.slice(),
            index = next.indexOf(a);
          if (index !== -1) next[index] = id;
          next[i] = a;
          this.selectedView = a;
          this.arrange(l.mode, next);
        });
      }
    } else {
      for (const [i, v] of views.entries()) {
        const btn = this.button(
          "compare_single",
          (event) => this.pickPane(v.id, event.shiftKey, true),
          false,
          String(i + 1),
        );
        btn.dataset.focusView = v.id;
        btn.title =
          this.t("compare_single") +
          " · " +
          name(v) +
          " · " +
          this.t("pairHint");
        btn.setAttribute("aria-label", btn.title);
        btn.setAttribute("aria-pressed", "false");
      }
    }
    if (l.mode === "single") {
      const col = l.columns[l.active[0]];
      if (l.beforeSolo)
        this.button(
          "backToCompare",
          () => this.send({ type: "compare", returnToGroup: true }),
          false,
          "↶  " + this.t("backToCompare"),
        );
      const n = localPlan(this.plan, col.sceneId).steps.length;
      this.button("previous", () => this.columnStep(-1), false, "‹").disabled =
        !col.step;
      this.stepLabel = this.text(
        this.t("stepView") + " " + col.step + " / " + n,
      );
      this.button("next", () => this.columnStep(1), false, "›").disabled =
        col.step >= n && !l.soloClock;
    } else
      this.button(
        "cameraLink",
        () => this.send({ type: "compare", linked: !l.linked }),
        l.linked,
      );
    if (l.mode !== "single" && l.sync)
      for (const key of ["stage", "time", "highlight"] as const)
        this.button(
          "sync." + key,
          () => this.send({ type: "sync", key, value: !l.sync![key] }),
          l.sync[key],
        );
    this.group("[data-focus-view]");
    this.group('[data-live="cameraLink"],[data-live^="sync."]');
    // A focused view may have a different number and order of steps than
    // the board. Its menu and scrubber must not seek the suspended board.
    const solo = l.mode === "single" ? l.columns[l.active[0]] : undefined;
    const list = solo
      ? [
          { id: "0", title: this.t("base") },
          ...localPlan(this.plan, solo.sceneId).document.steps.map((s, i) => ({
            id: String(i + 1),
            title: s.title || this.t("step") + " " + (i + 1),
          })),
        ]
      : stages(this.scene);
    const seek = (id: string, progress?: number) => {
      const gesture = this.progressKey;
      if (solo) {
        const step = Number(id);
        this.send({
          type: "columnStep",
          viewId: l.active[0],
          step,
          progress,
          gesture,
          play:
            progress === undefined &&
            Math.abs(
              step -
                (this.current?.local.columns[l.active[0]]?.step ?? solo.step),
            ) === 1,
        });
      } else
        this.send({
          type: "setStage",
          stageId: id,
          progress: progress ?? 1,
          gesture,
        });
    };
    if (list.length) {
      this.phase = this.field(
        "phaseLabel",
        list,
        solo ? String(solo.step) : l.stageId,
        seek,
      );
      if (list.length > 1) {
        const range = (this.slider = document.createElement("input"));
        range.type = "range";
        range.dataset.live = "phaseTrack";
        range.min = "0";
        range.max = String(1000 * (list.length - 1));
        range.step = "1";
        range.setAttribute("aria-label", this.t("phaseLabel"));
        range.onpointerdown = (e) => {
          if (e.button !== 0) return;
          this.progressKey = uid();
          range.setPointerCapture(e.pointerId);
        };
        range.oninput = () => {
          const q = Number(range.value) / 1000,
            i = Math.ceil(q);
          seek(list[i].id, i ? q - i + 1 : 1);
        };
        range.onlostpointercapture = () => {
          this.progressKey = "";
          const pending = this.pending;
          this.pending = undefined;
          if (pending) this.update(pending);
        };
        this.bar.append(range);
      }
    }
    this.button(
      l.tracking ? "unlockTrack" : "lockTrack",
      () => this.send({ type: "track", locked: !l.tracking }),
      l.tracking,
    ).disabled = !l.highlights.length && !l.tracking;
    if (l.highlights.length > 1)
      this.text(l.highlights.length + " " + this.t("linkCount"));
  }
  private controlFields(spec: Obj) {
    const vars = [
      ...(this.plan.document.meta["x-variables"] ?? []),
      ...(spec.variables ?? []),
    ];
    for (const widget of spec.controls as Obj[]) {
      const value = (x: Exploration) =>
        x.local.vars[widget.variableId] ?? x.shared[widget.variableId];
      const send = (v?: unknown, gesture?: string) =>
        this.send({ type: "widget", controlId: widget.id, value: v, gesture });
      if (widget.kind === "button" || widget.kind === "switch") {
        const button = this.button(
          "slideExplore",
          () =>
            send(widget.kind === "switch" ? !value(this.current!) : undefined),
          false,
          widget.label,
        );
        button.dataset.control = widget.id;
        button.title = widget.label;
        if (widget.kind === "switch") {
          button.setAttribute("role", "switch");
          this.widgets.push((x) => {
            button.classList.toggle("on", !!value(x));
            button.setAttribute("aria-checked", String(!!value(x)));
          });
        }
      } else if (widget.kind === "options") {
        this.text(widget.label);
        const options = widget.options?.length
          ? widget.options
          : (vars.find((q: Obj) => q.id === widget.variableId)?.options ?? []);
        for (const option of options) {
          const btn = this.button(
            "slideExplore",
            () => send(option),
            false,
            option,
          );
          btn.title = widget.label + " · " + option;
          btn.dataset.control = widget.id;
          this.widgets.push((x) => {
            btn.classList.toggle("on", value(x) === option);
            btn.setAttribute("aria-pressed", String(value(x) === option));
          });
        }
      } else {
        const label = document.createElement("label");
        label.className = "live-widget";
        label.append(document.createTextNode(widget.label));
        const range = document.createElement("input"),
          output = document.createElement("output");
        range.type = "range";
        range.dataset.control = widget.id;
        range.min = String(widget.min ?? 0);
        range.max = String(widget.max ?? 100);
        range.step = String(widget.step ?? 1);
        range.setAttribute("aria-label", widget.label);
        if (widget.kind === "handle") range.className = "widget-handle";
        let gesture = "";
        range.onpointerdown = () => {
          gesture = uid();
        };
        range.onkeydown = (e) => {
          if (e.key !== "Escape") e.stopPropagation();
        };
        range.oninput = () => {
          output.value = range.value;
          send(range.valueAsNumber, gesture);
        };
        range.onchange =
          range.onpointercancel =
          range.onblur =
            () => {
              gesture = "";
            };
        this.widgets.push((x) => {
          if (!gesture) {
            range.value = String(value(x));
            output.value = range.value;
          }
        });
        label.append(range, output);
        this.bar.append(label);
      }
    }
    this.button("semReset", () => this.send({ type: "resetControls" }));
  }
  update(s: State) {
    const x = exploration(s);
    if (!x) return;
    const l = x.local,
      prior = this.current;
    const moved = l.sceneId !== prior?.local.sceneId;
    // Let playback continue without replacing the trigger under an open menu.
    // A new scene or layout invalidates the available choices.
    if (this.closePicker || this.progressKey) {
      if (
        !moved &&
        s.blackout === "none" &&
        prior &&
        x.stack.length === prior.stack.length &&
        l.mode === prior.local.mode &&
        l.active.length === prior.local.active.length &&
        l.active.every((id, i) => id === prior.local.active[i])
      ) {
        this.pending = s;
        return;
      }
      this.pending = undefined;
      this.progressKey = "";
      this.closePicker?.();
    }
    if (
      this.firstOfPair &&
      (moved ||
        x.index !== prior?.index ||
        x.stack.length !== prior.stack.length ||
        l.step !== prior.local.step ||
        l.stageId !== prior.local.stageId ||
        l.mode !== prior.local.mode)
    )
      this.markFirst();
    if (moved) {
      this.selectedView = "";
      this.spread = false;
      this.viewMode = undefined;
      this.hover = "";
      this.gesture = undefined;
    }
    this.current = x;
    const spec = this.scene;
    const views = rows(spec);
    const custom = !!(
      x.stack.length ||
      views.length ||
      this.spatial ||
      spec.events?.length ||
      spec.controls?.length ||
      spec.layers?.length ||
      l.camera ||
      s.status === "paused"
    );
    this.bar.hidden = !custom;
    if (!this.presenter)
      document.getElementById("app")!.classList.toggle("has-controls", custom);
    if (x.problem && x.problem !== prior?.problem) this.tip(this.t(x.problem));
    if (
      l.unmatched &&
      (!prior?.local.unmatched || l.selected[0] !== prior.local.selected[0])
    )
      this.tip(this.t("noLink"));
    if (!custom) {
      this.controlsKey = "";
      return;
    }
    const key = JSON.stringify([
      l.sceneId,
      l.active,
      l.mode,
      !!l.beforeSolo,
      l.linked,
      l.sync,
      l.mode === "single" && l.columns[l.active[0]]?.step,
      l.layers,
      l.tracking,
      l.highlights.length,
      x.stack.length,
      spec.controls?.length ? false : !!x.undoDepth,
      s.status,
      s.direction,
    ]);
    if (key !== this.controlsKey) {
      this.controlsKey = key;
      this.slider = undefined;
      this.phase = undefined;
      this.stepLabel = undefined;
      this.bar.replaceChildren();
      if (x.stack.length) {
        this.button(
          "returnScene",
          () => this.send({ type: "return" }),
          false,
          "↶  " + this.t("returnScene"),
        );
        this.button("returnHome", () => this.send({ type: "home" }));
        if (spec.title) this.text(spec.title);
      }
      if (["playing", "paused"].includes(s.status))
        this.button(
          s.status === "paused" ? "resumeFrame" : "holdFrame",
          () => this.send({ type: "hold" }),
          s.status === "paused",
        );
      this.widgets = [];
      if (spec.controls?.length) this.controlFields(spec);
      if (views.length) this.comparison(x);
      if (spec.planes?.length > 1) {
        this.button("fanTool", () => this.toggleFan(), this.spread);
        const slider = (this.fanSlider = document.createElement("input"));
        slider.type = "range";
        slider.min = "-1024";
        slider.max = "1024";
        slider.step = "1";
        slider.setAttribute("aria-label", this.t("layerSpacing"));
        slider.hidden = !this.spread;
        let gesture = "";
        slider.onpointerdown = () => (gesture = uid());
        slider.oninput = () =>
          this.send({ type: "fan", spacing: Number(slider.value), gesture });
        slider.onchange = () => (gesture = "");
        this.bar.append(slider);
      }
      for (const layer of spec.layers ?? [])
        this.button(
          "layers",
          () => this.send({ type: "toggleLayer", layerId: layer.id }),
          l.layers[layer.id] !== false,
          layer.title || layer.id,
        ).dataset.layer = layer.id;
      if (this.spatial)
        this.button("liveReset", () => this.send({ type: "restore" }));
      this.button("liveUndo", () => this.send({ type: "undo" })).disabled =
        !x.undoDepth;
      if (this.firstOfPair) this.markFirst(this.firstOfPair);
    }
    for (const update of this.widgets) update(x);
    const undo = this.bar.querySelector<HTMLButtonElement>(
      '[data-live="liveUndo"]',
    );
    if (undo) undo.disabled = !x.undoDepth;
    if (this.fanSlider && document.activeElement !== this.fanSlider)
      this.fanSlider.value = String(l.fan ?? 0);
    this.phase?.(
      l.mode === "single" && l.active.length
        ? String(l.columns[l.active[0]].step)
        : l.stageId,
    );
    this.timeline(s.positionMs);
  }
  // A seek updates the journey cursor immediately. During uninterrupted
  // play the solver may cross recorded inputs before the next command.
  sampleVariables(variables?: Obj) {
    const x = this.current;
    if (!variables || !x || !this.widgets.length) return;
    if (
      !Object.keys(variables).some(
        (key) => variables[key] !== x.local.vars[key],
      )
    )
      return;
    this.current = { ...x, local: { ...x.local, vars: variables } };
    for (const update of this.widgets) update(this.current);
  }
  timeline(ms: number) {
    let l = this.current?.local;
    // A board stage can span several stops in a single column. Match the
    // rendered column, including its own time scale and step boundaries.
    if (
      this.current &&
      l?.mode === "single" &&
      l.followMs &&
      !this.progressKey
    ) {
      const id = l.active[0];
      const prev = l.columns[id]?.step;
      l = atStageTime(this.plan, this.scene, l, ms);
      const col = l.columns[id];
      if (col && col.step !== prev) {
        this.current = { ...this.current, local: l };
        this.phase?.(String(col.step));
        this.onFocusedStep?.();
        const count = localPlan(this.plan, col.sceneId).steps.length;
        if (this.stepLabel)
          this.stepLabel.textContent =
            this.t("stepView") + " " + col.step + " / " + count;
        const previous = this.bar.querySelector<HTMLButtonElement>(
          '[data-live="previous"]',
        );
        const next =
          this.bar.querySelector<HTMLButtonElement>('[data-live="next"]');
        if (previous) previous.disabled = !col.step;
        if (next) next.disabled = col.step >= count;
      }
    }
    if (l && this.slider && !this.progressKey) {
      const solo = l.mode === "single" ? l.columns[l.active[0]] : undefined;
      const index =
        solo?.step ?? stages(this.scene).findIndex((i) => i.id === l.stageId);
      const total = solo
        ? duration(localPlan(this.plan, solo.sceneId), solo.step)
        : l.followMs;
      const time = solo && !l.soloClock ? solo.ms : ms;
      const progress = total
        ? clamp(time / total, 0, 1)
        : solo
          ? 1
          : l.progress;
      this.slider.value = String(
        Math.round(Math.max(0, index - 1 + progress) * 1000),
      );
    }
  }
  issues() {
    const message = this.display.issues[0] ?? "";
    if (message && message !== this.oldIssues) {
      const [code, ...ids] = message.split(" ");
      this.tip(this.t(code) + " " + ids.join(" "));
    }
    this.oldIssues = message;
  }
  private hit(target: EventTarget | null): Hit {
    if (!(target instanceof Element)) return {};
    const node = target.closest<HTMLElement>(".atom");
    return {
      viewId: target.closest<HTMLElement>("[data-view]")?.dataset.view,
      elementId:
        node?.getAttribute("role") === "button" ||
        node?.hasAttribute("data-handle")
          ? node.dataset.id
          : undefined,
    };
  }
  private pane(id?: string): Painted | undefined {
    return (
      this.display.painted.find((item) => item.id === (id || "")) ??
      this.display.painted[0]
    );
  }
  private handle(hit: Hit): Handle | undefined {
    const pane = this.pane(hit.viewId),
      l = this.current?.local;
    if (!hit.elementId || !pane || !l) return;
    const spec: Obj | undefined = sceneDef(this.plan, pane.sid).controls?.find(
      (v: Obj) => v.kind === "handle" && v.elementId === hit.elementId,
    );
    if (!spec) return;
    const pose = hit.viewId ? l.columns[hit.viewId] : l;
    const scale =
      pane.scene.stage.getBoundingClientRect().width / pane.scene.deck.width;
    return {
      spec,
      start:
        pose?.vars[spec.variableId] ??
        this.current!.shared[spec.variableId] ??
        spec.min ??
        0,
      distance: Math.max(1, (spec.travel ?? 240) * scale),
    };
  }
  private canDrag(a: Hit) {
    const pane = this.pane(a.viewId);
    if (!pane) return false;
    return pane.events.some(
      (e: Obj) =>
        e.on.type === "drag" &&
        (!e.on.elementId || e.on.elementId === a.elementId),
    );
  }
  private sceneActivation(hit: Hit) {
    return (
      this.pane(hit.viewId)?.scene.stage.hasAttribute("data-activate") === true
    );
  }
  start(e: PointerEvent) {
    if (!this.current) return false;
    if (this.gesture && this.gesture.pointer !== e.pointerId) return true;
    const hit = this.hit(e.target);
    if (
      hit.viewId &&
      e.target instanceof Element &&
      e.target.closest(".compare-head")
    ) {
      this.pickPane(hit.viewId, e.shiftKey);
      return true;
    }
    if (
      !hit.elementId &&
      !this.spatial &&
      !this.canDrag(hit) &&
      !this.sceneActivation(hit)
    )
      return false;
    const l = this.current.local,
      scope = hit.viewId ? l.columns[hit.viewId] : l;
    const handle = this.handle(hit);
    if (handle && e.target instanceof Element) {
      e.target
        .closest<HTMLElement>("[data-handle]")
        ?.focus({ preventScroll: true });
    }
    this.gesture = {
      ...hit,
      handle,
      pointer: e.pointerId,
      x: e.clientX,
      y: e.clientY,
      moved: false,
      gesture: uid(),
      pose: this.pane(hit.viewId)?.state.camera ?? {},
      fan: scope.fan ?? 0,
      shift: e.shiftKey,
    };
    if (hit.viewId) this.selectedView = hit.viewId;
    return true;
  }
  move(e: PointerEvent, xy: number[]) {
    const g = this.gesture;
    if (!g) {
      if (e.buttons || !this.current) return;
      const hit = this.hit(e.target);
      const token = hit.viewId + "#" + hit.elementId;
      if (this.hover === token) return;
      this.hover = token;
      const pane = this.pane(hit.viewId);
      if (
        pane &&
        pane.events.some(
          (a: Obj) =>
            a.on.type === "hover" &&
            (!a.on.elementId || a.on.elementId === hit.elementId),
        )
      ) {
        this.send({ type: "hover", ...hit, x: xy[0], y: xy[1] });
      }
      return;
    }
    if (g.pointer !== e.pointerId) return;
    const dx = e.clientX - g.x,
      dy = e.clientY - g.y;
    if (!g.moved && Math.hypot(dx, dy) < 4) return;
    g.moved = true;
    const meta = { viewId: g.viewId, gesture: g.gesture };
    if (g.handle) {
      const { spec, start, distance } = g.handle;
      const min = spec.min ?? 0,
        max = spec.max ?? 100;
      const delta =
        spec.axis === "up"
          ? -dy
          : spec.axis === "down"
            ? dy
            : spec.axis === "left"
              ? -dx
              : dx;
      const value = clamp(start + (delta / distance) * (max - min), min, max);
      this.send({ type: "widget", ...meta, controlId: spec.id, value });
    } else if (this.canDrag(g))
      this.send({
        type: "drag",
        ...meta,
        elementId: g.elementId,
        dx,
        dy,
        x: xy[0],
        y: xy[1],
      });
    else if (this.spread)
      this.send({ type: "fan", ...meta, spacing: g.fan + dx - dy });
    else if (this.spatial) {
      const c = g.pose;
      const camera = g.shift
        ? { x: c.x - dx / c.zoom, y: c.y - dy / c.zoom }
        : { tiltX: c.tiltX - dy * 0.3, tiltY: c.tiltY + dx * 0.3 };
      this.send({ type: "camera", ...meta, camera });
    }
  }
  end(e: PointerEvent) {
    const g = this.gesture;
    if (g && g.pointer !== e.pointerId) return;
    this.gesture = undefined;
    if (!g || g.handle || e.type === "pointercancel" || g.moved) return;
    if (g.elementId || this.sceneActivation(g))
      this.send({ type: "activate", elementId: g.elementId, viewId: g.viewId });
    else if (g.viewId && this.current?.local.mode !== "single")
      this.arrange("single", [g.viewId]);
    else return "next";
  }
  wheel(type: "zoom" | "fan", delta: number, point: number[], e?: MouseEvent) {
    if (!this.current) return false;
    const l = this.current.local;
    const hit = e
      ? this.hit(e.target)
      : {
          viewId: l.active.includes(this.selectedView)
            ? this.selectedView
            : l.active[0],
        };
    if (!hit.viewId && l.active.length && e) {
      hit.viewId = this.display.painted.find((item) => {
        const cell = item.scene.stage
          .closest("[data-view]")
          ?.getBoundingClientRect();
        return (
          cell &&
          e.clientX >= cell.left &&
          e.clientX <= cell.right &&
          e.clientY >= cell.top &&
          e.clientY <= cell.bottom
        );
      })?.id;
      if (!hit.viewId) return true;
    }
    if (hit.viewId) this.selectedView = hit.viewId;
    const col = hit.viewId ? l.columns[hit.viewId] : l,
      now = performance.now();
    const channel = type + ":" + l.sceneId + ":" + (hit.viewId ?? "");
    if (
      !this.wheelKey ||
      now - this.wheelTime >= 180 ||
      channel !== this.wheelChannel
    ) {
      this.wheelKey = uid();
      this.wheelValue = col.fan ?? 0;
      this.wheelChannel = channel;
    }
    this.wheelTime = now;
    const meta = { viewId: hit.viewId, gesture: this.wheelKey };
    if (type === "fan") {
      if (!sceneDef(this.plan, col.sceneId).planes?.length) return true;
      this.wheelValue = clamp(this.wheelValue - delta * 0.35, -2048, 2048);
      this.send({ type: "fan", ...meta, spacing: this.wheelValue });
    } else {
      if (hit.viewId && e) {
        const b = this.pane(
          hit.viewId,
        )?.scene.stage.parentElement?.getBoundingClientRect();
        point =
          b?.width && b.height
            ? [
                clamp((e.clientX - b.left) / b.width, 0, 1),
                clamp((e.clientY - b.top) / b.height, 0, 1),
              ]
            : [0.5, 0.5];
      }
      this.send({
        type: "viewport",
        ...meta,
        factor: Math.exp(-delta * 0.002),
        point,
      });
    }
    return true;
  }
  private orbit(viewId: string | undefined, dx: number, dy: number) {
    const c = this.pane(viewId)?.state.camera;
    if (c)
      this.send({
        type: "camera",
        viewId,
        camera: { tiltX: c.tiltX + dy, tiltY: c.tiltY + dx },
      });
  }
  menuItems(e: MouseEvent, space: Item[], main: Item[]) {
    const x = this.current;
    if (!x) return;
    const t = this.t,
      l = x.local,
      views = rows(this.scene);
    const viewId =
      this.hit(e.target).viewId ||
      l.active.find((id) => id === this.selectedView) ||
      l.active[0];
    if (this.spatial) {
      for (const [name, arrow, dx, dy] of [
        ["Left", "←", -8, 0],
        ["Right", "→", 8, 0],
        ["Up", "↑", 0, 8],
        ["Down", "↓", 0, -8],
      ] as const) {
        const id = "menuOrbit" + name;
        space.push({
          id,
          label: t(id),
          hint: "Alt+" + arrow,
          run: () => this.orbit(viewId, dx, dy),
        });
      }
    }
    const scope = viewId ? l.columns[viewId] : l;
    if (scope && sceneDef(this.plan, scope.sceneId).planes?.length > 1) {
      if (!viewId)
        space.push({
          id: "fanTool",
          label: t("fanTool"),
          hint: "X",
          checked: this.spread,
          group: true,
          run: () => this.toggleFan(),
        });
      const spacing = scope.fan ?? 0;
      for (const [id, value] of [
        ["menuFanPlus", spacing + 48],
        ["menuFanMinus", spacing - 48],
      ] as const)
        space.push({
          id,
          label: t(id),
          hint: `Alt+${t("menuWheel")} ${id === "menuFanPlus" ? "↑" : "↓"}`,
          run: () =>
            this.send({
              type: "fan",
              viewId,
              spacing: clamp(value, -2048, 2048),
            }),
        });
      space.push({
        id: "menuFold",
        label: t("menuFold"),
        run: () => {
          if (this.spread) this.toggleFan();
          this.send({ type: "fan", viewId, spacing: 0 });
        },
      });
    }
    if (views.length) {
      const label = (v: Obj) =>
        v.title || sceneDef(this.plan, v.sceneId).title || v.id;
      const focus: Item[] = views.map((v, i) => ({
        id: "focus-" + v.id,
        label: label(v),
        hint: i < 4 ? "Alt+" + (i + 1) : "",
        run: () => this.pickPane(v.id, false),
      }));
      if (views.length > 1) {
        const first = views.map((v) => ({
          id: "first-" + v.id,
          label: label(v),
          children: views
            .filter((w) => w.id !== v.id)
            .map((w) => ({
              id: "second-" + w.id,
              label: label(w),
              run: () => this.arrange("pair", [v.id, w.id]),
            })),
        }));
        focus.push(
          {
            id: "compare_pair",
            label: t("compare_pair"),
            group: true,
            children: first,
          },
          {
            id: "compare_overview",
            label: t("compare_overview"),
            run: () =>
              this.arrange(
                "overview",
                views.map((v) => v.id),
              ),
          },
        );
      }
      main.push({ id: "menuFocus", label: t("menuFocus"), children: focus });
    }
    if (
      l.beforeSolo ||
      this.firstOfPair ||
      (l.mode === "single" && views.length > 1)
    ) {
      main.push({
        id: "backToCompare",
        label: t("backToCompare"),
        hint: "Esc",
        run: () => {
          if (this.firstOfPair) this.markFirst();
          else if (l.beforeSolo)
            this.send({ type: "compare", returnToGroup: true });
          else this.arrange(views.length > 2 ? "four" : "pair");
        },
      });
    }
    if (x.stack.length) {
      main.push(
        {
          id: "returnScene",
          label: t("returnScene"),
          hint: "Esc",
          run: () => this.send({ type: "return" }),
        },
        {
          id: "returnHome",
          label: t("returnHome"),
          hint: "Backspace",
          run: () => this.send({ type: "home" }),
        },
      );
    }
    if (l.highlights.length || l.tracking)
      main.push({
        id: "track",
        label: t(l.tracking ? "unlockTrack" : "lockTrack"),
        hint: "T",
        run: () => this.send({ type: "track", locked: !l.tracking }),
      });
    main.push({
      id: "liveUndo",
      label: t("liveUndo"),
      hint: "Ctrl+Z",
      disabled: !x.undoDepth,
      run: () => this.send({ type: "undo" }),
    });
  }
  key(e: KeyboardEvent) {
    const k = e.key.toLowerCase(),
      x = this.current;
    if (
      !x ||
      e.isComposing ||
      e.repeat ||
      e.metaKey ||
      e.target instanceof HTMLSelectElement ||
      e.target instanceof HTMLInputElement
    )
      return false;
    if (e.ctrlKey) {
      if (k === "z" && x.undoDepth) {
        this.send({ type: "undo" });
        return true;
      }
      return false;
    }
    const l = x.local,
      hit = this.hit(e.target);
    if (!e.altKey && hit.elementId) {
      const info = this.handle(hit);
      if (info) {
        const { spec, start } = info;
        const min = spec.min ?? 0,
          max = spec.max ?? 100,
          step = spec.step ?? 1;
        const steps: Record<string, number> = {
          arrowleft: -1,
          arrowdown: -1,
          arrowright: 1,
          arrowup: 1,
          pagedown: -10,
          pageup: 10,
        };
        if (k === "home" || k === "end" || Object.hasOwn(steps, k)) {
          const value =
            k === "home"
              ? min
              : k === "end"
                ? max
                : clamp(start + steps[k] * step, min, max);
          this.send({
            type: "widget",
            viewId: hit.viewId,
            controlId: spec.id,
            value,
          });
          return true;
        }
        if (k === "enter" || k === " ") return true;
      }
    }
    if (e.altKey && /^[1-9]$/.test(k) && rows(this.scene)[Number(k) - 1]) {
      this.pickPane(rows(this.scene)[Number(k) - 1].id, e.shiftKey);
      return true;
    }
    if (
      e.target instanceof HTMLElement &&
      e.target.matches('.compare-name[role="button"]') &&
      hit.viewId &&
      (k === "enter" || k === " ")
    ) {
      this.pickPane(hit.viewId, e.shiftKey);
      return true;
    }
    if (k === "escape") {
      if (this.gesture || this.spread) {
        this.gesture = undefined;
        if (this.spread) this.toggleFan();
        return true;
      }
      if (this.firstOfPair) {
        this.markFirst();
        return true;
      }
      if (l.beforeSolo) {
        this.send({ type: "compare", returnToGroup: true });
        return true;
      }
      if (x.stack.length) {
        this.send({ type: "return" });
        return true;
      }
      if (l.mode === "single" && rows(this.scene).length > 1) {
        this.arrange(rows(this.scene).length > 2 ? "four" : "pair");
        return true;
      }
      return false;
    }
    if (
      (hit.elementId ||
        (e.target instanceof Element &&
          e.target.hasAttribute("data-activate"))) &&
      ["enter", " "].includes(k)
    ) {
      this.send({ type: "activate", ...hit, key: e.key });
      return true;
    }
    const viewId =
      hit.viewId ||
      l.active.find((id) => id === this.selectedView) ||
      l.active[0];
    const pane = this.pane(viewId);
    if (
      (pane?.events ?? this.scene.events)?.some(
        (rule: Obj) =>
          rule.on.type === "key" &&
          (!rule.on.elementId || rule.on.elementId === hit.elementId) &&
          rule.on.key === e.key,
      )
    ) {
      this.send({ type: "key", key: e.key, viewId, elementId: hit.elementId });
      return true;
    }
    if (k === "x" && this.scene.planes?.length > 1) {
      this.toggleFan();
      return true;
    }
    if (k === "backspace" && x.stack.length) {
      this.send({ type: "home" });
      return true;
    }
    if (k === "k") {
      this.send({ type: "hold" });
      return true;
    }
    if (k === "t" && l.highlights.length) {
      this.send({ type: "track", locked: !l.tracking });
      return true;
    }
    if (k === "arrowleft" || k === "arrowright") {
      if (!e.altKey && this.columnStep(k === "arrowleft" ? -1 : 1)) return true;
    }
    if (!pane || !this.spatial) return false;
    const c = pane.state.camera;
    if (["-", "+", "="].includes(k)) {
      const d = k === "-" ? -1 : 1;
      if (this.spread)
        this.send({ type: "fan", spacing: (l.fan ?? 0) + 24 * d });
      else
        this.send({
          type: "camera",
          viewId,
          camera: { zoom: c.zoom * Math.pow(1.15, d) },
        });
      return true;
    }
    if (
      e.altKey &&
      ["arrowup", "arrowleft", "arrowdown", "arrowright"].includes(k)
    ) {
      const dx = k === "arrowleft" ? -8 : k === "arrowright" ? 8 : 0;
      const dy = k === "arrowup" ? 8 : k === "arrowdown" ? -8 : 0;
      this.orbit(viewId, dx, dy);
      return true;
    }
    return false;
  }
}

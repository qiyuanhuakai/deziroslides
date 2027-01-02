import { invoke, mount } from "../engine/wasm";
import type { Obj, Plan } from "../engine/plan";
import { sampleTime, type State } from "./protocol";
import { Executor, type Job } from "./executor";
import "./interactive.css";

type Value = number | string | boolean;
type EventValue = { name: string; value: Value };
type Field = {
  name: string;
  label: string;
  kind: string;
  initial: Value;
  current: Value;
  step?: number;
  value: { type: string; minimum?: number; maximum?: number; enum?: Value[] };
};
type Control = {
  key: string;
  handler: string;
  instance: string;
  inputs: Field[];
  notice: string;
  sha256: string;
  enabled: boolean;
  blocked?: boolean;
  failure?: string;
  pending?: EventValue;
  failed?: EventValue;
  canUndo?: boolean;
  queued?: number;
  readout?: Record<string, Value>;
  labels?: Record<string, string>;
};
type Result = {
  canRevokeAll?: boolean;
  controls?: Control[];
  unavailable?: string;
  job?: Job;
  changed?: boolean;
  problem?: string;
  cancel?: string[];
};
type Command = {
  action: string;
  key?: string;
  answer?: Obj;
  event?: EventValue;
};
type Translate = (id: string) => string;
type Send = (c: Command) => void;

function add<K extends keyof HTMLElementTagNameMap>(
  parent: HTMLElement,
  tag: K,
  text = "",
  name = "",
) {
  const node = document.createElement(tag);
  if (name) node.className = name;
  if (text) node.textContent = text;
  parent.append(node);
  return node;
}
function button(
  p: HTMLElement,
  label: string,
  click: () => void,
  action: string,
) {
  const b = add(p, "button", label);
  b.type = "button";
  b.dataset.control = action;
  b.onclick = click;
  return b;
}
function text(value: Value) {
  return typeof value === "number"
    ? String(Number(value.toPrecision(12)))
    : String(value);
}

class Row {
  readonly root: HTMLElement;
  private updates: ((v: Control) => void)[] = [];
  private status: HTMLOutputElement;
  private retry?: HTMLButtonElement;
  private last?: EventValue;
  constructor(
    parent: HTMLElement,
    readonly init: Control,
    private t: Translate,
    send: Send,
  ) {
    const section = (this.root = add(parent, "section"));
    const key = init.key;
    section.dataset.instance = init.instance;
    const entry = (e: EventValue) => {
      send({ action: "event", key, event: e });
    };
    const header = add(section, "div", "", "ctrl-line");
    add(
      header,
      "strong",
      init.inputs.length === 1 ? init.inputs[0].label : init.handler,
    );
    if (init.enabled) {
      const undo = button(
        header,
        t("undo"),
        () => send({ action: "undo", key }),
        "undo",
      );
      this.updates.push((v) => {
        undo.disabled = !v.canUndo;
      });
      button(
        header,
        t("playReset"),
        () => {
          this.last = undefined;
          send({ action: "reset", key });
        },
        "reset",
      );
      button(
        header,
        t("playRevoke"),
        () => send({ action: "disable", key }),
        "disable",
      );
    }
    if (!init.enabled) {
      add(section, "p", t("playPermission"));
      const detail = add(section, "details");
      add(detail, "summary", t("playLicense"));
      add(
        detail,
        "pre",
        init.handler +
          " · " +
          init.instance +
          "\nSHA-256 " +
          init.sha256 +
          "\n\n" +
          init.notice,
      );
    }
    for (const field of init.inputs) {
      const f = add(section, "label", "", "ctrl-field");
      const line = add(f, "div", "", "ctrl-line");
      const now = add(line, "span");
      const pending = add(line, "b");
      const title = init.inputs.length === 1 ? t("playCommitted") : field.label;
      const schema = field.value;
      const locked: HTMLButtonElement[] = [];
      let input: HTMLInputElement | undefined;
      let update = (value: Value) => {};
      if (init.enabled) {
        if (field.kind === "click") {
          locked.push(
            button(
              f,
              field.label,
              () => entry({ name: field.name, value: field.initial }),
              "click",
            ),
          );
        } else if (schema.enum?.length || schema.type === "boolean") {
          const choices = add(f, "div", "", "ctrl-options");
          const items = schema.enum ?? [true, false];
          for (const value of items) {
            const b = button(
              choices,
              text(value),
              () => entry({ name: field.name, value }),
              "option",
            );
            locked.push(b);
          }
          update = (value) =>
            locked.forEach((b, i) =>
              b.setAttribute("aria-pressed", String(items[i] === value)),
            );
        } else {
          const bar = (input = add(f, "input"));
          bar.type = "range";
          bar.name = field.name;
          bar.min = String(schema.minimum);
          bar.max = String(schema.maximum);
          bar.step = field.step
            ? String(field.step)
            : schema.type === "integer"
              ? "1"
              : "any";
          bar.setAttribute("aria-label", field.label);
          const issue = () =>
            entry({ name: field.name, value: bar.valueAsNumber });
          if (field.kind === "absolute") bar.oninput = issue;
          else locked.push(button(f, t("playStartControl"), issue, "apply"));
          update = (value) => {
            if (bar.valueAsNumber !== value) bar.value = String(value);
          };
        }
      }
      this.updates.push((v) => {
        const current = v.inputs.find((e) => e.name === field.name)!.current;
        const request =
          v.pending?.name === field.name ? v.pending.value : undefined;
        now.textContent = title + "  " + text(current);
        pending.textContent =
          request === undefined ? "" : t("playPending") + "  " + text(request);
        update(request ?? current);
        if (input) input.disabled = !!v.blocked;
        locked.forEach((b) => (b.disabled = !!v.blocked));
      });
    }
    const result = add(section, "div", "", "ctrl-result");
    this.status = add(result, "output");
    this.status.setAttribute("aria-live", "polite");
    this.retry = button(
      result,
      t("playRetry"),
      () => {
        if (this.last) entry(this.last);
      },
      "retry",
    );
    if (!init.enabled)
      button(
        section,
        t("playEnable"),
        () => send({ action: "enable", key }),
        "enable",
      ).classList.add("primary");
    this.apply(init);
  }
  apply(v: Control) {
    this.last = v.failed;
    this.updates.forEach((f) => f(v));
    const t = this.t;
    const problem = v.blocked
      ? "playResetFailed"
      : !v.failure
        ? undefined
        : v.failure.includes("timeout")
          ? "playWorkerTimeout"
          : v.failure.startsWith("worker_")
            ? "playWorkerOff"
            : "playFailed";
    const details = Object.entries(v.readout ?? {}).map(
      ([key, val]) => (v.labels?.[key] ?? key) + " = " + text(val),
    );
    if (v.pending) details.push(t("playComputing") + "…");
    else if (problem) details.push(t(problem));
    this.status.textContent = details.join(" · ");
    this.status.dataset.state = v.pending
      ? "pending"
      : problem
        ? "error"
        : v.enabled
          ? "ready"
          : "saved";
    if (this.retry)
      this.retry.hidden =
        !this.last || !!v.pending || !v.failure || !!v.blocked;
  }
}

// The browser owns controls and cancellation. Go is authoritative for
// positions, permissions, validation, revisions and confirmed values.
export class Interactive {
  private readonly id: number;
  private readonly box: HTMLElement;
  private readonly panel: HTMLElement;
  private readonly trigger: HTMLButtonElement;
  private readonly revoke: HTMLButtonElement;
  private readonly alert: HTMLElement;
  private rows: Row[] = [];
  private pool = new Executor((key, answer) =>
    this.send({ action: "finish", key, answer }),
  );
  private index = 0;
  private current?: State;
  private last = "";
  private disposed = false;
  private requested = false;
  constructor(
    plan: Plan,
    private t: Translate,
    private changed: () => void,
  ) {
    this.id = mount(plan);
    this.box = add(
      document.getElementById("app")!,
      "aside",
      "",
      "reaction-panel",
    );
    this.box.hidden = true;
    this.box.setAttribute("aria-label", t("playInteractive"));
    this.trigger = button(
      this.box,
      t("playInteractive"),
      () => this.expand(!this.requested),
      "toggle",
    );
    this.trigger.setAttribute("aria-expanded", "false");
    this.trigger.setAttribute("aria-controls", "public-controls");
    this.panel = add(this.box, "div", "", "reaction-popover");
    this.panel.id = "public-controls";
    this.panel.hidden = true;
    this.alert = add(this.panel, "div", "", "ctrl-alert");
    this.alert.role = "status";
    this.alert.hidden = true;
    this.revoke = button(
      this.panel,
      t("playUndoAll"),
      () => this.send({ action: "revoke" }),
      "revoke",
    );
    this.revoke.hidden = true;
    for (const event of ["pointerdown", "click", "wheel", "contextmenu"]) {
      this.box.addEventListener(event, (e) => {
        e.stopPropagation();
        if (event === "contextmenu") e.preventDefault();
      });
    }
    this.box.onkeydown = (e) => {
      if (e.key === "Escape") {
        e.preventDefault();
        this.expand(false);
        this.trigger.focus();
      }
      // Show.key already preserves Space/Enter on focused buttons, unless
      // a page number was just typed. Keep range keys for the slider.
      if (
        e.key === "Escape" ||
        (e.target instanceof HTMLInputElement &&
          !(e.target.type === "range" && /^[0-9]$/.test(e.key)))
      )
        e.stopPropagation();
    };
    document.addEventListener("pointerdown", this.outside, true);
  }
  private outside = (e: PointerEvent) => {
    if (this.requested && !this.box.contains(e.target as Node))
      this.expand(false);
  };
  private expand(v: boolean) {
    this.requested = v;
    this.trigger.setAttribute("aria-expanded", String(v));
    this.panel.hidden = !v;
  }
  sync(state: State, index: number, barrier?: "visit" | "seek") {
    if (this.disposed) return;
    this.current = state;
    this.index = index;
    const blackout = state.blackout === "black" || state.blackout === "white";
    if (this.box.inert !== blackout) this.box.inert = blackout;
    const x = state.explore?.local as Obj | undefined;
    const key = [
      index,
      x?.sceneId,
      x?.step,
      x?.stageId,
      ...(x?.active ?? []).map(
        (id: string) => id + "." + x?.columns?.[id]?.step,
      ),
    ].join("/");
    if (!barrier && key === this.last) return;
    this.last = key;
    this.send({ action: barrier ?? "visit" });
  }
  send = (c: Command) => {
    if (this.disposed || !this.current) return;
    const r = invoke<Result>("controls", this.id, {
      index: this.index,
      ms: sampleTime(this.current, performance.now()).positionMs,
      options: { explore: this.current.explore },
      control: c,
    });
    if (r.problem === "stale_result") return;
    for (const key of r.cancel ?? [])
      if (!r.job || key !== c.key) this.pool.cancel(key);
    if (c.action === "revoke") this.pool.stop();
    if (c.action === "disable" && !(r.controls ?? []).some((x) => x.enabled))
      this.pool.stop();
    const controls = r.controls ?? [];
    let problem = r.unavailable ? this.t("playSavedOnly") : "";
    if (r.problem && !controls.some((x) => x.failure))
      problem = this.t(
        r.problem === "invalid_input" ? "playValueInvalid" : "playFailed",
      );
    this.box.hidden = controls.length === 0 && !problem;
    if (this.box.hidden) this.expand(false);
    this.revoke.hidden = !r.canRevokeAll;
    this.alert.hidden = !problem;
    this.alert.textContent = problem;
    this.trigger.textContent = controls.length
      ? this.t("playInteractive")
      : this.t("playSaved");
    const rebuild =
      this.rows.length !== controls.length ||
      controls.some(
        (x, i) =>
          this.rows[i].init.key !== x.key ||
          this.rows[i].init.enabled !== x.enabled,
      );
    if (rebuild) {
      for (const row of this.rows) row.root.remove();
      this.rows = controls.map(
        (x) => new Row(this.panel, x, this.t, this.send),
      );
    } else controls.forEach((x, i) => this.rows[i].apply(x));
    if (r.changed) this.changed();
    if (r.job && c.key) this.pool.submit(c.key, r.job);
  };
  close() {
    this.disposed = true;
    this.pool.stop();
    this.box.remove();
    document.removeEventListener("pointerdown", this.outside, true);
  }
}

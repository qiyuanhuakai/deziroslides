import { Bridge } from "../generated";
import { translate } from "../i18n";
import type { Session, State } from "./protocol";
import type { Obj } from "../engine/plan";
import { Microphone, ReplayAudio } from "./voice";
import { uid } from "./protocol";
import "./record.css";

const el = <K extends keyof HTMLElementTagNameMap>(
  tag: K,
  root: HTMLElement,
  cls = "",
  label = "",
) => {
  const item = document.createElement(tag);
  item.className = cls;
  item.textContent = label;
  root.append(item);
  return item;
};
function clock(ms: number) {
  const s = Math.floor((ms || 0) / 1000);
  return Math.floor(s / 60) + ":" + String(s % 60).padStart(2, "0");
}
export function mountRecorder(init: Session) {
  const t = translate(init.prefs.language),
    session = init.state.sessionId;
  let state: Obj = init.recorder!,
    busy = false,
    mic: Microphone | undefined,
    testing = false,
    busyPoll = false,
    last = 0;
  let freeze = false,
    disposed = false,
    localIssue = "";
  const call = (action: string, voice = false) =>
    Bridge.recordingControl(session, action, voice) as Promise<Obj>;
  const bar = el(
    "div",
    document.querySelector("#console .bottom")!,
    "record-bar",
  );
  document.getElementById("counter")!.before(bar);
  const panel = el("dialog", document.getElementById("console")!, "rec-dialog");
  panel.setAttribute("aria-label", t("recSetup"));
  el("strong", panel, "", t("recSetup"));
  el("p", panel, "", t(state.retake ? "recOne" : "recIntro"));
  const voice = el("label", panel, "rec-switch");
  const use = el("input", voice);
  use.type = "checkbox";
  voice.append(t("recUseMic"));
  const section = el("section", panel, "rec-microphone");
  const label = el("label", section, "", t("recDevice"));
  const device = el("select", label);
  const meter = el("meter", section);
  meter.min = 0;
  meter.max = 1;
  meter.setAttribute("aria-label", t("recMeter"));
  const problem = el("p", panel, "rec-warning");
  problem.setAttribute("role", "alert");
  const actions = el("div", panel, "rec-actions");
  const button = (
    root: HTMLElement,
    id: string,
    fn: () => Promise<void>,
    cls = "",
  ) => {
    const b = el("button", root, cls, t(id));
    b.type = "button";
    b.onclick = async () => {
      if (busy) return;
      busy = true;
      render();
      try {
        await fn();
      } catch (e) {
        const code =
          String(e).match(/[A-Z][A-Z_]{3,}/)?.[0] || "RECORDING_UNAVAILABLE";
        localIssue = code;
        problem.textContent = t(code);
        if (
          !panel.open &&
          state.phase !== "recording" &&
          state.phase !== "paused"
        )
          panel.showModal();
      } finally {
        busy = false;
        render();
      }
    };
    return b;
  };
  const refresh = async () => {
    const value = device.value;
    const devices =
      (await navigator.mediaDevices?.enumerateDevices().catch(() => [])) || [];
    device.replaceChildren(new Option(t("recDefault"), ""));
    for (const d of devices.filter(
      (x) => x.kind === "audioinput" && x.deviceId && x.deviceId !== "default",
    )) {
      device.add(
        new Option(d.label || t("recDevice") + " " + device.length, d.deviceId),
      );
    }
    if ([...device.options].some((o) => o.value === value))
      device.value = value;
  };
  const off = () => {
    mic?.close();
    mic = undefined;
    testing = false;
    meter.value = 0;
  };
  const open = async () => {
    localIssue = "";
    problem.textContent = "";
    use.checked = false;
    panel.showModal();
    render();
  };
  function create() {
    return new Microphone(
      session,
      (v) => (meter.value = Math.max(v, meter.value * 0.93)),
      (code) => {
        localIssue = code;
        problem.textContent = t(code);
        mic = undefined;
        if (!testing) void call("voiceLost").catch(() => {});
        testing = false;
        render();
      },
    );
  }
  const check = button(section, "recCheck", async () => {
    if (testing) {
      off();
      return;
    }
    problem.textContent = "";
    localIssue = "";
    mic = create();
    try {
      await mic.open(device.value);
      testing = true;
      await refresh();
    } catch (e) {
      off();
      throw e;
    }
  });
  const cancel = async () => {
    off();
    panel.close();
    if (state.phase === "ready") await call("discard");
  };
  button(actions, "cancel", cancel);
  const start = async (withVoice: boolean) => {
    if (!withVoice) off();
    if (withVoice && !testing) {
      mic = create();
      try {
        await mic.open(device.value);
      } catch (e) {
        off();
        throw e;
      }
    }
    try {
      state = await call("start", withVoice);
      testing = false;
      freeze = false;
      localIssue = "";
      panel.close();
      await mic?.resume(state.elapsedMs);
    } catch (e) {
      off();
      throw e;
    }
  };
  const silent = button(actions, "recUseSilent", () => start(false));
  const begin = button(
    actions,
    "recStartSilent",
    () => start(use.checked),
    "primary",
  );
  const setup = button(bar, "recordings", open, "rec-setup");
  const status = el("span", bar, "rec-status");
  const info = el("span", bar, "rec-info");
  info.setAttribute("aria-label", t("recElapsed"));
  const pause = button(
    bar,
    "recPause",
    async () => {
      if (state.phase === "recording") {
        const wait = mic?.pause();
        state = await call("pause");
        await wait;
      } else {
        state = await call("resume");
        await mic?.resume(state.elapsedMs);
      }
    },
    "rec-toggle",
  );
  const stop = button(
    bar,
    "recStop",
    async () => {
      await mic?.pause();
      off();
      state = await call("stop");
    },
    "rec-stop",
  );
  const issue = el("button", bar, "rec-fault", "!");
  issue.type = "button";
  issue.onclick = () => {
    const message = el(
      "dialog",
      document.getElementById("console")!,
      "rec-dialog",
    );
    el("p", message, "", issue.title);
    button(message, "close", async () => message.close());
    message.onclose = () => message.remove();
    message.showModal();
  };
  function render() {
    const active = state.phase === "recording" || state.phase === "paused";
    const paused = state.phase === "paused";
    setup.hidden = active;
    info.hidden = status.hidden = pause.hidden = stop.hidden = !active;
    status.textContent = t(paused ? "recPaused" : "recLive");
    const host = document.getElementById("console")!;
    if (host.classList.contains("paused-recording") !== paused) {
      host.classList.toggle("paused-recording", paused);
      for (const el of host.querySelectorAll<HTMLElement>(
        ".tools,.timers,.strip,.bottom > [data-cmd]",
      ))
        el.inert = paused;
    }
    bar.classList.toggle("rec-paused", paused);
    pause.textContent = paused ? "▶" : "Ⅱ";
    pause.title = paused ? t("recResume") : t("recPause");
    pause.setAttribute("aria-label", pause.title);
    stop.textContent = "■";
    stop.title = t("recStop");
    stop.setAttribute("aria-label", stop.title);
    info.textContent = clock(state.elapsedMs);
    info.title =
      t(paused ? "recPaused" : "recLive") +
      " · " +
      t(state.voice ? "movieHasVoice" : "recSilent");
    info.setAttribute("aria-label", info.title + " " + info.textContent);
    issue.hidden = !active || !(localIssue || state.issue);

    issue.title = t(localIssue || state.issue || "");
    issue.setAttribute("aria-label", issue.title);
    section.hidden = !use.checked;
    check.textContent = t(testing ? "recDoneCheck" : "recCheck");
    begin.textContent = t(use.checked ? "recStartMic" : "recStartSilent");
    silent.hidden = !use.checked || !localIssue;
    problem.hidden = !problem.textContent;
    for (const b of panel.querySelectorAll("input,select,button"))
      (b as HTMLButtonElement).disabled = busy;
    pause.disabled = busy || freeze;
    stop.disabled = busy;
  }
  use.onchange = () => {
    off();
    problem.textContent = "";
    localIssue = "";
    if (use.checked) void refresh();
    render();
  };
  device.onchange = () => {
    off();
    problem.textContent = "";
    localIssue = "";
    render();
  };
  panel.oncancel = (e) => {
    e.preventDefault();
    if (!busy) void cancel().catch(() => {});
  };
  window.addEventListener("pagehide", () => {
    disposed = true;
    off();
  });
  window.addEventListener(
    "keydown",
    (e) => {
      if (
        document.querySelector("#console dialog[open]") ||
        (bar.contains(e.target as Node) && ["Enter", " "].includes(e.key))
      )
        e.stopImmediatePropagation();
    },
    true,
  );
  if (state.phase === "ready") void open();
  render();
  return async (s: State) => {
    if (
      disposed ||
      busy ||
      busyPoll ||
      (!state.frozen &&
        performance.now() - last < 180 &&
        s.clockHold === freeze)
    )
      return;
    last = performance.now();
    busyPoll = true;
    try {
      const updated = await call("status");
      if (disposed || busy) return;
      state = updated;
      if (!!state.frozen !== freeze) {
        freeze = !!state.frozen;
        if (freeze) await mic?.pause();
        else if (state.phase === "recording")
          await mic?.resume(state.elapsedMs);
      }
      render();
    } catch {
      /* An exiting session destroys the console. */
    } finally {
      busyPoll = false;
    }
  };
}

export function mountReplay(init: Session) {
  const t = translate(init.prefs.language),
    id = init.state.sessionId;
  document.body.classList.add("recording-replay");
  const send = (type: string) =>
    Bridge.input(id, { type, inputId: uid() } as any);
  let audio: ReplayAudio | undefined;
  const keys: Record<string, string> = {
    ArrowRight: "next",
    PageDown: "next",
    ArrowLeft: "prev",
    PageUp: "prev",
    Escape: "exit",
    " ": "timer",
    k: "timer",
    K: "timer",
  };
  window.addEventListener(
    "keydown",
    (e) => {
      e.stopImmediatePropagation();
      if (e.target instanceof HTMLButtonElement && e.key === "Enter") return;
      e.preventDefault();
      if (keys[e.key] && !e.repeat) void send(keys[e.key]);
    },
    true,
  );
  window.addEventListener(
    "contextmenu",
    (e) => {
      e.preventDefault();
      e.stopImmediatePropagation();
    },
    true,
  );
  for (const type of [
    "pointerdown",
    "mousedown",
    "click",
    "wheel",
    "touchstart",
  ]) {
    window.addEventListener(
      type,
      (e) => {
        if (!(e.target as Element).closest?.(".sound-ready")) {
          e.stopImmediatePropagation();
          if (e.cancelable) e.preventDefault();
        }
      },
      { capture: true, passive: false },
    );
  }
  if (init.replay?.voice) {
    const root = el("div", document.getElementById("app")!, "sound-ready");
    root.hidden = true;
    const fail = () => {
      root.hidden = false;
      root.textContent = t("RECORDING_MEDIA_MISSING");
      const close = el("button", root, "", t("close"));
      close.onclick = () => void send("exit");
    };
    const prepare = async () => {
      if (!audio) audio = new ReplayAudio(id, init.replay!.durationMs, fail);
      if (await audio.ready()) {
        root.hidden = true;
        await send("timer");
      } else {
        root.hidden = false;
        root.replaceChildren();
        const btn = el("button", root, "primary", t("recStartSound"));
        btn.onclick = () => void prepare().catch(fail);
        btn.focus();
      }
    };
    void prepare().catch(fail);
    window.addEventListener("pagehide", () => audio?.close());
  }
  return (s: State, offset: number) => audio?.sync(s, offset);
}

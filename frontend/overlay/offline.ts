import { Deck, Plan, Obj } from "../engine/plan";
import { Show } from "./show";
import { Leader, uid, validInput, validState, Action } from "./protocol";
import { translate } from "../i18n";
import { report } from "./timingReport";
const data = JSON.parse(
  document.getElementById("deziro-data")!.textContent!,
) as { plan: Plan; prefs: Obj };
const { plan, prefs } = data,
  t = translate(prefs.language);
document.title = plan.document.meta.title || "DeziroSlides";
document.documentElement.lang = prefs.language;
const hash = location.hash.slice(1);
const child = !!window.opener && /^speaker-[0-9a-f]{32}$/.test(hash);
const sessionId = child ? hash.slice(8) : uid();
const leader = child ? undefined : new Leader(plan, prefs.keep, sessionId);
let peer: Window | null = child ? window.opener : null;
let connected = false,
  started = child,
  disposed = false;
let wake: WakeLockSentinel | undefined;
const deck = new Deck(plan);
const show = new Show(deck, prefs, child, input);
const post = (type: string, payload?: unknown) => {
  if (peer && !peer.closed && !disposed)
    peer.postMessage({ type, sessionId, payload }, "*");
};
function sync() {
  if (!leader) return;
  const state = leader.snapshot();
  show.accept(state);
  if (connected) post("STATE", state);
}
function openSpeaker() {
  if (child) return;
  if (peer && !peer.closed) {
    peer.focus();
    return;
  }
  connected = false;
  peer = window.open(
    location.href.split("#")[0] + "#speaker-" + sessionId,
    "_blank",
    "popup,width=1150,height=760",
  );
  if (!peer) {
    show.tip(t("popup"), 4800);
    show.command("notes");
  }
}
function input(a: Action) {
  if (child) {
    if (connected) post("INPUT", a);
    return;
  }
  if (a.type === "speaker") {
    openSpeaker();
    return;
  }
  if (!started && a.type !== "exit") start(false);
  if (leader!.dispatch(a) === "exit") {
    const visits = leader!.pacing.finish(leader!.state);
    if (peer && !peer.closed && connected) peer.close();
    peer = null;
    connected = false;
    if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
    wake?.release().catch(() => {});
    started = false;
    bar.hidden = false;
    leader!.seek(0, true);
    delete leader!.state.clipId;
    delete leader!.state.clipPlaying;
    delete leader!.state.clipMs;
    Object.assign(leader!.state, {
      blackout: "none",
      strokes: [],
      tool: "pointer",
      timer: { mode: "up", running: false, valueMs: 0 },
    });
    if (visits.length) report(plan, visits, t);
  }
  sync();
}
function probe() {
  post("SYNC_REQUEST", performance.now());
}
let best = Infinity;
window.addEventListener("message", (e) => {
  const m = e.data;
  if (
    disposed ||
    !peer ||
    peer.closed ||
    e.source !== peer ||
    !m ||
    m.sessionId !== sessionId ||
    typeof m.type !== "string"
  )
    return;
  const v = m.payload;
  if (m.type === "CLOSE") {
    connected = false;
    peer = null;
    return;
  }
  if (child) {
    if (
      m.type === "CLOCK" &&
      Number.isFinite(v?.at) &&
      Number.isFinite(v?.sent) &&
      v.sent <= performance.now()
    ) {
      const now = performance.now(),
        rtt = now - v.sent;
      if (rtt <= best + 1) {
        show.offset = v.at - (now + v.sent) / 2;
        best = rtt;
      }
      connected = true;
    } else if (
      m.type === "STATE" &&
      connected &&
      validState(v, plan) &&
      v.sessionId === sessionId &&
      v.revision === 1
    )
      show.accept(v);
  } else if (m.type === "SYNC_REQUEST" && Number.isFinite(v)) {
    connected = true;
    post("CLOCK", { sent: v, at: performance.now() });
    sync();
  } else if (m.type === "INPUT" && connected && validInput(v)) input(v);
});
window.addEventListener("pagehide", () => {
  post("CLOSE");
  disposed = true;
  connected = false;
  peer = null;
  wake?.release().catch(() => {});
});
const bar = document.createElement("div");
bar.className = "bar";
// In particular Firefox can consume Esc to leave fullscreen before the
// page receives a keyboard event. Preserve the branch, tool and slide.
document.addEventListener("fullscreenchange", () => {
  if (!child && started && !document.fullscreenElement)
    show.tip(t("fullscreenLeft"));
});
function start(full: boolean, rehearsal = false) {
  if (started) return;
  started = true;
  bar.hidden = true;
  leader!.state.timer.running = true;
  leader!.state.sentAt = performance.now();
  leader!.beginTiming(rehearsal, leader!.state.sentAt);
  if (full) document.documentElement.requestFullscreen?.().catch(() => {});
  if (location.protocol !== "file:" && navigator.wakeLock)
    navigator.wakeLock
      .request("screen")
      .then((w) => (wake = w))
      .catch(() => show.tip(t("wake")));
  sync();
}
if (child) {
  probe();
  setInterval(() => {
    if (peer && !peer.closed) probe();
    else {
      connected = false;
      show.tip(t("end"));
    }
  }, 2000);
} else {
  document.body.append(bar);
  for (const [k, fn] of [
    ["start", () => start(true)],
    ["rehearse", () => start(false, true)],
    [
      "presenter",
      () => {
        start(false);
        openSpeaker();
      },
    ],
    ["grid", () => show.command("grid")],
    ["notes", () => show.command("notes")],
  ] as const) {
    if (k === "rehearse" && !plan.stops?.length) continue;
    const button = document.createElement("button");
    button.textContent = t(k);
    button.dataset.cmd = k;
    if (k === "start") button.className = "primary";
    button.onclick = fn;
    bar.append(button);
  }
  if (location.protocol === "file:") {
    const notice = document.createElement("small");
    notice.textContent = t("wake");
    bar.append(notice);
  }
  sync();
  let last = 0;
  const tick = (now: number) => {
    const s = leader!.state;
    if (
      s.status === "playing" ||
      now - last >= 180 ||
      leader!.pacing.due(s, now)
    ) {
      const boundary =
        s.status === "playing" &&
        (s.direction === "forward"
          ? s.positionMs + now - s.sentAt >= s.durationMs
          : s.positionMs <= now - s.sentAt);
      if (boundary || now - last >= 180 || leader!.pacing.due(s, now)) {
        sync();
        last = now;
      }
    }
    requestAnimationFrame(tick);
  };
  requestAnimationFrame(tick);
  setInterval(() => {
    if (peer?.closed) {
      peer = null;
      connected = false;
    }
    if (document.hidden) sync();
  }, 200);
}

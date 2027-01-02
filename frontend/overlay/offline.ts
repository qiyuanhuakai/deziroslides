import { createReader } from "./reading";
import { ensureFonts, mediaURL } from "../engine/media";
import { Deck } from "../engine/browser";
import { prepareMath } from "../engine/mathML";
import type { Obj } from "../engine/plan";
import {
  pickLocal,
  receivePresentation,
  failure,
  type Presentation,
} from "./local";
import { Show } from "./show";
import { Interactive } from "./interactive";
import { invoke, mount, release } from "../engine/wasm";
import { glyph } from "./playbackBar";
import { Leader, uid, validInput, validState, Action } from "./protocol";
import { translate } from "../i18n";
import { report } from "./timingReport";
import { boot, embeddedPresentation } from "../bootstrap";
// Navigation can finish before streaming WASM compilation completes. Expose
// the verification entry point synchronously, then wait for the first paint.
let verify: (() => Promise<unknown>) | undefined;
const ready = launch();
void ready.catch(failure);
Object.assign(window, {
  dzsCheckDelivery: async () => {
    await ready;
    return verify?.();
  },
});
async function launch() {
  const hash = location.hash.slice(1);
  const child = !!window.opener && /^speaker-[0-9a-f]{32}$/.test(hash);
  const sessionId = child ? hash.slice(8) : uid();
  const slot = document.getElementById("deziro-data")!;
  const embedded = slot.textContent!.trim().startsWith("{");
  const speaker = () =>
    window.open(
      location.href.split("#")[0] + "#speaker-" + sessionId,
      "_blank",
      "popup,width=1150,height=760",
    );
  // An offline document may receive keyboard input before WebAssembly has
  // finished compiling. Popups and fullscreen require the original user
  // gesture. Other keys can safely be delivered after the first paint.
  let peer: Window | null = child ? window.opener : null;
  let earlyPopup = false;
  let earlyScreen: Promise<boolean> | undefined;
  const keys: KeyboardEvent[] = [];
  function startup(e: KeyboardEvent) {
    if (e.isComposing || e.repeat || e.ctrlKey || e.metaKey) return;
    const key = e.key.toLowerCase();
    if (key === "s" && !e.altKey) {
      e.preventDefault();
      earlyPopup = true;
      if (!peer || peer.closed) peer = speaker();
      return;
    }
    if (key === "f" && !e.shiftKey && !e.altKey) {
      e.preventDefault();
      try {
        earlyScreen = (
          document.fullscreenElement
            ? document.exitFullscreen()
            : document.documentElement.requestFullscreen()
        ).then(
          () => true,
          () => false,
        );
      } catch {
        earlyScreen = Promise.resolve(false);
      }
      return;
    }
    if (keys.length < 32)
      keys.push(
        new KeyboardEvent("keydown", {
          key: e.key,
          code: e.code,
          shiftKey: e.shiftKey,
          altKey: e.altKey,
          cancelable: true,
        }),
      );
  }
  if (embedded && !child) window.addEventListener("keydown", startup);
  let data: Presentation;
  try {
    if (embedded) {
      const startupWasm = boot();
      [data] = await Promise.all([
        embeddedPresentation(slot, startupWasm),
        startupWasm,
      ]);
    } else if (child) {
      await boot();
      data = await receivePresentation(sessionId);
    } else {
      data = await pickLocal(boot);
    }
  } finally {
    window.removeEventListener("keydown", startup);
  }
  const assets = Object.values(
    data.plan.document.meta["x-assets"] ?? {},
  ) as Obj[];
  for (const asset of assets)
    if (asset.inlineRef) {
      const media = data.plan.document.meta["x-assets"];
      if (
        !Object.hasOwn(media, asset.inlineRef) ||
        typeof media[asset.inlineRef].data !== "string"
      )
        throw Error("RESOURCE_MISSING");
      asset.data = media[asset.inlineRef].data;
    } else if (asset.packed) {
      asset.data = (window as unknown as Obj).__dzsMedia?.[asset.packed];
    }
  delete (window as unknown as Obj).__dzsMedia;
  let reader: ReturnType<typeof createReader>;
  const { plan, prefs } = data,
    t = translate(prefs.language);
  document.title = plan.document.meta.title || "DeziroSlides";
  document.documentElement.lang = prefs.language;
  const leader = child ? undefined : new Leader(plan, prefs.keep, sessionId);
  let connected = false,
    started = child,
    disposed = false;
  let wake: WakeLockSentinel | undefined;
  const deck = new Deck(plan);
  prepareMath(plan);
  const show = new Show(
    deck,
    prefs,
    child,
    input,
    child ? undefined : toggleFullscreen,
  );
  const post = (type: string, payload?: unknown) => {
    if (peer && !peer.closed && !disposed)
      peer.postMessage({ type, sessionId, payload }, "*");
  };
  const live = !!plan.document.meta["x-public-handlers"];
  const project = () => {
    if (live && connected && leader) {
      post("PUBLIC_FRAME", invoke("published", mount(plan)));
    }
  };
  const panel =
    !child && (live || plan.document.meta["x-disabled-controls"])
      ? new Interactive(plan, t, () => {
          show.repaintStage();
          project();
        })
      : undefined;
  let received = 0;
  function sync(barrier?: "visit" | "seek", finishedClip?: string) {
    if (!leader || disposed) return;
    clearTimeout(boundary);
    const state = leader.snapshot();
    if (finishedClip && state.clipId === finishedClip) {
      state.clipPlaying = leader.state.clipPlaying = false;
    }
    panel?.sync(state, leader.index, barrier);
    show.accept(state);
    if (connected) post("STATE", state);
    // Show samples the clock on demand. Only the leader can settle an
    // animation or advance to a timed slide. No extra display loop, and
    // no repeated cloning of static state (including potentially long ink).
    const at = leader.deadline();
    if (at !== undefined) {
      boundary = window.setTimeout(
        () => sync(),
        Math.max(1, Math.ceil(at - performance.now())),
      );
    }
  }
  function openSpeaker() {
    if (child) return;
    if (peer && !peer.closed) {
      peer.focus();
      return;
    }
    connected = false;
    peer = speaker();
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
    if (reader?.active && a.type === "exit") {
      reader.exit();
      return;
    }
    if (reader?.active && (a.type === "prev" || a.type === "next")) return;
    // Allow parameter exploration before starting playback. Hiding the
    // launch bar mid-drag changes the viewport and moves the grab point.
    const adjusting =
      a.type === "event" &&
      ((a.event?.type === "widget" && a.event.value !== undefined) ||
        a.event?.type === "resetControls" ||
        a.event?.type === "undo");
    if (!started && !reader?.active && a.type !== "exit" && !adjusting) start();
    if (a.type === "event" && a.event?.type === "resetControls")
      panel?.send({ action: "resetAll" });
    if (leader!.dispatch(a) === "exit") {
      panel?.send({ action: "revoke" });
      const visits = leader!.pacing.finish(leader!.state);
      if (peer && !peer.closed && connected) peer.close();
      peer = null;
      connected = false;
      if (document.fullscreenElement) document.exitFullscreen().catch(() => {});
      wake?.release().catch(() => {});
      started = false;
      bar.hidden = false;
      show.playbackBar?.reset();
      show.current.fit();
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
    // Same-step navigation must also invalidate in-flight tickets.
    const action = a.type === "event" ? a.event?.type : a.type;
    sync(
      action === "seek"
        ? "seek"
        : action === "jump" || action === "goto" || action === "reset"
          ? "visit"
          : undefined,
    );
  }
  function probe() {
    post("SYNC_REQUEST", performance.now());
  }
  let best = Infinity;
  const lifetime = new AbortController();
  let pulse: number | undefined, boundary: number | undefined;
  const listen = { signal: lifetime.signal };
  window.addEventListener(
    "message",
    (e) => {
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
      if (m.type === "LOCAL_REQUEST" && !child && !embedded) {
        if (live) {
          const meta = { ...plan.document.meta };
          delete meta["x-public-handlers"];
          meta["x-playback-columns"] = invoke("columns", mount(plan));
          post("LOCAL_PLAN", {
            ...data,
            plan: { ...plan, document: { ...plan.document, meta } },
          });
        } else post("LOCAL_PLAN", data);
        return;
      }
      if (m.type === "CLOSE") {
        connected = false;
        peer = null;
        return;
      }
      if (child) {
        if (
          m.type === "PUBLIC_FRAME" &&
          connected &&
          Number.isSafeInteger(v?.sequence) &&
          v.sequence > received
        ) {
          try {
            invoke("watch", mount(plan), { published: v });
            received = v.sequence;
            show.repaintStage();
          } catch {
            if (received >= 0) {
              received = -1;
              post("REQUEST_FRAME");
            }
          }
          return;
        }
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
        project();
      } else if (m.type === "REQUEST_FRAME" && connected) project();
      else if (m.type === "INPUT" && connected && validInput(v)) input(v);
    },
    listen,
  );
  window.addEventListener(
    "pagehide",
    (event) => {
      if (event.persisted) {
        panel?.send({ action: "revoke" });
        return;
      }
      lifetime.abort();
      clearInterval(pulse);
      clearTimeout(boundary);
      panel?.close();
      release(plan);
      post("CLOSE");
      disposed = true;
      connected = false;
      peer = null;
      wake?.release().catch(() => {});
    },
    listen,
  );
  const bar = document.createElement("div");
  bar.className = "bar";
  // Keep this in the audience window's click/key handler. A speaker message,
  // timer or a deferred start cannot supply browser user activation.
  async function toggleFullscreen() {
    if (!started) start();
    try {
      if (document.fullscreenElement) await document.exitFullscreen();
      else await document.documentElement.requestFullscreen();
    } catch {
      show.tip(t("fullscreenUnavailable"), 5200);
    }
  }
  function start(rehearsal = false) {
    if (started) return;
    started = true;
    if (
      document.activeElement instanceof HTMLElement &&
      bar.contains(document.activeElement)
    )
      document.activeElement.blur();
    bar.hidden = true;
    show.playbackBar?.wake();
    // A direct click on a slide can start the show. Complete the resize in
    // this event so a second click sees the new hit targets immediately.
    show.current.fit();
    leader!.state.timer.running = true;
    leader!.state.sentAt = performance.now();
    leader!.beginTiming(rehearsal, leader!.state.sentAt);
    if (location.protocol !== "file:" && navigator.wakeLock)
      navigator.wakeLock
        .request("screen")
        .then((w) => {
          if (disposed || !started) w.release().catch(() => {});
          else wake = w;
        })
        .catch(() => show.tip(t("wake")));
    sync();
  }
  if (child) {
    probe();
    pulse = window.setInterval(() => {
      if (peer && !peer.closed) probe();
      else {
        connected = false;
        show.tip(t("end"));
      }
    }, 2000);
  } else {
    document.addEventListener(
      "fullscreenchange",
      () => {
        if (!started) return;
        if (!document.fullscreenElement) {
          show.tip(t("fullscreenLeft"));
          return;
        }
        const tip = document.getElementById("tip")!;
        if (
          [t("fullscreenLeft"), t("fullscreenUnavailable")].includes(
            tip.textContent,
          )
        )
          tip.hidden = true;
      },
      listen,
    );
    document.body.append(bar);
    reader = createReader(leader!, show, prefs, sync, () => {
      if (!started) start();
      else {
        show.playbackBar?.wake();
        leader!.state.timer.running = true;
        leader!.state.sentAt = performance.now();
      }
    });
    for (const [k, fn] of [
      ["start", toggleFullscreen],
      ["startWindowed", () => start()],
      ["readMode", () => reader?.open()],
      ["rehearse", () => start(true)],
      [
        "presenter",
        () => {
          start();
          openSpeaker();
        },
      ],
      ["grid", () => show.command("grid")],
      ["notes", () => show.command("notes")],
    ] as const) {
      if (
        (k === "rehearse" && !plan.stops?.length) ||
        (k === "readMode" && !reader)
      )
        continue;
      const button = document.createElement("button");
      button.textContent = t(k);
      button.dataset.cmd = k;
      if (k === "start") {
        button.className = "primary";
        button.textContent = t("enterFullscreen");
        button.setAttribute("aria-keyshortcuts", "F");
        const key = document.createElement("kbd");
        key.setAttribute("aria-hidden", "true");
        key.textContent = "F";
        button.append(key);
      }
      const icon = {
        start: "fullscreen",
        startWindowed: "play",
        readMode: "book",
        rehearse: "timer",
        presenter: "popout",
        grid: "grid",
        notes: "notes",
      } as const;
      button.prepend(glyph(icon[k]));
      button.onclick = fn;
      bar.append(button);
    }
    if (!embedded) {
      const another = document.createElement("button");
      another.textContent = t("localPlayerAnother");
      another.onclick = () => location.reload();
      bar.append(another);
    }
    if (location.protocol === "file:") {
      const notice = document.createElement("small");
      notice.textContent = t("wake");
      bar.append(notice);
    }
    sync();
    show.current.fit();
    if (data.delivery?.reading || /^chapter-\d+$/.test(hash)) {
      const ordinal = Number(hash.split("-")[1]);
      reader?.open(Number.isFinite(ordinal) ? ordinal - 1 : 0);
    }
    // A generated package is opened in an isolated browser before publication.
    // The check has no access to local paths, files or authoring commands.
    verify = async () => {
      const fonts = await ensureFonts(plan.document.meta);
      await document.fonts.ready;
      let count = 0;
      for (const asset of assets) {
        if (asset.mediaType?.startsWith("image/")) {
          const image = new Image();
          image.src = mediaURL(asset);
          await image.decode();
          count++;
        }
      }
      const original = leader!.index;
      const indices = [
        ...new Set([0, Math.floor(plan.steps.length / 2), plan.steps.length]),
      ];
      for (const i of indices) {
        leader!.seek(i, true);
        sync();
        await new Promise<void>((resolve) =>
          requestAnimationFrame(() => requestAnimationFrame(() => resolve())),
        );
        if (
          !show.current.frame.getBoundingClientRect().width ||
          document.querySelector("#screen [data-missing-asset]")
        )
          throw Error("RESOURCE_MISSING");
      }
      leader!.seek(original, true);
      sync();
      if (assets.some((a) => a.packed && !a.data) || fonts.includes(false))
        throw Error("RESOURCE_MISSING");
      return {
        status: "passed",
        sampled: indices,
        images: count,
        fonts: fonts.length,
        reading: !!reader,
        version: data.delivery?.playerVersion,
      };
    };
    pulse = window.setInterval(() => {
      if (peer?.closed) {
        peer = null;
        connected = false;
      }
      const state = leader!.state;
      if (disposed) return;
      // A video-only pulse should not clone every stroke or repaint
      // an idle slide. Settle the leader once on a trim or decoder error.
      if (state.clipPlaying && show.pollClip(!connected)) {
        sync(undefined, state.clipId);
        return;
      }
      if (
        show.stalled(performance.now()) ||
        (connected &&
          (state.clipPlaying ||
            (state.status !== "playing" &&
              (state.timer.running || state.automatic))))
      )
        sync();
    }, 200);
  }

  if (earlyScreen) {
    start();
    void earlyScreen.then((ok) => {
      if (!ok) show.tip(t("fullscreenUnavailable"), 5200);
    });
  }
  if (earlyPopup && !peer) {
    show.tip(t("popup"), 4800);
    show.command("notes");
  }
  for (const e of keys) window.dispatchEvent(e);
  document.documentElement.dataset.player = "go-wasm";
}

import { currentWindow } from "mygo-runtime";
import { translate } from "../i18n";
import { Bridge, events } from "../generated";
import { Deck } from "../engine/plan";
import { mountStage } from "./stage";
import { mountRecorder, mountReplay } from "./record";
import { Show } from "./show";
import type { Session } from "./protocol";
export async function native(speaker: boolean) {
  const init = (await Bridge.sync()) as unknown as Session;
  const show = new Show(
    new Deck(init.plan),
    { ...init.prefs, menuTheme: init.theme },
    speaker,
    (a) => Bridge.input(init.state.sessionId, a as any),
    undefined,
    speaker ? undefined : () => Bridge.floatingNote(init.state.sessionId),
  );
  if (speaker) titleBar(init.prefs.language);
  const recorder = speaker && init.recorder ? mountRecorder(init) : undefined;
  const replay = !speaker && init.replay ? mountReplay(init) : undefined;
  let held = !!init.state.clockHold;
  let best = Infinity;
  async function probe() {
    const start = performance.now(),
      at = await Bridge.clock(),
      end = performance.now();
    if (end - start < best + 1) {
      show.offset = at - (start + end) / 2;
      best = end - start;
    }
  }
  mountStage(show, init, async () => {
    best = Infinity;
    await probe();
  });
  events.playback.on((s) => {
    if (
      s.revision !== init.state.revision ||
      s.sessionId !== init.state.sessionId
    ) {
      location.reload();
      return;
    }
    if (held && !s.clockHold) {
      show.offset = s.sentAt - performance.now();
      best = Infinity;
      void probe();
    }
    held = !!s.clockHold;
    show.accept(s);
    void recorder?.(s);
    replay?.(s, show.offset);
  });
  await probe();
  show.accept(init.state);
  for (let i = 0; i < 3; i++) await probe();
  setInterval(probe, 3000);
}

function titleBar(language: string) {
  const t = translate(language);
  const header = document.querySelector<HTMLElement>("#console .header")!;
  header.classList.add("native-title");
  const group = document.createElement("div");
  group.className = "window-actions";
  header.append(group);
  function icon(button: HTMLButtonElement, key: string, path: string) {
    button.setAttribute("aria-label", (button.title = t(key)));
    button.innerHTML = `<svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="${path}"/></svg>`;
  }
  function control(key: string, path: string, fn: () => Promise<void>) {
    const button = document.createElement("button");
    button.type = "button";
    icon(button, key, path);
    button.onclick = () => void fn();
    group.append(button);
    return button;
  }
  control("minWindow", "M4 12H20", () => currentWindow.minimize());
  const max = control("maxWindow", "M5 5H19V19H5Z", () =>
    currentWindow.toggleMaximize(),
  );
  control("closeWindow", "M5 5L19 19 M19 5L5 19", () => currentWindow.close());
  const sync = async () => {
    if (await currentWindow.isMaximized())
      icon(max, "restoreWindow", "M5 8H16V19H5Z M8 8V5H19V16H16");
    else icon(max, "maxWindow", "M5 5H19V19H5Z");
  };
  window.addEventListener("resize", sync);
  void sync();
}

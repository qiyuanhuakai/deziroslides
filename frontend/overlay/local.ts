import icon from "../../docs/icon.png?inline";
import { translate } from "../i18n";
import type { Plan, Obj } from "../engine/plan";
import { openDocument, releasePlaybackInput } from "../engine/wasm";
import themes from "./player-themes.json" with { type: "json" };
import "./local.css";

export type Presentation = { plan: Plan; prefs: Obj; delivery?: Obj };

const preferred = navigator.language.toLowerCase().startsWith("zh")
  ? "zh"
  : "en";
function message(host: HTMLElement, text: string) {
  host.textContent = text;
  host.role = "status";
}

export async function pickLocal(
  loadRuntime: () => Promise<void>,
): Promise<Presentation> {
  // Display the picker without allocating a WASM heap. Start compiling
  // during the first read and reuse the instance after invalid input.
  let loaded: Promise<void> | undefined;
  const app = document.getElementById("app")!;
  document.documentElement.lang = preferred;
  const t = translate(preferred);
  app.innerHTML =
    '<main class="local-open"><header><img width="36" height="36" alt="">DeziroSlides</header><section><svg viewBox="0 0 64 52" aria-hidden="true"><rect x="2" y="2" width="60" height="39" rx="5"/><path d="M32 41v9M20 50h24"/><path class="play" d="M26 13l14 8.5L26 30z"/></svg><h1></h1><p></p><input hidden type="file" accept=".dzs,.dzss,.dzst,.json"><button type="button"></button><output></output></section><footer></footer></main>';
  const panel = app.querySelector("main")!;
  const drop = panel.querySelector("section")!;
  const button = panel.querySelector("button")!;
  const file = panel.querySelector("input")!;
  const info = panel.querySelector("output")!;
  panel.querySelector("img")!.src = icon;
  panel.querySelector("h1")!.textContent = t("localPlayerTitle");
  panel.querySelector("p")!.textContent = t("localPlayerFormats");
  panel.querySelector("footer")!.textContent = t("localPlayerPrivacy");
  button.textContent = t("localPlayerOpen");
  button.onclick = () => file.click();
  button.focus();
  const events = new AbortController();
  const { signal } = events;
  return new Promise((resolve, reject) => {
    const choose = async (source?: File) => {
      if (!source || button.disabled) return;
      button.disabled = true;
      message(info, t("localPlayerLoading"));
      try {
        if (source.size > 128 * 1024 * 1024) throw new Error("LIMIT_EXCEEDED");
        // A blocked runtime is fatal for this page. Propagate it to the
        // same startup alert as embedded playback. A late file read still
        // needs to release its buffer, even when compilation fails first.
        loaded ??= loadRuntime().catch((err) => {
          events.abort();
          reject(err);
        });
        const [bytes] = await Promise.all([source.arrayBuffer(), loaded]);
        let plan: Plan;
        try {
          if (signal.aborted) return;
          plan = openDocument(new Uint8Array(bytes), { binaryClips: true });
        } finally {
          releasePlaybackInput(bytes);
        }
        const menuTheme = matchMedia("(prefers-color-scheme: dark)").matches
          ? themes.dark
          : themes.light;
        file.value = "";
        events.abort();
        panel.remove();
        resolve({
          plan,
          prefs: { language: preferred, keep: false, menuTheme },
        });
      } catch (err) {
        if (signal.aborted) return;
        const reason = String((err as Error).message);
        const code = reason.match(/^[A-Z][A-Z_]{2,60}/)?.[0];
        message(
          info,
          code === "LIMIT_EXCEEDED"
            ? t("localPlayerTooLarge")
            : t("localPlayerFailed") + (code ? " (" + code + ")" : ""),
        );
        button.disabled = false;
        file.value = "";
        button.focus();
      }
    };
    file.onchange = () => void choose(file.files?.[0]);
    window.addEventListener(
      "dragover",
      (e) => {
        e.preventDefault();
        if (e.dataTransfer) e.dataTransfer.dropEffect = "copy";
        drop.classList.add("over");
      },
      { signal },
    );
    window.addEventListener(
      "dragleave",
      (e) => {
        if (!e.relatedTarget) drop.classList.remove("over");
      },
      { signal },
    );
    window.addEventListener(
      "drop",
      (e) => {
        e.preventDefault();
        drop.classList.remove("over");
        void choose(e.dataTransfer?.files[0]);
      },
      { signal },
    );
  });
}

// A stand-alone presenter's window starts from the empty player file.
// Only the particular opener and session that launched it can supply data.
export function receivePresentation(sessionId: string): Promise<Presentation> {
  const peer = window.opener as Window;
  return new Promise((resolve, reject) => {
    const timeout = setTimeout(() => {
      window.removeEventListener("message", onMessage);
      reject(new Error("SESSION_CLOSED"));
    }, 15000);
    function onMessage(event: MessageEvent) {
      if (
        event.source !== peer ||
        event.data?.sessionId !== sessionId ||
        event.data.type !== "LOCAL_PLAN"
      )
        return;
      clearTimeout(timeout);
      window.removeEventListener("message", onMessage);
      resolve(event.data.payload);
    }
    window.addEventListener("message", onMessage);
    peer.postMessage({ type: "LOCAL_REQUEST", sessionId }, "*");
  });
}

export function failure() {
  const app = document.getElementById("app")!;
  app.replaceChildren();
  const alert = document.createElement("p");
  alert.className = "local-error";
  alert.role = "alert";
  alert.textContent = translate(preferred)("localPlayerInitFailed");
  app.append(alert);
}

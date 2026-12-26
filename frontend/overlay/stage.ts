import { Bridge } from "../generated";
import { translate } from "../i18n";
import { FrameStream } from "../engine/frames";
import type { Obj } from "../engine/plan";
import type { Session, State } from "./protocol";
import type { Show } from "./show";

const next = () => new Promise(requestAnimationFrame);

export function mountStage(
  show: Show,
  init: Session,
  probe: () => Promise<void>,
) {
  const stage = init.stage,
    t = translate(init.prefs.language),
    sid = init.state.sessionId;
  if (!stage) return;
  show.prefs.selection = stage;
  document.body.dataset.renderer = stage.backend;
  const announce = (info: Obj) => {
    if (info.reasons?.length) {
      const why = info.reasons[0];
      show.tip(
        [
          info.backend === "mygo" ? "MyGo" : t("stageWeb"),
          t(why.code),
          why.scene,
          why.id,
        ]
          .filter(Boolean)
          .join(" · "),
        4300,
      );
    }
  };
  if (!show.presenter) announce(stage);
  if (stage.backend !== "mygo" || show.presenter) return;
  const scene = show.current.scene;
  document.documentElement.classList.add("native-stage");
  const release = observeControls(sid);
  let restoring = false;
  const restore = async () => {
    if (restoring) return;
    restoring = true;
    stream.closed = true;
    try {
      const result = await Bridge.audienceFallback(sid, false);
      release();
      scene.publish = undefined;
      document.documentElement.classList.remove("native-stage");
      document.body.dataset.renderer = "web";
      show.prefs.selection = result.stage;
      show.accept(result.state as State);
      show.repaintStage();
      await document.fonts.ready;
      const images = Array.from(show.current.frame.querySelectorAll("img"));
      await Promise.all(images.map((i) => i.decode()));
      await next();
      await next();
      const sync = await Bridge.audienceFallback(sid, true);
      await probe();
      show.accept(sync.state as State);
      announce(result.stage as Obj);
    } catch {
      restoring = false;
      show.tip(t("stageRecovery"), 30000);
      document.addEventListener(
        "keydown",
        function retry(e) {
          if (e.key === "Enter") {
            document.removeEventListener("keydown", retry, true);
            e.preventDefault();
            e.stopImmediatePropagation();
            void restore();
          }
        },
        true,
      );
    }
  };
  const stream = new FrameStream(
    (raw) => Bridge.paintAudience(sid, raw),
    () => void restore(),
  );
  scene.publish = (frame) => {
    if (stream.closed) return false;
    stream.submit(frame, show.snapshot?.view ?? init.state.view);
    return true;
  };
  // A device may vanish at an idle stop with no subsequent animation.
  window.mygo?.on("audience-lost", () => void restore());
}

function observeControls(id: string) {
  const selectors =
    "#app > :not(#screen),dialog[open],.playback-menu,.dz-menu,.presentation-hotspot";
  let pending = 0,
    seq = 0,
    last = "",
    stopped = false;
  const refresh = () => {
    pending = 0;
    if (stopped || !innerWidth || !innerHeight) return;
    const rects: number[][] = [];
    for (const node of document.querySelectorAll<HTMLElement>(selectors)) {
      if (node.hidden) continue;
      const style = getComputedStyle(node);
      if (
        (style.pointerEvents === "none" &&
          node.matches(".live-controls,.stage-nav")) ||
        style.visibility === "hidden" ||
        style.display === "none"
      )
        continue;
      const r = node.getBoundingClientRect();
      if (!r.width || !r.height) continue;
      rects.push([
        r.x / innerWidth,
        r.y / innerHeight,
        r.width / innerWidth,
        r.height / innerHeight,
        (parseFloat(style.borderTopLeftRadius) || 0) / innerWidth,
      ]);
    }
    const key = JSON.stringify(rects);
    if (key !== last) {
      last = key;
      void Bridge.audienceControls(id, ++seq, key).catch(() => {});
    }
  };
  const schedule = () => {
    if (!pending) pending = requestAnimationFrame(refresh);
  };
  const observer = new MutationObserver((records) => {
    if (records.some((e) => !(e.target as Element).closest?.("#screen")))
      schedule();
  });
  observer.observe(document.body, {
    childList: true,
    subtree: true,
    attributes: true,
    attributeFilter: ["hidden", "class", "aria-expanded", "style", "open"],
  });
  const events = [
    "resize",
    "focusin",
    "focusout",
    "transitionend",
    "scroll",
    "pointerdown",
    "pointerup",
  ];
  for (const e of events) window.addEventListener(e, schedule, true);
  schedule();
  return () => {
    stopped = true;
    observer.disconnect();
    for (const e of events) window.removeEventListener(e, schedule, true);
  };
}

import { Deck } from "./browser";
import type { Obj, Plan } from "./plan";
import { Display, subdeck } from "./display";
import { Scene } from "./scene";
import { ensureFonts, clipTime } from "./media";

type Movie = { plan: Plan; options: Obj; width: number; height: number };
type Moment = {
  index: number;
  position_ms: number;
  subplan?: boolean;
  scene?: string;
  snapshot?: Obj;
  only?: string[];
  omit?: string[];
  clip?: { id: string; ms: number };
};
async function ready(el: HTMLElement) {
  await Promise.all([
    document.fonts.ready,
    ...Array.from(el.querySelectorAll("img"), (i) => i.decode()),
  ]);
  void el.offsetHeight;
}

// One detached display, sampled with an explicit time. No presenter, timers,
// keyboard handlers or page screenshots from a live show are involved.
export async function prepareMovie(job: Movie) {
  const app = document.getElementById("app")!;
  document.body.className = "delivery";
  const style = document.createElement("style");
  style.textContent =
    "html:has(.delivery),body.delivery,.delivery #app{background:transparent!important;width:100%;height:100%;margin:0;overflow:hidden}.movie-frame{position:absolute;overflow:hidden;transform-origin:0 0}.movie-frame .motion-guides,.movie-frame .motion-divider,.movie-frame [data-playback-command]{display:none!important}.movie-frame [data-dzs-omit]{visibility:hidden!important}";
  document.head.append(style);
  const deck = new Deck(job.plan);
  await ensureFonts(job.plan.document.meta);
  const outer = document.createElement("div"),
    holder = document.createElement("div");
  outer.className = holder.className = "movie-frame";
  outer.append(holder);
  app.replaceChildren(outer);
  let prior = "",
    display: Display | undefined,
    scene: Scene | undefined;
  const videos = new Map<string, HTMLVideoElement>();
  const frame = async (m: Moment) => {
    const sid = m.subplan && m.scene ? m.scene : "";
    if (!display || !scene || prior !== sid) {
      display?.destroy();
      holder.replaceChildren();
      prior = sid;
      const root = sid ? subdeck(deck, sid) : deck;
      scene = new Scene(root, holder);
      display = new Display(scene, job.options.language ?? "en");
      const k = Math.min(innerWidth / root.width, innerHeight / root.height);
      for (const n of [holder, outer]) {
        n.style.width = root.width + "px";
        n.style.height = root.height + "px";
      }
      outer.style.transform =
        "translate(" +
        (innerWidth - root.width * k) / 2 +
        "px," +
        (innerHeight - root.height * k) / 2 +
        "px) scale(" +
        k +
        ")";
    }
    const root = scene;
    const box = m.snapshot?.view;
    if (box?.zoom > 1) {
      const [x, y] = box.center,
        z = box.zoom;
      holder.style.transform =
        "translate(" +
        (0.5 - x * z) * root.deck.width +
        "px," +
        (0.5 - y * z) * root.deck.height +
        "px) scale(" +
        z +
        ")";
    } else holder.style.transform = "";
    const draw = () =>
      m.snapshot
        ? display!.draw(m.index, m.position_ms, m.snapshot.explore)
        : display!.still(m.index, {
            ...job.options,
            position_ms: m.position_ms,
          });
    for (const item of holder.querySelectorAll("[data-dzs-omit]"))
      item.removeAttribute("data-dzs-omit");
    draw();
    await ready(holder);
    const panes = draw();
    const bg =
      job.options.transparent || job.options.background === "transparent"
        ? "transparent"
        : job.options.background && job.options.background !== "source"
          ? job.options.background
          : root.stage.style.backgroundColor;
    outer.style.background = bg;
    root.stage.style.background = bg;
    if (m.only || m.omit) {
      const only = m.only ? new Set(m.only) : undefined,
        omit = new Set(m.omit);
      for (const { scene } of panes) {
        for (const [id, el] of [...scene.nodes, ...scene.lines]) {
          if ((only && !only.has(id)) || omit.has(id))
            el.setAttribute("data-dzs-omit", "");
        }
      }
    }
    for (const [id, el] of videos)
      if (!m.clip || m.clip.id !== id) {
        el.remove();
        videos.delete(id);
      }
    if (m.clip) {
      const { id, ms } = m.clip;
      const asset = job.plan.document.meta["x-assets"]?.[id];
      const photo = Array.from(
        holder.querySelectorAll<HTMLElement>("[data-movie]"),
      ).find((v) => v.dataset.movie === id);
      if (!photo || asset?.mediaType !== "video/mp4" || !asset.data)
        throw Error("MOVIE_MEDIA_UNAVAILABLE");
      let video = videos.get(id);
      if (!video) {
        video = document.createElement("video");
        video.muted = true;
        video.style.cssText =
          "position:absolute;inset:0;width:100%;height:100%;object-fit:contain";
        video.src = "data:video/mp4;base64," + asset.data;
        videos.set(id, video);
      }
      if (video.parentElement !== photo) photo.append(video);
      if (video.readyState < 2) await waitEvent(video, "loadeddata");
      const dest = clipTime(photo, ms / 1000, video.duration).time;
      if (Math.abs(video.currentTime - dest) > 1e-5) {
        const seek = waitEvent(video, "seeked");
        video.currentTime = dest;
        await seek;
      }
    }
    await ready(holder);
    await new Promise<void>((resolve) =>
      requestAnimationFrame(() => resolve()),
    );
    return { ok: true, issues: display.issues };
  };
  Object.assign(window, { dzsMovie: frame });
  return true;
}
function waitEvent(el: HTMLVideoElement, event: string) {
  return new Promise<void>((resolve, reject) => {
    const fail = () => finish(false),
      ok = () => finish(true);
    const timeout = setTimeout(fail, 15000);
    const finish = (success: boolean) => {
      clearTimeout(timeout);
      el.removeEventListener(event, ok);
      el.removeEventListener("error", fail);
      if (success) resolve();
      else reject(Error("MOVIE_MEDIA_UNAVAILABLE"));
    };
    el.addEventListener(event, ok);
    el.addEventListener("error", fail);
  });
}

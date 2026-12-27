import { mediaURL, clipTime } from "../engine/mediaSource";
import type { Obj } from "../engine/plan";
import type { State } from "./protocol";

// A clip owns no navigation state. Both windows seek from the same leader
// timestamp. It is decoded only after the viewer chooses to play it.
export class Movie {
  private video?: HTMLVideoElement;
  private reachedEnd = false;
  private requestedTime?: number;
  private last?: { snapshot: State; at: number };
  constructor(
    private root: HTMLElement,
    private assets: Obj,
    private speaker: boolean,
    private warn: (key: string) => void,
    private hint: string,
  ) {}
  private poster(id?: string) {
    const nodes = this.root.querySelectorAll<HTMLElement>(".photo[data-movie]");
    for (const n of nodes) {
      n.title = this.hint;
      if (
        (!id || n.dataset.movie === id) &&
        n.offsetWidth &&
        n.closest<HTMLElement>(".atom")?.style.opacity !== "0"
      )
        return n;
    }
  }
  choose(el?: EventTarget | null, restart = false) {
    const target =
      el instanceof Element
        ? el.closest<HTMLElement>(".photo[data-movie]")
        : this.poster(this.last?.snapshot.clipId) || this.poster();
    const id = target?.dataset.movie;
    if (!id) return;
    return {
      type: "clip",
      clipId: id,
      value: restart || this.reachedEnd || this.video?.ended ? 1 : 0,
    };
  }
  private clear() {
    const v = this.video;
    if (!v) return;
    this.video = undefined;
    this.requestedTime = undefined;
    this.reachedEnd = false;
    v.parentElement?.removeAttribute("data-running");
    v.onended = v.onerror = v.onloadedmetadata = null;
    v.pause();
    v.remove();
    v.removeAttribute("src");
    v.load();
  }
  apply(s: State, at: number) {
    const host = this.poster(s.clipId);
    this.last = { snapshot: s, at };
    if (!host || !s.clipId || host !== this.video?.parentNode) this.clear();
    if (!host || !s.clipId || this.assets[s.clipId]?.mediaType !== "video/mp4")
      return;
    if (!this.video) {
      const v = (this.video = document.createElement("video"));
      const poster = host.querySelector("img")!;
      v.style.cssText = poster.style.cssText;
      v.style.position = "absolute";
      v.playsInline = true;
      v.preload = "auto";
      v.poster = poster.src;
      v.volume = Number(host.dataset.clipVolume ?? 1);
      v.muted = this.speaker || host.dataset.clipMuted === "true";
      v.loop =
        host.dataset.clipLoop === "true" && !Number(host.dataset.clipEnd);
      v.onerror = () => {
        if (this.video === v) {
          v.hidden = true;
          delete host.dataset.running;
          this.warn("clipUnsupported");
        }
      };
      v.onended = () => delete host.dataset.running;
      v.onloadedmetadata = () => this.align(true);
      host.append(v);
      v.src = mediaURL(this.assets[s.clipId]);
    }
    this.align();
  }
  private align(initial = false) {
    if (!this.last || !this.video || this.video.error) return;
    const v = this.video,
      { snapshot: s, at } = this.last;
    if (v.readyState >= 1) {
      const elapsed =
        ((s.clipMs || 0) +
          (s.clipPlaying
            ? Math.max(0, performance.now() + at - s.sentAt)
            : 0)) /
        1000;
      const { time: t, ended } = clipTime(
        v.parentElement!,
        elapsed,
        v.duration,
      );
      this.reachedEnd = ended;
      // A sync tick can land before the decoder finishes the last seek.
      // Reissuing it every tick can starve the first frame. A new pause
      // position can supersede it once, even if playback is still seeking.
      const running = !!s.clipPlaying && !ended;
      const pending = v.seeking && this.requestedTime !== undefined;
      const moved = Math.abs(t - (this.requestedTime ?? t)) > 0.001;
      const adjust = initial || !pending || (!running && moved);
      const tolerance = initial ? 0.001 : running ? 0.16 : 0.02;
      if (
        adjust &&
        (Math.abs(t - v.currentTime) > tolerance ||
          (pending && moved && !running) ||
          (v.ended && running))
      ) {
        this.requestedTime = t;
        v.currentTime = t;
      }
      if (ended) {
        v.pause();
        delete v.parentElement?.dataset.running;
        return;
      }
    }
    if (!s.clipPlaying) {
      v.pause();
      delete v.parentElement?.dataset.running;
      return;
    }
    if (!v.paused) return;
    v.parentElement!.dataset.running = "true";
    void v.play().catch(async (e) => {
      if (
        this.video !== v ||
        !this.last?.snapshot.clipPlaying ||
        e.name === "AbortError" ||
        v.error
      )
        return;
      if (!v.muted && e.name === "NotAllowedError") {
        v.muted = true;
        try {
          await v.play();
          this.warn("clipSilent");
          return;
        } catch {}
      }
      delete v.parentElement?.dataset.running;
      this.warn("clipUnsupported");
    });
  }
}

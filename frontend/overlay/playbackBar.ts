import layout from "../../internal/ui/playback-bar.json" with { type: "json" };

type Translate = (key: string) => string;
type Icon = keyof typeof layout.icons;
type Command = (
  id: string,
  event: MouseEvent,
  button: HTMLButtonElement,
) => void;

export function glyph(name: Icon) {
  const ns = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(ns, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("width", "17");
  svg.setAttribute("height", "17");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("fill", "none");
  svg.setAttribute("stroke", "currentColor");
  svg.setAttribute("stroke-width", "1.8");
  svg.setAttribute("stroke-linecap", "round");
  svg.setAttribute("stroke-linejoin", "round");
  const path = document.createElementNS(ns, "path");
  path.setAttribute("d", layout.icons[name]);
  svg.append(path);
  return svg;
}

function label(button: HTMLButtonElement, name: string) {
  button.title = name;
  button.setAttribute("aria-label", name);
}

export function toolButton(
  parent: HTMLElement,
  id: string,
  name: string,
  icon: Icon | undefined,
  run: Command,
) {
  const button = document.createElement("button");
  button.type = "button";
  button.dataset.playbackCommand = id;
  label(button, name);
  if (icon) button.append(glyph(icon));
  button.onclick = (e) => {
    // Pointer shortcuts should not capture the next Space, but keyboard
    // users must be able to step through the controls after activation.
    if (e.detail) button.blur();
    run(id, e, button);
  };
  parent.append(button);
  return button;
}

const labels: Record<string, string> = {
  find: "menuJump",
  map: "showMap",
  clear: "menuClear",
  speaker: "presenter",
  fullscreen: "enterFullscreen",
  pin: "showPin",
  more: "showMore",
  exit: "menuExit",
};

// Both HTML distributions use the desktop layout. The DOM stays mounted
// through snapshots so keyboard focus, hover, and menu anchors stay intact.
export class PlaybackBar {
  private readonly nav = document.createElement("nav");
  private readonly buttons = new Map<string, HTMLButtonElement>();
  private hovering?: HTMLElement;
  private timer = 0;
  private tool = "";
  private hasViews = false;
  private closePopup?: () => void;
  private get more() {
    return this.buttons.get("more")!;
  }
  get pinned() {
    return this.buttons.get("pin")!.getAttribute("aria-pressed") === "true";
  }
  constructor(
    private app: HTMLElement,
    live: HTMLElement,
    private t: Translate,
    available: { map: boolean; fullscreen: boolean },
    run: Command,
    canReveal: (touch: boolean) => boolean,
  ) {
    const nav = this.nav;
    nav.className = "stage-nav";
    nav.setAttribute("aria-label", t("wheelSettings"));
    for (const id of [...layout.navigation, ...layout.ink, ...layout.window]) {
      if (
        (id === "map" && !available.map) ||
        (id === "fullscreen" && !available.fullscreen)
      )
        continue;
      const icon = id === "speaker" ? "popout" : (id as Icon);
      const b = toolButton(
        nav,
        id,
        t(labels[id] || id),
        id === "find" || id === "more" ? undefined : icon,
        run,
      );
      this.buttons.set(id, b);
      if (id === "find") {
        b.className = "stage-count";
        b.setAttribute("aria-haspopup", "dialog");
      } else if (id === "more") {
        b.className = "stage-more";
        const text = document.createElement("span");
        text.textContent = t("showMenuShort");
        b.append(text, glyph("chevron"));
        b.setAttribute("aria-haspopup", "menu");
        b.setAttribute("aria-expanded", "false");
        b.onkeydown = (e) => {
          if (["ArrowDown", "ArrowUp"].includes(e.key)) {
            e.preventDefault();
            e.stopPropagation();
            b.click();
          }
        };
      } else if (id === "fullscreen") {
        b.setAttribute("aria-keyshortcuts", "F");
        const update = () => {
          const full = !!document.fullscreenElement;
          label(b, t(full ? "exitFullscreen" : "enterFullscreen"));
          b.title += " (F)";
          b.replaceChildren(glyph(full ? "exitFocus" : "fullscreen"));
        };
        document.addEventListener("fullscreenchange", update);
        update();
      } else if (id === "pin" || (layout.ink.includes(id) && id !== "clear")) {
        b.setAttribute("aria-pressed", "false");
      }
    }
    app.append(nav);
    this.resize();
    window.addEventListener("resize", this.resize);
    window.addEventListener("blur", () => {
      this.hovering = undefined;
      if (this.app.classList.contains("tools-awake")) this.wake();
    });
    for (const tools of [live, nav]) {
      // Replacing the launch strip can put the dock under an unmoved
      // pointer. Only an intentional move or press should hold it open.
      const hold = (e: PointerEvent) => {
        if (e.pointerType === "touch" || this.hovering === tools) return;
        this.hovering = tools;
        this.wake();
      };
      tools.addEventListener("pointermove", hold);
      tools.addEventListener("pointerdown", hold);
      tools.addEventListener("pointerleave", () => {
        if (this.hovering !== tools) return;
        this.hovering = undefined;
        this.wake();
      });
      tools.addEventListener("focusin", () => this.wake());
      tools.addEventListener("focusout", () => this.wake());
      tools.addEventListener("lostpointercapture", () => this.wake());
    }
    window.addEventListener("pointermove", (e) => {
      if (e.buttons || e.pointerType === "touch" || !canReveal(false)) return;
      if (
        e.target instanceof Element &&
        e.target.closest(".live-controls,.stage-nav")
      )
        return;
      if (this.hovering) {
        this.hovering = undefined;
        this.wake();
      }
      if (
        e.clientY < window.innerHeight - layout.edgeHeight ||
        (e.target instanceof Element && e.target.closest(".bar,.playback-menu"))
      )
        return;
      const hidden = !app.classList.contains("tools-awake");
      this.wake();
      // A single move can end directly on a previously hidden tool. The
      // event still targets the slide, so hit-test once after revealing it.
      if (hidden) {
        const target = document.elementFromPoint(e.clientX, e.clientY);
        if (nav.contains(target) || live.contains(target)) {
          this.hovering = nav.contains(target) ? nav : live;
          clearTimeout(this.timer);
        }
      }
    });
    document.getElementById("screen")!.addEventListener(
      "pointerdown",
      (e) => {
        if (
          e.pointerType !== "touch" ||
          !e.isPrimary ||
          !canReveal(true) ||
          e.clientY < window.innerHeight - layout.touchEdge ||
          app.classList.contains("tools-awake")
        )
          return;
        e.stopPropagation();
        e.preventDefault();
        this.wake();
      },
      true,
    );
  }
  private resize = () => {
    const min: Record<string, number> = layout.minWidth;
    for (const [id, b] of this.buttons) {
      const limit = layout.ink.includes(id)
        ? this.hasViews
          ? min.inkWithViews
          : min.ink
        : (min[id] ?? 0);
      b.hidden = window.innerWidth < limit;
    }
  };
  update(tool: string, hasViews: boolean) {
    if (this.hasViews !== hasViews) {
      this.hasViews = hasViews;
      this.resize();
    }
    if (tool === this.tool) return;
    this.tool = tool;
    for (const id of layout.ink) {
      if (id === "clear") continue;
      const b = this.buttons.get(id)!;
      b.setAttribute("aria-pressed", String(id === tool));
      b.classList.toggle("on", id === tool);
    }
  }
  position(count: string, title: string) {
    const b = this.buttons.get("find")!;
    if (count === b.textContent && b.title === title) return;
    b.textContent = count;
    b.title = title;
    b.setAttribute("aria-label", this.t("menuJump") + " " + count);
  }
  addReader(open: () => void) {
    const b = toolButton(this.nav, "reader", this.t("readMode"), "book", open);
    this.more.before(b);
  }
  togglePin() {
    const pinned = !this.pinned;
    const b = this.buttons.get("pin")!;
    label(b, this.t(pinned ? "showUnpin" : "showPin"));
    b.setAttribute("aria-pressed", String(pinned));
    b.classList.toggle("on", pinned);
    this.wake();
  }
  toggleMore(open: (onClose: () => void) => () => void) {
    if (this.closePopup) {
      this.closePopup();
      return;
    }
    this.more.setAttribute("aria-expanded", "true");
    this.closePopup = open(() => {
      this.closePopup = undefined;
      this.more.setAttribute("aria-expanded", "false");
      this.wake();
    });
    this.wake();
  }
  wake() {
    this.app.classList.add("tools-awake");
    clearTimeout(this.timer);
    if (this.pinned || this.closePopup || this.hovering) return;
    this.timer = window.setTimeout(() => {
      if (document.querySelector(".playback-menu")) this.wake();
      else this.app.classList.remove("tools-awake");
    }, layout.hideAfterMs);
  }
  reset() {
    this.closePopup?.();
    if (this.pinned) this.togglePin();
    this.hovering = undefined;
    clearTimeout(this.timer);
    this.app.classList.remove("tools-awake");
  }
}

import "../menu.css";
export type Item = {
  id: string;
  label: string;
  hint?: string;
  run?: () => void;
  children?: Item[];
  disabled?: boolean;
  checked?: boolean;
  group?: boolean;
};

// Adjacent popups share one lifetime and one keyboard focus chain.
export function openMenu(
  event: MouseEvent,
  items: Item[],
  title: string,
  host: HTMLElement = document.body,
  anchor?: HTMLElement,
  onPickerClose?: () => void,
) {
  event.preventDefault();
  event.stopPropagation();
  const old = document.activeElement;
  const listeners = new AbortController();
  const opts = { capture: true, signal: listeners.signal };
  const panels: { menu: HTMLElement; trigger?: HTMLButtonElement }[] = [];
  let timer = 0;
  const inside = (target: EventTarget | null) =>
    panels.some((p) => p.menu.contains(target as Node));
  const buttons = (index: number) =>
    Array.from(
      panels[index].menu.querySelectorAll<HTMLButtonElement>("button:enabled"),
    );
  function trim(n: number) {
    clearTimeout(timer);
    for (const p of panels.splice(n)) {
      p.trigger?.setAttribute("aria-expanded", "false");
      p.menu.remove();
    }
  }
  function close() {
    if (listeners.signal.aborted) return;
    listeners.abort();
    trim(0);
    if (old instanceof HTMLElement && old.isConnected)
      old.focus({ preventScroll: true });
    onPickerClose?.();
  }
  function paint(rows: Item[], label: string, trigger?: HTMLButtonElement) {
    const depth = panels.length;
    const menu = document.createElement("div");
    menu.className = "dz-menu playback-menu" + (depth ? " submenu" : "");
    if (onPickerClose) menu.classList.add("dz-picker");
    menu.setAttribute("role", "menu");
    menu.setAttribute("aria-label", label);
    menu.style.zIndex = String(10000000 + depth);
    panels.push({ menu, trigger });
    trigger?.setAttribute("aria-expanded", "true");
    host.append(menu);
    menu.onpointerenter = () => clearTimeout(timer);
    menu.onscroll = () => trim(depth + 1);
    for (const item of rows) {
      const b = document.createElement("button");
      b.type = "button";
      b.dataset.op = item.id;
      b.disabled = !!item.disabled;
      b.setAttribute(
        "role",
        onPickerClose
          ? "menuitemradio"
          : item.checked === undefined
            ? "menuitem"
            : "menuitemcheckbox",
      );
      if (item.checked !== undefined)
        b.setAttribute("aria-checked", String(item.checked));
      if (item.children) b.setAttribute("aria-haspopup", "menu");
      if (item.group) b.classList.add("menu-start");
      const check = document.createElement("span");
      check.className = "menu-check";
      check.ariaHidden = "true";
      check.textContent = item.checked ? "✓" : "";
      const text = document.createElement("span");
      text.textContent = item.label;
      b.append(check, text);
      if (item.hint || item.children) {
        const key = document.createElement("kbd");
        key.textContent = item.children ? "›" : item.hint!;
        b.append(key);
      }
      if (item.children) b.setAttribute("aria-expanded", "false");
      function reveal(focus: boolean) {
        clearTimeout(timer);
        if (!b.isConnected || b.disabled) return;
        if (panels[depth + 1]?.trigger !== b) {
          trim(depth + 1);
          if (item.children) paint(item.children, item.label, b);
        }
        if (focus && item.children)
          buttons(depth + 1)[0]?.focus({ preventScroll: true });
      }
      b.onpointerenter = (e) => {
        clearTimeout(timer);
        if (e.pointerType === "touch" || b.disabled) return;
        timer = window.setTimeout(() => reveal(false), 130);
      };
      b.onpointerleave = () => clearTimeout(timer);
      b.onclick = () => {
        if (item.children) reveal(true);
        else {
          close();
          item.run?.();
        }
      };
      menu.append(b);
    }
    const parent = trigger?.getBoundingClientRect();
    let left = event.clientX,
      top = event.clientY;
    if (!parent && anchor && onPickerClose) {
      const rect = anchor.getBoundingClientRect();
      const above = rect.top >= innerHeight - rect.bottom;
      const space = above ? rect.top : innerHeight - rect.bottom;
      menu.style.maxHeight = Math.max(72, space - 14) + "px";
      left = rect.left;
      top = above ? rect.top - menu.offsetHeight - 6 : rect.bottom + 6;
    } else if (!parent && anchor) {
      const rect = anchor.getBoundingClientRect();
      left = rect.right - menu.offsetWidth;
      top = rect.top - menu.offsetHeight - 8;
    }
    if (parent) {
      const rect = trigger!.parentElement!.getBoundingClientRect();
      left =
        rect.right + menu.offsetWidth < innerWidth - 5 ||
        innerWidth - rect.right > rect.left
          ? rect.right - 1
          : rect.left - menu.offsetWidth + 1;
      top = parent.top - 6;
    }
    const fit = (value: number, max: number) =>
      Math.max(5, Math.min(value, max - 6));
    menu.style.left = fit(left, innerWidth - menu.offsetWidth) + "px";
    menu.style.top = fit(top, innerHeight - menu.offsetHeight) + "px";
  }
  document.addEventListener(
    "keydown",
    (e) => {
      e.stopImmediatePropagation();
      if (e.isComposing) return;
      clearTimeout(timer);
      const index = Math.max(
        0,
        panels.findIndex((p) => p.menu.contains(document.activeElement)),
      );
      const a = buttons(index),
        i = a.indexOf(document.activeElement as HTMLButtonElement);
      e.preventDefault();
      switch (e.key) {
        case "Escape":
        case "Tab":
          close();
          break;
        case "ArrowLeft":
          if (index > 0) {
            panels[index].trigger?.focus({ preventScroll: true });
            trim(index);
          } else close();
          break;
        case "ArrowRight":
          if (a[i]?.hasAttribute("aria-haspopup")) a[i].click();
          break;
        case "Enter":
        case " ":
          a[i]?.click();
          break;
        case "Home":
          a[0]?.focus();
          break;
        case "End":
          a.at(-1)?.focus();
          break;
        case "ArrowUp":
        case "ArrowDown":
          trim(index + 1);
          a[
            (i + (e.key === "ArrowUp" ? -1 : 1) + a.length) % a.length
          ]?.focus();
          break;
      }
    },
    opts,
  );
  document.addEventListener(
    "pointerdown",
    (e) => {
      if (inside(e.target)) return;
      if (onPickerClose && e.button === 0 && anchor?.contains(e.target as Node))
        return; // The trigger toggles its own popup on click.
      close();
      if (e.target instanceof Element && e.target.closest(".live-controls"))
        return;
      e.preventDefault();
      e.stopImmediatePropagation();
    },
    opts,
  );
  document.addEventListener(
    "contextmenu",
    (e) => {
      e.preventDefault();
      if (!onPickerClose) e.stopImmediatePropagation();
      close();
    },
    opts,
  );
  document.addEventListener(
    "wheel",
    (e) => {
      if (!inside(e.target)) {
        e.preventDefault();
        e.stopImmediatePropagation();
      }
    },
    { ...opts, passive: false },
  );
  window.addEventListener("blur", close, { signal: listeners.signal });
  window.addEventListener("resize", close, { signal: listeners.signal });
  host.addEventListener("close", close, { signal: listeners.signal });
  paint(items, title);
  const choices = buttons(0);
  const selected =
    onPickerClose &&
    choices.find((b) => b.getAttribute("aria-checked") === "true");
  if (selected) selected.focus();
  else choices[0]?.focus({ preventScroll: true });
  return close;
}

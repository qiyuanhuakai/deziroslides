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

// One bounded menu surface, including submenus, even in a small speaker window.
export function openMenu(
  event: MouseEvent,
  items: Item[],
  title: string,
  back: string,
  host: HTMLElement = document.body,
) {
  event.preventDefault();
  event.stopPropagation();
  const old = document.activeElement;
  const menu = document.createElement("div");
  menu.className = "dz-menu playback-menu";
  menu.setAttribute("role", "menu");
  menu.setAttribute("aria-label", title);
  host.append(menu);
  const listeners = new AbortController();
  const opts = { capture: true, signal: listeners.signal };
  const stack: { rows: Item[]; label: string; selected?: string }[] = [
    { rows: items, label: title },
  ];
  const { clientX: x, clientY: y } = event;
  function close() {
    listeners.abort();
    menu.remove();
    if (old instanceof HTMLElement && old.isConnected)
      old.focus({ preventScroll: true });
  }
  function pop() {
    if (stack.length === 1) {
      close();
      return;
    }
    stack.pop();
    paint();
  }
  function paint() {
    const top = stack.at(-1)!;
    menu.replaceChildren();
    const rows =
      stack.length === 1
        ? top.rows
        : [
            { id: "menuBack", label: "‹  " + top.label, hint: back, run: pop },
            ...top.rows,
          ];
    for (const item of rows) {
      const b = document.createElement("button");
      b.type = "button";
      b.dataset.op = item.id;
      b.disabled = !!item.disabled;
      b.setAttribute(
        "role",
        item.checked === undefined ? "menuitem" : "menuitemcheckbox",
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
      b.onclick = () => {
        if (item.children) {
          top.selected = item.id;
          stack.push({ rows: item.children, label: item.label });
          paint();
        } else if (item.id === "menuBack") pop();
        else {
          close();
          item.run?.();
        }
      };
      menu.append(b);
    }
    menu.style.left =
      Math.max(5, Math.min(x, innerWidth - menu.offsetWidth - 6)) + "px";
    menu.style.top =
      Math.max(5, Math.min(y, innerHeight - menu.offsetHeight - 6)) + "px";
    menu.scrollTop = 0;
    const btns = buttons();
    (btns.find((b) => b.dataset.op === top.selected) ?? btns[0])?.focus({
      preventScroll: true,
    });
  }
  const buttons = () =>
    Array.from(menu.querySelectorAll<HTMLButtonElement>("button:enabled"));
  document.addEventListener(
    "keydown",
    (e) => {
      e.stopImmediatePropagation();
      if (e.isComposing) return;
      const a = buttons(),
        i = a.indexOf(document.activeElement as HTMLButtonElement);
      e.preventDefault();
      switch (e.key) {
        case "Escape":
        case "Tab":
          close();
          break;
        case "ArrowLeft":
          pop();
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
      if (menu.contains(e.target as Node)) return;
      close();
      e.preventDefault();
      e.stopImmediatePropagation();
    },
    opts,
  );
  document.addEventListener(
    "contextmenu",
    (e) => {
      e.preventDefault();
      e.stopImmediatePropagation();
      close();
    },
    opts,
  );
  document.addEventListener(
    "wheel",
    (e) => {
      if (!menu.contains(e.target as Node)) {
        e.preventDefault();
        e.stopImmediatePropagation();
      }
    },
    { ...opts, passive: false },
  );
  window.addEventListener("blur", close, { signal: listeners.signal });
  window.addEventListener("resize", close, { signal: listeners.signal });
  host.addEventListener("close", close, { signal: listeners.signal });
  paint();
}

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
  popup?: {
    anchor: HTMLElement;
    kind: "picker" | "menu";
    onClose: () => void;
  },
) {
  const anchor = popup?.anchor;
  const picker = popup?.kind === "picker";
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
    popup?.onClose();
  }
  function paint(rows: Item[], label: string, trigger?: HTMLButtonElement) {
    const depth = panels.length;
    const menu = document.createElement("div");
    menu.className = "dz-menu playback-menu" + (depth ? " submenu" : "");
    if (picker) menu.classList.add("dz-picker");
    menu.setAttribute("role", "menu");
    menu.setAttribute("aria-label", label);
    menu.style.zIndex = String(10000000 + depth);
    panels.push({ menu, trigger });
    trigger?.setAttribute("aria-expanded", "true");
    host.append(menu);
    // A filtered dialog is a containing block for position:fixed. A manual
    // popover keeps the same focus scope and uses viewport coordinates.
    if (
      host instanceof HTMLDialogElement &&
      typeof menu.showPopover === "function"
    ) {
      menu.popover = "manual";
      menu.showPopover();
    }
    menu.onpointerenter = () => clearTimeout(timer);
    menu.onscroll = () => trim(depth + 1);
    for (const item of rows) {
      const b = document.createElement("button");
      b.type = "button";
      b.dataset.op = item.id;
      b.disabled = !!item.disabled;
      b.setAttribute(
        "role",
        picker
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
    if (!parent && anchor) {
      const rect = anchor.getBoundingClientRect();
      const above = rect.top >= innerHeight - rect.bottom;
      const space = above ? rect.top : innerHeight - rect.bottom;
      menu.style.maxHeight = Math.max(72, space - 14) + "px";
      left = picker ? rect.left : rect.right - menu.offsetWidth;
      top = above ? rect.top - menu.offsetHeight - 6 : rect.bottom + 6;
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
      if (popup && e.button === 0 && anchor?.contains(e.target as Node)) return; // The trigger toggles its own popup on click.
      close();
      if (
        e.target instanceof Element &&
        e.target.closest(".live-controls,.stage-nav")
      )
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
      if (!picker) e.stopImmediatePropagation();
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
    picker && choices.find((b) => b.getAttribute("aria-checked") === "true");
  if (selected) selected.focus();
  else choices[0]?.focus({ preventScroll: true });
  return close;
}

// Preserve a real DOM selection while the menu owns focus. Ignore any
// unrelated selection elsewhere in the window (for example, speaker notes).
export function selectionItems(
  e: MouseEvent,
  t: (key: string) => string,
  notice: (message: string) => void,
): Item[] {
  const selection = getSelection();
  const target = e.target;
  if (
    !selection?.rangeCount ||
    selection.isCollapsed ||
    !(target instanceof Element)
  )
    return [];
  const range = selection.getRangeAt(0).cloneRange();
  const text = range.toString();
  if (
    !text ||
    !range.intersectsNode(target) ||
    target.closest("input,textarea")
  )
    return [];
  const meta = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl+";
  return [
    {
      id: "copy",
      label: t("copy"),
      hint: meta + "C",
      run: async () => {
        if (
          !range.commonAncestorContainer.isConnected ||
          range.toString() !== text
        )
          return;
        selection.removeAllRanges();
        selection.addRange(range);
        try {
          if (document.execCommand("copy")) return;
          await navigator.clipboard.writeText(text);
        } catch {
          notice(t("clipboardShortcut") + " " + meta + "C");
        }
      },
    },
  ];
}

export function dialogNotice(dialog: HTMLDialogElement, msg: string) {
  if (!dialog.open) return;
  let status = dialog.querySelector<HTMLElement>(".edit-hint");
  if (!status) {
    status = document.createElement("p");
    status.setAttribute("role", "status");
    status.className = "edit-hint";
    dialog.append(status);
    dialog.addEventListener("close", () => status?.remove(), { once: true });
  }
  status.textContent = msg;
}

// A modal is in the browser's top layer. Mount its menu in the dialog, or
// the menu will be behind the modal and unreachable by keyboard or mouse.
export function editMenu(
  e: MouseEvent,
  t: (key: string) => string,
  notice: (message: string) => void,
) {
  const target = e.target instanceof Element ? e.target : null;
  const dialog =
    target?.closest<HTMLDialogElement>("dialog[open]") ??
    Array.from(document.querySelectorAll<HTMLDialogElement>("dialog[open]")).at(
      -1,
    );
  const host = dialog ?? document.body;
  const field = target?.closest<HTMLInputElement | HTMLTextAreaElement>(
    "textarea,input:not([type=range],[type=checkbox],[type=radio],[type=button],[type=submit],[type=file],[type=hidden])",
  );
  if (!dialog && !field) return false;
  const notify = (msg: string) =>
    dialog ? dialogNotice(dialog, msg) : notice(msg);
  const items: Item[] = field ? [] : selectionItems(e, t, notify);
  if (field && !field.disabled) {
    const { selectionStart: start, selectionEnd: end } = field;
    const restore = () => {
      field.focus({ preventScroll: true });
      if (start !== null && end !== null) field.setSelectionRange(start, end);
    };
    const readOnly = field.readOnly;
    const selected =
      start === null
        ? String(getSelection() ?? "")
        : field.value.substring(start, end ?? start);
    const meta = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl+";
    // Clipboard reads occur only on a direct, explicit Paste action. Some
    // browsers deny them on file: URLs. Leave the field and selection intact.
    const useKey = (key: string) =>
      notify(t("clipboardShortcut") + " " + meta + key);
    const edit = (
      id: string,
      key: string,
      run: () => void,
      disabled = false,
    ) => {
      items.push({
        id,
        label: t(id),
        hint: meta + key,
        disabled,
        run: () => {
          restore();
          run();
        },
      });
    };
    if (!readOnly)
      edit(
        "cutPage",
        "X",
        () => {
          if (!document.execCommand("cut")) useKey("X");
        },
        !selected,
      );
    edit(
      "copy",
      "C",
      () => {
        if (!document.execCommand("copy")) useKey("C");
      },
      !selected,
    );
    if (!readOnly)
      edit("paste", "V", async () => {
        const value = field.value;
        try {
          const text = await navigator.clipboard.readText();
          if (
            !field.isConnected ||
            field.value !== value ||
            document.activeElement !== field ||
            field.selectionStart !== start ||
            field.selectionEnd !== end
          )
            return;
          if (!document.execCommand("insertText", false, text)) useKey("V");
        } catch {
          useKey("V");
        }
      });
    edit("selectAll", "A", () => field.select(), !field.value);
  }
  if (dialog)
    items.push({
      id: "close",
      label: t("close"),
      hint: "Esc",
      group: items.length > 0,
      run: () => dialog.close(),
    });
  if (items.length) openMenu(e, items, t("editMenu"), host);
  else e.preventDefault();
  return true;
}

// A native select opens a separate OS popup that the player cannot style or
// localize. Keep the same menu and focus rules inside a modal as on the bar.
export function dialogPicker(
  parent: HTMLElement,
  label: string,
  change: (id: string) => void,
) {
  type Option = { id: string; label: string };
  const host = parent.closest("dialog")!;
  const button = document.createElement("button");
  button.className = "dialog-picker";
  button.type = "button";
  button.setAttribute("aria-haspopup", "menu");
  button.setAttribute("aria-expanded", "false");
  const caption = document.createElement("span");
  button.append(caption);
  parent.append(button);
  let options: Option[] = [];
  let close: (() => void) | undefined;
  function update(value: string, rows?: Option[]) {
    if (rows) options = rows;
    const option = options.find((r) => r.id === value);
    const text = option?.label || label;
    button.disabled = !options.length;
    button.value = option?.id ?? "";
    caption.textContent = text;
    button.title = text;
    button.setAttribute("aria-label", option ? label + " · " + text : label);
  }
  function open(event: MouseEvent) {
    event.preventDefault();
    event.stopPropagation();
    if (close) return close();
    if (!options.length) return;
    button.focus({ preventScroll: true });
    button.setAttribute("aria-expanded", "true");
    close = openMenu(
      event,
      options.map(({ id, label }) => ({
        id,
        label,
        checked: id === button.value,
        run: () => {
          if (id === button.value) return;
          update(id);
          change(id);
        },
      })),
      label,
      host,
      {
        anchor: button,
        kind: "picker",
        onClose: () => {
          button.setAttribute("aria-expanded", "false");
          close = undefined;
        },
      },
    );
  }
  button.onclick = button.oncontextmenu = open;
  button.onkeydown = (e) => {
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.stopPropagation();
    e.preventDefault();
    button.click();
  };
  return { button, update };
}

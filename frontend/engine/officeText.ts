import type { Obj } from "./plan";

const number = (n?: string) => parseFloat(n || "") || 0;
const sides = ["Left", "Top", "Right", "Bottom"];
function insets(css: CSSStyleDeclaration, cell: boolean) {
  return sides.map(
    (side) =>
      number((css as unknown as Obj)["padding" + side]) +
      (cell ? 0 : number((css as unknown as Obj)["border" + side + "Width"])),
  );
}
export function runStyle(el: Element, text: string) {
  const st = getComputedStyle(el);
  return {
    text,
    family: st.fontFamily,
    color: st.color,
    size: number(st.fontSize),
    spacing: number(st.letterSpacing),
    bold: number(st.fontWeight) >= 600,
    italic: st.fontStyle.startsWith("italic"),
    underline: st.textDecorationLine.includes("underline") || !!el.closest("u"),
    strike:
      st.textDecorationLine.includes("line-through") || !!el.closest("s,del"),
    baseline:
      el.closest("sup")?.tagName === "SUP" || st.verticalAlign === "super"
        ? 0.32
        : el.closest("sub") || st.verticalAlign === "sub"
          ? -0.22
          : 0,
  };
}

// Walk the sanitized *rendered* tree, preserving run boundaries. Appearance
// mode records actual line breaks but never emits per-character shapes.
export function officeText(
  root: HTMLElement,
  outer: HTMLElement,
  layout: boolean,
  cell = false,
) {
  const style = getComputedStyle(outer);
  const paragraphs: Obj[] = [];
  let current: Obj | undefined;
  let previous: DOMRect | undefined;
  const paragraph = (el: HTMLElement) => {
    const st = getComputedStyle(el);
    const item = el.closest("li");
    const p = {
      runs: [] as Obj[],
      align: st.textAlign,
      lineHeight: number(st.lineHeight) / (number(st.fontSize) || 1) || 1.2,
      before: el === root ? 0 : number(st.marginTop),
      after: el === root ? 0 : number(st.marginBottom),
      bullet: item
        ? item.parentElement?.tagName === "OL"
          ? "number"
          : "bullet"
        : "",
      level: 0,
    };
    if (item) {
      let ancestor = item.parentElement?.closest("li");
      while (ancestor) {
        p.level++;
        ancestor = ancestor.parentElement?.closest("li");
      }
    }
    paragraphs.push(p);
    previous = undefined;
    return (current = p);
  };
  const br = () => {
    (current || paragraph(root)).runs.push({ break: true });
    previous = undefined;
  };
  const range = document.createRange();
  const insert = (node: Text) => {
    const owner = node.parentElement!;
    const st = getComputedStyle(owner);
    const raw = node.data;
    if (!raw || (!current && !raw.trim() && !st.whiteSpace.startsWith("pre")))
      return;
    const p = current || paragraph(root);
    const style = runStyle(owner, "");
    const push = (text: string) => {
      if (text) p.runs.push({ ...style, text });
    };
    if (!layout) {
      const pieces = st.whiteSpace.startsWith("pre")
        ? raw.split(/\r?\n/)
        : [raw.replace(/[\r\n\t ]+/g, " ")];
      pieces.forEach((part, j) => {
        if (j) br();
        push(part);
      });
      return;
    }
    const explicit = st.whiteSpace.startsWith("pre");
    let offset = 0,
      run = "";
    for (const char of raw) {
      range.setStart(node, offset);
      offset += char.length;
      range.setEnd(node, offset);
      if (char === "\n" && explicit) {
        push(run);
        run = "";
        br();
        continue;
      }
      const rect = range.getBoundingClientRect();
      if (rect.height > 0 && rect.width > 0) {
        if (
          previous &&
          rect.top >=
            previous.bottom - 0.15 * Math.min(previous.height, rect.height)
        ) {
          push(run);
          run = "";
          br();
        }
        previous = rect;
      }
      run += char;
    }
    push(run);
  };
  const walk = (element: HTMLElement) => {
    const st = getComputedStyle(element);
    if (st.display === "none" || number(st.opacity) === 0) return;
    if (element.tagName === "BR") {
      br();
      return;
    }
    const block =
      element !== root &&
      /^(P|H[1-6]|LI|DIV|PRE|BLOCKQUOTE)$/.test(element.tagName);
    if (block) {
      if (
        element.tagName === "P" &&
        element.parentElement?.tagName === "LI" &&
        current &&
        !current.runs.length
      )
        paragraphs.pop();
      paragraph(element);
    }
    for (const child of element.childNodes) {
      if (child instanceof Text) insert(child);
      else if (child instanceof HTMLElement) walk(child);
    }
    if (block) {
      current = undefined;
      previous = undefined;
    }
  };
  walk(root);
  return {
    paragraphs,
    insets: insets(style, cell),
    vertical: cell ? style.verticalAlign : style.alignItems,
    noWrap: layout || style.whiteSpace === "nowrap",
  };
}
export function officeTable(table: HTMLTableElement, layout: boolean) {
  const rows = Array.from(table.rows),
    cols = Array.from(table.querySelectorAll("col"));
  if (!rows.length || !cols.length || rows.length * cols.length > 20000) return;
  const widths = cols.map((c) => c.getBoundingClientRect().width);
  const heights = rows.map((row) => row.getBoundingClientRect().height);
  const cells: Obj[] = [],
    occupied = rows.map(() => new Set<number>());
  for (const [r, row] of rows.entries()) {
    let c = 0;
    for (const el of row.cells) {
      while (occupied[r].has(c)) c++;
      for (let y = r; y < r + el.rowSpan; y++)
        for (let x = c; x < c + el.colSpan; x++) occupied[y]?.add(x);
      const st = getComputedStyle(el);
      const borders = ["Left", "Right", "Top", "Bottom"].map(
        (v) => (st as unknown as Obj)["border" + v + "Color"],
      );
      const weights = ["Left", "Right", "Top", "Bottom"].map((v) =>
        number((st as unknown as Obj)["border" + v + "Width"]),
      );
      const background = [el, row, table]
        .map((n) => getComputedStyle(n).backgroundColor)
        .find((v) => v !== "rgba(0, 0, 0, 0)");
      cells.push({
        row: r,
        column: c,
        rows: el.rowSpan,
        cols: el.colSpan,
        fill: background || "transparent",
        borders,
        weights,
        text: officeText(el, el, layout, true),
      });
      c += el.colSpan;
    }
  }
  return { cells, widths, heights };
}

// Measurements use the same computed styles and width as the displayed
// face. A detached duplicate removes page/device scale and 3-D transforms.
export function withLogicalBox<T>(
  outer: HTMLElement,
  read: (box: HTMLElement, face: HTMLElement) => T,
) {
  const box = outer.cloneNode(true) as HTMLElement;
  box.style.cssText +=
    ";transform:none!important;position:fixed!important;left:-100000px!important;top:0!important;pointer-events:none!important";
  const canvas = outer.parentElement!.cloneNode(false) as HTMLElement;
  canvas.style.cssText +=
    ";position:fixed!important;left:-100000px!important;top:0!important;transform:none!important;visibility:hidden!important;display:block!important";
  canvas.append(box);
  document.body.append(canvas);
  try {
    return read(box, box.firstElementChild as HTMLElement);
  } finally {
    canvas.remove();
  }
}

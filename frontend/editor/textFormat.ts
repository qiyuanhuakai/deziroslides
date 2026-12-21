import type { Editor } from "@tiptap/core";
import type { Mark } from "@tiptap/pm/model";
import type { Obj } from "../engine/plan";
import { sanitize } from "../engine/content";

type Format = { size: number | null; color: string | null };

let context: CanvasRenderingContext2D | null;
function ink(value: string | undefined, fallback = "#17223b"): string {
  if (!value || /^(?:inherit|unset|currentcolor)$/i.test(value))
    return fallback;
  const color = value.trim().toLowerCase();
  if (/^#[a-f\d]{6}$/.test(color)) return color;
  if (!CSS.supports("color", color)) return fallback;
  // Browser serialization makes #abc, #aabbcc and rgb(170,187,204)
  // comparable while retaining different alpha values as distinct inks.
  context ??= document.createElement("canvas").getContext("2d");
  if (!context) return color;
  context.fillStyle = fallback;
  context.fillStyle = color;
  return context.fillStyle;
}

function px(value: unknown, parent: number): number {
  const match = /^(\d*\.?\d+)(px|pt|em|rem|%)$/i.exec(String(value).trim());
  if (!match) return parent;
  const scale = {
    px: 1,
    pt: 4 / 3,
    em: parent,
    rem: 16,
    "%": parent / 100,
  } as Obj;
  return Math.round(+match[1] * scale[match[2].toLowerCase()] * 1e6) / 1e6;
}

// A caret uses the pending marks for the next character. A range uses only
// the runs that it intersects, resolving each property independently.
export function selectionFormat(
  editor: Editor | null,
  style: Obj = {},
): Format {
  const size = style.fontSize ?? 26,
    color = ink(style.color);
  if (!editor) return { size, color };
  const { doc, selection, storedMarks } = editor.state;
  const { empty, $from, from, to } = selection;
  let result: Format | undefined;
  function add(marks: readonly Mark[], block: Obj) {
    const attrs = marks.find((mark) => mark.type.name === "textStyle")?.attrs;
    const fontSize = px(attrs?.fontSize, px(block["block-font-size"], size));
    const textColor = ink(attrs?.color, ink(block["block-color"], color));
    if (!result) result = { size: fontSize, color: textColor };
    else {
      if (fontSize !== result.size) result.size = null;
      if (textColor !== result.color) result.color = null;
    }
  }
  if (!empty) {
    doc.nodesBetween(from, to, (node, pos, parent) => {
      if (node.isText && parent) {
        const selected = node.text?.slice(Math.max(from - pos, 0), to - pos);
        if (selected?.trim()) add(node.marks, parent.attrs);
      }
      return result?.size !== null || result?.color !== null;
    });
  }
  if (!result) add(storedMarks ?? $from.marks(), $from.parent.attrs);
  return result ?? { size, color };
}

// The floating object toolbar is also available before inline editing starts.
export function objectColor(objects: Obj[]): string | null {
  let current: string | undefined;
  for (const obj of objects) {
    const base = ink(obj.style?.color);
    const raw = obj["x-kind"] ? "" : (obj.content ?? obj.text ?? "");
    let hasText = false;
    if (typeof raw === "string" && /color\s*:/i.test(raw)) {
      const template = document.createElement("template");
      template.innerHTML = sanitize(raw);
      const walk = document.createTreeWalker(
        template.content,
        NodeFilter.SHOW_TEXT,
      );
      while (walk.nextNode()) {
        if (!walk.currentNode.textContent?.trim()) continue;
        hasText = true;
        let color = base;
        for (
          let el = walk.currentNode.parentElement;
          el;
          el = el.parentElement
        ) {
          if (
            el.style.color &&
            !/^(inherit|unset|currentcolor)$/i.test(el.style.color)
          ) {
            color = ink(el.style.color, base);
            break;
          }
        }
        current ??= color;
        if (current !== color) return null;
      }
    }
    if (!hasText) {
      current ??= base;
      if (current !== base) return null;
    }
  }
  return current ?? "#17223b";
}

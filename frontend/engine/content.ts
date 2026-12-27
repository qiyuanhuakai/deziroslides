import DOMPurify from "dompurify";
import MarkdownIt from "markdown-it";
import katex from "katex";
import { inlineMath } from "./formula";
import "katex/dist/katex.min.css";
const md = new MarkdownIt("commonmark", { html: false, linkify: false });
const tags = [
  "b",
  "i",
  "strong",
  "u",
  "s",
  "em",
  "code",
  "span",
  "p",
  "br",
  "sub",
  "sup",
  "pre",
  "blockquote",
  "ol",
  "ul",
  "li",
  "h1",
  "h2",
  "h3",
  "h4",
  "h5",
  "hr",
  "img",
  "mark",
  "a",
];
const allowed = new Set([
  "color",
  "background-color",
  "font-size",
  "font-weight",
  "font-family",
  "font-style",
  "text-decoration",
  "text-align",
  "letter-spacing",
  "line-height",
  "margin-bottom",
  "vertical-align",
]);
DOMPurify.addHook("uponSanitizeAttribute", (_node, attr) => {
  if (attr.attrName === "href" && !/^https:\/\/[^\s\\]+$/i.test(attr.attrValue))
    attr.keepAttr = false;
  if (attr.attrName === "style") {
    attr.attrValue = attr.attrValue
      .split(";")
      .filter((part) => {
        const [name, v] = part.split(":");
        if (name.trim().toLowerCase() === "text-wrap")
          return !!v && /^(?:balance|wrap|pretty)$/i.test(v.trim());
        if (name.trim().toLowerCase() === "margin-bottom")
          return !!v && /^(?:0|\d{1,3}(?:\.\d+)?px)$/i.test(v.trim());
        return (
          allowed.has(name.trim().toLowerCase()) &&
          v &&
          !/url|var\s*\(|expression|[\\@{}]/i.test(v)
        );
      })
      .join(";");
  }
  if (
    attr.attrName === "src" &&
    !/^data:image\/(png|jpeg|webp);base64,[A-Za-z0-9+/=\s]+$/i.test(
      attr.attrValue,
    )
  )
    attr.keepAttr = false;
});
export function sanitize(text: string) {
  return DOMPurify.sanitize(text, {
    ALLOWED_TAGS: tags,
    ALLOWED_ATTR: ["style", "src", "alt", "width", "height", "href"],
    ALLOW_DATA_ATTR: false,
    ALLOW_ARIA_ATTR: false,
  });
}
export function fromMarkdown(text: string) {
  return sanitize(md.render(text));
}
export function rich(text: string, markdown = false, typst = false) {
  const safe = sanitize(markdown ? md.render(text) : text);
  if (!safe.includes("$")) return safe;
  const node = document.createElement("div");
  node.innerHTML = safe;
  const walk = document.createTreeWalker(node, NodeFilter.SHOW_TEXT),
    nodes: Text[] = [];
  while (walk.nextNode()) nodes.push(walk.currentNode as Text);
  for (const n of nodes) {
    if (n.parentElement?.closest("pre,code")) continue;
    const parts = n.data.split(/(\$\$[^$]+\$\$|\$[^$\n]+\$)/g);
    if (parts.length <= 1) continue;
    n.replaceWith(
      ...parts.map((x, i) => {
        if (!(i % 2)) return document.createTextNode(x);
        const el = document.createElement("span"),
          dbl = x.startsWith("$$");
        const body = x.slice(dbl ? 2 : 1, dbl ? -2 : -1);
        try {
          katex.render(inlineMath(body, dbl, typst), el, {
            throwOnError: typst || /^\s*typst\s*:/i.test(body),
            trust: false,
            displayMode: dbl,
            maxExpand: 300,
            maxSize: 10,
            output: "html",
          });
        } catch {
          return document.createTextNode(x);
        }
        return el;
      }),
    );
  }
  return node.innerHTML;
}
// Text node offsets are UTF-16 positions. Explicit line breaks consume
// exactly one unit, including a boundary between adjacent paragraphs.
export function textRange(el: HTMLElement, [a, b]: number[]) {
  const iter = document.createTreeWalker(
    el,
    NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT,
  );
  let offset = 0,
    started = false;
  const range = document.createRange();
  while (iter.nextNode()) {
    const n = iter.currentNode;
    if (n instanceof HTMLElement) {
      if (
        n.tagName === "BR" ||
        (n.tagName === "P" && n.previousElementSibling?.tagName === "P")
      )
        offset++;
      continue;
    }
    const end = offset + (n.textContent?.length ?? 0);
    if (!started && a < end) {
      range.setStart(n, Math.max(0, a - offset));
      started = true;
    }
    if (started && b <= end) {
      range.setEnd(n, Math.max(0, b - offset));
      return range;
    }
    offset = end;
  }
  return null;
}
export async function settle(el: HTMLElement) {
  await document.fonts.ready;
  await Promise.all(
    [...el.querySelectorAll("img")].map((i) => i.decode().catch(() => {})),
  );
  await new Promise<void>((done) =>
    requestAnimationFrame(() => requestAnimationFrame(() => done())),
  );
}

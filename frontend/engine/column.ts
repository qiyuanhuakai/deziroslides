import { rich } from "./content";
import type { Scene } from "./scene";

export function styleColumn(
  cell: HTMLElement,
  background: string,
  accent?: string,
) {
  const rgb = /^#([0-9a-f]{6})$/i.exec(background)?.[1];
  const n = rgb ? parseInt(rgb, 16) : 0xffffff;
  const dark =
    ((n >> 16) * 299 + ((n >> 8) & 255) * 587 + (n & 255) * 114) / 1000 < 135;
  cell.classList.add("adaptive-column");
  cell.classList.toggle("dark-column", dark);
  if (rgb) cell.style.backgroundColor = "#" + rgb;
  if (accent && /^#[0-9a-f]{6}$/i.test(accent))
    cell.style.setProperty("--lane", accent);
}
function textBox(host: HTMLElement, cls: string) {
  const el = document.createElement("div");
  el.className = cls;
  host.append(el);
  return el;
}
function text(el: HTMLElement, value: string) {
  if (el.textContent !== value) el.textContent = value;
}
// Preserve author-inserted breaks between words when the available width
// changes. textContent alone would concatenate adjacent paragraphs.
function words(el?: HTMLElement): string {
  if (!el) return "";
  const visit = (n: Node): string => {
    if (n.nodeType === Node.TEXT_NODE) return n.nodeValue ?? "";
    if (n.nodeName === "BR") return " ";
    return (
      [...n.childNodes].map(visit).join("") +
      (/^(P|LI|DIV|H[1-6])$/.test(n.nodeName) ? " " : "")
    );
  };
  return visit(el)
    .trim()
    .replace(/\s+/g, " ")
    .replace(/([\u3400-\u9fff]) (?=[\u3400-\u9fff])/g, "$1");
}
// A narrow column is a second layout of the same slide. Only the selected
// region is scaled down. Reflow public roles as live text.
export class ColumnText {
  private readonly title: HTMLElement;
  private readonly topic: HTMLElement;
  private readonly body: HTMLElement;
  private readonly caption: HTMLElement;
  private readonly root: HTMLElement;
  private token = "";
  private source = "";
  constructor(cell: HTMLElement, head: number, top: number, bottom: number) {
    this.root = textBox(cell, "column-text");
    const intro = textBox(this.root, "column-intro");
    Object.assign(intro.style, { top: head + "px", height: top - head + "px" });
    this.topic = textBox(intro, "column-topic");
    this.title = textBox(intro, "column-title");
    const end = textBox(this.root, "column-end");
    end.style.top = bottom + "px";
    this.body = textBox(end, "column-body");
    this.caption = textBox(end, "column-caption");
  }
  update(scene: Scene, roles: [string, string][], step: number) {
    const src = JSON.stringify([roles, step]);
    if (src === this.source) return;
    this.source = src;
    const fragment = document.createElement("span");
    const lines = roles.map(([kind, raw]) => {
      fragment.innerHTML = rich(raw);
      return { kind, content: words(fragment) };
    });
    const pick = (role: string) =>
      lines.find((item) => item.kind === role)?.content ?? "";
    const title =
      pick("Title") || scene.deck.plan.document.steps[step - 1]?.title || "";
    const topic = pick("Heading"),
      caption = pick("Caption"),
      body = lines
        .filter((item) => item.kind === "Body")
        .map((item) => item.content);
    const token = JSON.stringify([title, topic, body, caption]);
    if (token === this.token) return;
    this.token = token;
    text(this.title, title);
    text(this.topic, topic);
    text(this.caption, caption);
    this.body.replaceChildren();
    for (const line of body) text(textBox(this.body, "column-line"), line);
    for (const el of [this.title, this.body, this.caption]) {
      el.style.removeProperty("font-size");
      if (!el.clientWidth) continue;
      const max = parseFloat(getComputedStyle(el).fontSize);
      // Measure only on content changes. Do not force layout every animation tick.
      for (
        let fs = max;
        fs >= max * 0.67 &&
        (el.scrollHeight > el.clientHeight + 1 ||
          el.scrollWidth > el.clientWidth + 1);
        fs -= 0.5
      )
        el.style.fontSize = fs - 0.5 + "px";
    }
  }
}

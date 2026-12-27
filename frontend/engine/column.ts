import type { Obj, State } from "./plan";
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
  private last?: State;
  private layers = "";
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
  update(
    scene: Scene,
    state: State,
    step: number,
    layers?: Record<string, boolean>,
  ) {
    const visible = JSON.stringify(layers ?? {});
    if (state === this.last && this.layers === visible) return;
    this.last = state;
    this.layers = visible;
    const fragment = document.createElement("span");
    const parts = new Map<string, { y: number; a: number; text: string }[]>();
    for (const key of state.order) {
      const o = state.elements[key];
      const role = o["x-role"];
      if (!role || !["Title", "Heading", "Body", "Caption"].includes(role))
        continue;
      let opacity = 1;
      for (
        let item: Obj | undefined = o;
        item;
        item =
          item.parentId && Object.hasOwn(state.elements, item.parentId)
            ? state.elements[item.parentId]
            : undefined
      ) {
        if (item.visible === false || layers?.[item["x-layerId"]] === false) {
          opacity = 0;
          break;
        }
        opacity *= item.opacity ?? 1;
      }
      if (opacity <= 0) continue;
      const markdown = o["x-kind"] === "markdown";
      const raw = markdown ? o["x-source"] : (o.content ?? o.text);
      if (!raw || typeof raw !== "string") continue;
      fragment.innerHTML = rich(raw, markdown, o.style?.mathSyntax === "typst");
      const content = words(fragment);
      if (!content) continue;
      const a = parts.get(role) ?? [];
      a.push({ y: o.y, a: opacity, text: content });
      parts.set(role, a);
    }
    const strongest = (role: string) =>
      parts.get(role)?.sort((a, b) => b.a - a.a)[0]?.text ?? "";
    const title =
      strongest("Title") ||
      scene.deck.plan.document.steps[step - 1]?.title ||
      "";
    const topic = strongest("Heading");
    const caption = strongest("Caption");
    const body = (parts.get("Body") ?? [])
      .sort((a, b) => a.y - b.y)
      .map((p) => p.text);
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

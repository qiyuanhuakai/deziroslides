import "@fontsource/stix-two-math";
import { invoke } from "./wasm";

// Keep native MathML in the accessibility tree. The only markup that enters
// this container is Presentation MathML serialized by the Go math parser.
export function math(
  el: HTMLElement,
  source: string,
  display: boolean,
  typst: boolean,
) {
  const markup = invoke<string>("math", 0, { source, display, typst });
  const wrap = document.createElement("span");
  wrap.className = "dzs-math";
  const tree = new DOMParser().parseFromString(markup, "application/xml");
  const node = tree.documentElement;
  if (
    node.localName !== "math" ||
    node.namespaceURI !== "http://www.w3.org/1998/Math/MathML"
  )
    throw Error("MATH_INVALID");
  wrap.append(document.importNode(node, true));
  if (display) {
    const line = document.createElement("span");
    line.className = "dzs-math-display";
    line.append(wrap);
    el.replaceChildren(line);
  } else el.replaceChildren(wrap);
}

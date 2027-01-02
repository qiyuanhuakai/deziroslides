import "@fontsource/stix-two-math";
import { invoke } from "./wasm";
import { firstFormula, type Formula } from "./mathSource";
import type { Plan } from "./plan";

// One detached formula per document, consumed on first use. Initializing
// the parser, XML machinery and local math font inside a display callback
// otherwise stalls the first animated equation.
let prepared: (Formula & { node: Element }) | undefined;
export function prepareMath(plan: Plan) {
  prepared = undefined;
  const f = firstFormula(plan);
  if (!f) return;
  void document.fonts.load('20px "STIX Two Math"', "x∑").catch(() => {});
  try {
    prepared = { ...f, node: parseMath(f.source, f.display, f.typst) };
  } catch {
    // The renderer reports any error when it reaches the actual object.
  }
}

// Keep native MathML in the accessibility tree. The only markup that enters
// this container is Presentation MathML serialized by the Go math parser.
function parseMath(source: string, display: boolean, typst: boolean) {
  const markup = invoke<string>("math", 0, { source, display, typst });
  const tree = new DOMParser().parseFromString(markup, "application/xml");
  const node = tree.documentElement;
  if (
    node.localName !== "math" ||
    node.namespaceURI !== "http://www.w3.org/1998/Math/MathML"
  )
    throw Error("MATH_INVALID");
  return document.importNode(node, true);
}

export function math(
  el: HTMLElement,
  source: string,
  display: boolean,
  typst: boolean,
) {
  const wrap = document.createElement("span");
  wrap.className = "dzs-math";
  if (
    prepared &&
    source === prepared.source &&
    display === prepared.display &&
    typst === prepared.typst
  ) {
    wrap.append(prepared.node);
    prepared = undefined;
  } else {
    wrap.append(parseMath(source, display, typst));
  }
  if (display) {
    const line = document.createElement("span");
    line.className = "dzs-math-display";
    line.append(wrap);
    el.replaceChildren(line);
  } else el.replaceChildren(wrap);
}

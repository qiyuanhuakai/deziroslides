import { typst2tex } from "tex2typst";

// Formula input is data. There is deliberately no Typst document evaluator,
// package loader, scripting environment or access to the host filesystem.
export class MathSyntaxError extends Error {
  constructor(
    msg: string,
    readonly position: number,
    readonly length = 1,
  ) {
    super(msg);
  }
}
// The converter passes quoted text through literally. Quote it for TeX
// after parsing so punctuation like "&" never becomes a column break.
function quotedText(value: string) {
  const text = value.replace(
    /\\(["\\nrt])/g,
    (_, c: string) =>
      (({ n: " ", r: " ", t: " " }) as Record<string, string>)[c] ?? c,
  );
  return text.replace(
    /[\\&%$#_{}~^]/g,
    (c) =>
      (
        ({
          "\\": "\\textbackslash{}",
          "^": "\\textasciicircum{}",
          "~": "\\textasciitilde{}",
        }) as Record<string, string>
      )[c] ?? "\\" + c,
  );
}
export function typstMath(raw: string, display: boolean): string {
  if (raw.length > 8192)
    throw new MathSyntaxError("Typst math is limited to 8192 characters", 8192);
  let src = raw.trim();
  let left = raw.length - raw.trimStart().length;
  if (src.startsWith("$") && src.endsWith("$") && src.length >= 2) {
    src = src.slice(1, -1);
    left++;
  }
  const fail = (why: string, index: number, length = 1): never => {
    throw new MathSyntaxError(why, left + Math.max(0, index), length);
  };
  if (!src.trim()) fail("Empty Typst formula", 0);
  const stack: number[] = [];
  const close: Record<string, string> = { "(": ")", "[": "]", "{": "}" };
  let quoted = -1;
  let last = -1;
  let scripts = 0;
  for (let i = 0; i < src.length; i++) {
    const c = src[i];
    if (quoted >= 0) {
      if (c === "\\") i++;
      else if (c === '"') {
        quoted = -1;
        last = i;
      }
      continue;
    }
    if (c === '"') {
      quoted = i;
      continue;
    }
    if (/\s/.test(c)) continue;
    if (c === "#") fail("Typst code is not supported in math", i);
    if (c === "$") fail("Unexpected math delimiter", i);
    if (c === "/" && ["/", "*"].includes(src[i + 1]))
      fail("Comments are not supported in math", i, 2);
    if (c === "\\") {
      if (src[i + 1] && /[\[\]{}()$#"/\\]/.test(src[i + 1])) i++;
      last = i;
      continue;
    }
    if (c in close) {
      if (stack.length >= 48) fail("Formula nesting limit", i);
      stack.push(i);
    } else if (")]}".includes(c)) {
      const pos = stack.pop();
      if (pos === undefined || close[src[pos]] !== c)
        fail("Unmatched delimiter", i);
    }
    if (
      (")]},;".includes(c) || c === "/") &&
      last >= 0 &&
      "/^_".includes(src[last])
    )
      fail("Missing operand", last);
    if ("/^_".includes(c)) {
      if (c === "/" && (last < 0 || "([{,;".includes(src[last])))
        fail("Missing numerator", i);
      if (++scripts > 400) fail("Too many attachments or fractions", i);
    }
    last = i;
  }
  if (quoted >= 0) fail("Unclosed string", quoted);
  if (stack.length) fail("Unclosed delimiter", stack[stack.length - 1]);
  if (last >= 0 && "/^_".includes(src[last])) fail("Missing operand", last);
  try {
    let key = "DzsQuote";
    while (src.includes(key)) key += "Q";
    const values: string[] = [];
    const protectedSource = src.replace(
      /"((?:[^"\\]|\\.)*)"/g,
      (_, s: string) => {
        values.push(quotedText(s));
        return '"' + key + (values.length - 1) + 'Z"';
      },
    );
    let tex = typst2tex(protectedSource, { blockMathMode: display });
    if (values.length)
      tex = tex.replace(
        new RegExp(key + "([0-9]+)Z", "g"),
        (_, i: string) => values[Number(i)],
      );
    if (!tex.trim() || tex.length > 65536)
      fail("Invalid or oversized Typst formula", 0);
    return tex.trim();
  } catch (err) {
    if (err instanceof MathSyntaxError) throw err;
    throw new MathSyntaxError(
      err instanceof Error ? err.message : "Invalid Typst math",
      left,
      Math.max(1, src.length),
    );
  }
}

export function inlineMath(body: string, display: boolean, typst = false) {
  const prefix = /^\s*(typst|latex)\s*:/i.exec(body);
  if (prefix) {
    typst = prefix[1].toLowerCase() === "typst";
    body = body.slice(prefix[0].length);
  }
  return typst ? typstMath(body, display) : body;
}

// KaTeX reports a UTF-16 offset in the translated expression. Relocate a
// failed identifier in the original source when possible, never highlight
// that offset in the unrelated Typst string.
export function formulaProblem(
  err: unknown,
  text: string,
  tex: string,
  typst: boolean,
) {
  const e = err as { position?: number; length?: number; message?: string };
  let i = e.position ?? text.length,
    size = e.length ?? 1;
  if (typst && !(err instanceof MathSyntaxError)) {
    const symbol = tex.slice(i, i + size).replace(/^\\/, "");
    const match = symbol ? text.indexOf(symbol) : -1;
    i = Math.max(0, match);
    size = match >= 0 ? symbol.length : Math.min(72, text.length);
  }
  return {
    reason: (e.message ?? "Invalid formula")
      .replace(/^KaTeX parse error: /, "")
      .split(/ at (?:position|end of input)/)[0]
      .slice(0, 220),
    offset: Array.from(text.slice(0, i)).length,
    token: text.slice(i, i + Math.min(72, size)),
  };
}

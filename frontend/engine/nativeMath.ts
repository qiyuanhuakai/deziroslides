import katex from "katex";

// The parser and limits follow the standalone player. MyGo lays out the
// resulting MathML natively, including fractions, scripts and matrices.
export function bind() {
  return (text: string, display: boolean) => {
    try {
      return katex.renderToString(text, {
        displayMode: display,
        output: "mathml",
        throwOnError: true,
        strict: "ignore",
        trust: false,
        maxExpand: 400,
        maxSize: 12,
      });
    } catch (err) {
      const e = err as { position?: number; length?: number; message?: string };
      const i = e.position ?? text.length;
      return JSON.stringify({
        reason: (e.message ?? "Invalid formula")
          .replace(/^KaTeX parse error: /, "")
          .split(/ at (?:position|end of input)/)[0]
          .slice(0, 220),
        offset: Array.from(text.slice(0, i)).length,
        token: text.slice(i, i + Math.min(72, e.length ?? 1)),
      });
    }
  };
}

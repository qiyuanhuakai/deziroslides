import katex from "katex";
import { typstMath, formulaProblem } from "./formula";

// The parser and limits follow the standalone player. MyGo lays out the
// resulting MathML natively, including fractions, scripts and matrices.
export function bind() {
  return (text: string, display: boolean, typst = false) => {
    let tex = text;
    try {
      if (typst) tex = typstMath(text, display);
      return katex.renderToString(tex, {
        displayMode: display,
        output: "mathml",
        throwOnError: true,
        strict: "ignore",
        trust: false,
        maxExpand: 400,
        maxSize: 12,
      });
    } catch (err) {
      return JSON.stringify(formulaProblem(err, text, tex, typst));
    }
  };
}

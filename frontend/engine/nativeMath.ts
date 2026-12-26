import katex from "katex";

// The parser and limits follow the standalone player. MyGo lays out the
// resulting MathML natively, including fractions, scripts and matrices.
export function bind() {
  return (text: string, display: boolean) =>
    katex.renderToString(text, {
      displayMode: display,
      output: "mathml",
      throwOnError: true,
      strict: "ignore",
      trust: false,
      maxExpand: 400,
      maxSize: 12,
    });
}

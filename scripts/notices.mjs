import { readFileSync, writeFileSync, readdirSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { join } from "node:path";
const read = (p) => readFileSync(p, "utf8").trim().replaceAll("\r\n", "\n");
const fallback = {
  "@cfcs/core": "NAVER Corp.",
  "@egjs/component": "NAVER Corp.",
  "css-styled": "Daybrush",
  keycon: "Daybrush",
};
const notices = [];
// The application uses MITNC. SPDX MIT dependencies that omit a license
// file in their npm tarball still need the original MIT grant.
const go = (...a) => execFileSync("go", a, { encoding: "utf8" }).trim();
const mit = read("scripts/mit.txt");
function add(name, dir, author) {
  const file = readdirSync(dir).find((p) =>
    /^licen[sc]e(\.md|\.txt|-MIT\.txt)?$/i.test(p),
  );
  let text = file ? read(join(dir, file)) : "";
  if (!text && author) text = mit.replace("{author}", author);
  if (!text) throw Error("Missing license: " + name);
  notices.push(name + "\n" + "=".repeat(name.length) + "\n" + text);
}
add("Go " + go("env", "GOVERSION"), go("env", "GOROOT"));
for (const entry of JSON.parse(
  "[" + go("list", "-m", "-json", "all").replace(/}\s*\n\s*{/g, "},{") + "]",
)) {
  if (!entry.Main && read("go.mod").includes(entry.Path + " "))
    add(entry.Path + " " + entry.Version, entry.Dir);
}
for (const [key, p] of Object.entries(
  JSON.parse(read("frontend/package-lock.json")).packages,
)) {
  if (!key || p.dev) continue;
  const name = key.split("node_modules/").at(-1);
  add(name + " " + p.version, join("frontend", key), fallback[name]);
  if (name === "katex") {
    // The formula renderer is MIT. Its typefaces carry separate OFL
    // notices (OpenType name ID 13). Keep these in the offline HTML too.
    const fonts = readdirSync(join("frontend", key, "dist/fonts"))
      .filter((file) => file.endsWith(".ttf"))
      .map((file) => file.split("-")[0]);
    const reserved = [...new Set(fonts)].sort();
    if (!reserved.length || reserved.some((face) => !/^KaTeX_\w+$/.test(face)))
      throw Error("Review the bundled KaTeX font names");
    notices.push(
      [
        "KaTeX fonts",
        "===========",
        "Copyright (c) 2009-2010, Design Science, Inc. (<www.mathjax.org>)",
        "Copyright (c) 2014-2018 Khan Academy (<www.khanacademy.org>)",
        "Reserved Font Names: " + reserved.join(", "),
        "",
        "This Font Software is licensed under the SIL Open Font License, Version 1.1.",
        "https://openfontlicense.org/open-font-license-official-text/",
        "",
        read("scripts/ofl.txt"),
      ].join("\n"),
    );
  }
}
writeFileSync("THIRD_PARTY_NOTICES.txt", notices.join("\n\n") + "\n");

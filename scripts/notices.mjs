import { readFileSync, writeFileSync, readdirSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { join } from "node:path";
const read = (p) => readFileSync(p, "utf8").trim().replaceAll("\r\n", "\n");
const notices = [];
const go = (...a) => execFileSync("go", a, { encoding: "utf8" }).trim();
function add(name, dir) {
  const file = readdirSync(dir).find((p) =>
    /^licen[sc]e(\.md|\.txt|-MIT\.txt)?$/i.test(p),
  );
  const text = file ? read(join(dir, file)) : "";
  if (!text) throw Error("Missing license: " + name);
  notices.push(name + "\n" + "=".repeat(name.length) + "\n" + text);
}
add("Go " + go("env", "GOVERSION"), go("env", "GOROOT"));
const required = new Set(
  JSON.parse(go("mod", "edit", "-json")).Require.map((m) => m.Path),
);
for (const entry of JSON.parse(
  "[" + go("list", "-m", "-json", "all").replace(/}\s*\n\s*{/g, "},{") + "]",
)) {
  if (entry.Main || !required.has(entry.Path)) continue;
  // A host build can leave a dependency for another platform unextracted.
  // Read its license from the exact version selected by this module graph.
  const dir =
    entry.Dir ??
    JSON.parse(go("mod", "download", "-json", entry.Path + "@" + entry.Version))
      .Dir;
  if (!dir)
    throw Error(
      "Missing source directory for " + entry.Path + " " + entry.Version,
    );
  add(entry.Path + " " + entry.Version, dir);
  if (entry.Path === "github.com/MoeForge/moejs")
    notices.push(
      read(join(dir, "THIRD_PARTY_NOTICES")).replace(/[ \t]+$/gm, ""),
    );
}
for (const [key, p] of Object.entries(
  JSON.parse(read("frontend/package-lock.json")).packages,
)) {
  if (!key || p.dev) continue;
  const name = key.split("node_modules/").at(-1);
  add(name + " " + p.version, join("frontend", key));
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

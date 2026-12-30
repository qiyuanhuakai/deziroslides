import { readFileSync, writeFileSync, readdirSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { join } from "node:path";
const read = (p) =>
  readFileSync(p, "utf8")
    .trim()
    .replaceAll("\r\n", "\n")
    .replace(/[ \t]+$/gm, "");
const notices = [];
const go = (...a) => execFileSync("go", a, { encoding: "utf8" }).trim();
function add(name, dir) {
  const file = readdirSync(dir).find((p) =>
    /^licen[sc]e(\.md|\.txt|-MIT(?:\.txt)?)?$/i.test(p),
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
}
for (const [key, p] of Object.entries(
  JSON.parse(read("frontend/package-lock.json")).packages,
)) {
  if (!key || p.dev) continue;
  const name = key.split("node_modules/").at(-1);
  add(name + " " + p.version, join("frontend", key));
}
// Credit the Go port even though the original module is test-only now.
notices.push(
  "perfect-arrows (Go port)\n========================\n" +
    read("internal/engine/perfect-arrows.LICENSE"),
);
writeFileSync("THIRD_PARTY_NOTICES.txt", notices.join("\n\n") + "\n");

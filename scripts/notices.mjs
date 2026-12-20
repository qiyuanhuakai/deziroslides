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
function add(name, dir, author) {
  const file = readdirSync(dir).find((p) =>
    /^licen[sc]e(\.md|\.txt|-MIT\.txt)?$/i.test(p),
  );
  let text = file ? read(join(dir, file)) : "";
  if (!text && author)
    text = read("LICENSE").replace("2026 qiyuanhuakai", author);
  if (!text) throw Error("Missing license: " + name);
  notices.push(name + "\n" + "=".repeat(name.length) + "\n" + text);
}
const go = (...a) => execFileSync("go", a, { encoding: "utf8" }).trim();
add("Go " + go("env", "GOVERSION"), go("env", "GOROOT"));
for (const entry of JSON.parse(
  "[" + go("list", "-m", "-json", "all").replace(/}\s*\n\s*{/g, "},{") + "]",
)) {
  if (!entry.Main && entry.Dir && read("go.mod").includes(entry.Path + " "))
    add(entry.Path + " " + entry.Version, entry.Dir);
}
for (const [key, p] of Object.entries(
  JSON.parse(read("frontend/package-lock.json")).packages,
)) {
  if (!key || p.dev) continue;
  const name = key.split("node_modules/").at(-1);
  add(name + " " + p.version, join("frontend", key), fallback[name]);
}
writeFileSync("THIRD_PARTY_NOTICES.txt", notices.join("\n\n") + "\n");

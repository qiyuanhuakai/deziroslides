// Seal exactly the public release assets and verify the downloaded copies.
// Never follow filenames from a downloaded checksum list.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { lstatSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";

const [mode, version, directory, verifier = "build/package"] =
  process.argv.slice(2);
if (
  !["seal", "verify"].includes(mode) ||
  !/^\d+\.\d+\.\d+(?:-rc\.[1-9]\d{0,3})?$/.test(version) ||
  !directory
)
  throw Error(
    "usage: node packaging/release.mjs seal|verify VERSION DIRECTORY [PATH_TO_VERIFIER]",
  );

const targets = [
  "linux-amd64",
  "linux-arm64",
  "windows-amd64",
  "windows-arm64",
];
const names = [
  "traversal.deziro.json",
  "route.deziro.json",
  "explore.deziro.json",
  "geometry.deziro.json",
  "traversal.dzs",
  "route.dzs",
  "geometry.dzs",
  "explore.dzs",
  "minimal.dzs",
  "minimal.dzst",
  "minimal.dzss",
  "DeziroSlides-demo.html",
  "DeziroSlides-report.html",
  "sine.dzs",
  "waves.dzs",
  "sort.dzs",
  "sortCompare.dzs",
  "linear.dzs",
  "tangent.dzs",
  "rearrange.dzs",
  "contours.dzs",
  "gridRule.dzs",
  "spring.dzs",
  "vortex.dzs",
  "layers.dzs",
  "DeziroSlides-sine.html",
  "DeziroSlides-spring.html",
];
// The first three 0.5 candidates shipped the demo exports only.
const standalone = "DeziroSlides.html";
if (mode === "seal" || !/^0\.5\.0-rc\.[123]$/.test(version))
  names.push(standalone);
// Older releases predate the separate, independently verified package index.
const withPackages =
  mode === "seal" || !/^0\.(?:[0-4]\.|5\.0-rc\.(?:[1-9]|1[01])$)/.test(version);
if (withPackages) {
  const entries = readFileSync("packaging/packages.txt", "utf8").trim().split(/\r?\n/);
  names.push("packages.json", ...entries.map((line) => line.trim().split(/\s+/)[1] + ".dzsp"));
}
const payload = (target) => `DeziroSlides-${version}-${target}`;
for (const target of targets) {
  names.push(
    payload(target) + (target.startsWith("windows-") ? "-setup.exe" : ".deb"),
    payload(target) + ".update",
    `update-${target}.json`,
  );
}
const expected = mode === "verify" ? names.concat("SHA256SUMS") : names.slice();
const actual = readdirSync(directory);
if (
  expected.length !== actual.length ||
  expected.some((name) => !actual.includes(name))
)
  throw Error("release directory has missing or unexpected files");
const path = (name) => join(directory, name);
for (const name of expected) {
  const entry = lstatSync(path(name));
  if (!entry.isFile() || !entry.size)
    throw Error("expected a regular, nonempty file: " + name);
}
if (names.includes(standalone)) {
  const html = readFileSync(path(standalone), "utf8");
  if (
    !/<script type="application\/json" id="deziro-data">\s*null\s*<\/script>/.test(html) ||
    !html.includes('<script type="application/octet-stream" id="dzs-wasm">H4sI')
  )
    throw Error("expected a standalone WASM player with no document");
}
for (const target of targets) {
  const manifest = JSON.parse(
    readFileSync(path(`update-${target}.json`), "utf8"),
  );
  if (manifest.target !== target || manifest.version !== version)
    throw Error("update does not match this release: " + target);
  if (mode === "seal" && !manifest.signature2)
    throw Error("missing MyGo signature2: " + target);
  execFileSync(
    resolve(verifier),
    [
      "verify",
      path(`update-${target}.json`),
      path(payload(target) + ".update"),
    ],
    { stdio: "inherit", windowsHide: true },
  );
}
if (withPackages)
  execFileSync(resolve(verifier), ["verify-catalog", version, directory], {
    stdio: "inherit", windowsHide: true,
  });
const sums = names
  .sort()
  .map(
    (name) =>
      createHash("sha256")
        .update(readFileSync(path(name)))
        .digest("hex") +
      "  " +
      name +
      "\n",
  )
  .join("");
if (mode === "seal") {
  writeFileSync(path("SHA256SUMS"), sums, { flag: "wx" });
} else if (readFileSync(path("SHA256SUMS"), "utf8") !== sums) {
  throw Error("downloaded content does not match SHA256SUMS");
}
console.log(`${names.length} release assets checked for v${version}`);

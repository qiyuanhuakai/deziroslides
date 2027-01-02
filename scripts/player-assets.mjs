// Build and verify both browser hosts together. A cached player is valid only
// for its source graph, including Go packages shared with the native stage.
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { players } from "./wasm-targets.mjs";

const file = fileURLToPath(import.meta.url);
const root = dirname(dirname(file));
const frontend = join(root, "frontend");
const manifest = join(frontend, "generated", "player-build.json");
const go = (...args) =>
  execFileSync("go", args, {
    cwd: root,
    encoding: "utf8",
    env: { ...process.env, CGO_ENABLED: "0", GOOS: "js", GOARCH: "wasm" },
  }).trim();
function walk(dir, files, recursive = true) {
  for (const x of readdirSync(dir, { withFileTypes: true })) {
    const p = join(dir, x.name);
    if (x.isFile()) files.add(p);
    else if (recursive && x.isDirectory()) walk(p, files);
  }
}
function digest(files, salt = "") {
  const h = createHash("sha256").update(salt);
  const paths = [...files]
    .map((f) => relative(root, f).replaceAll("\\", "/"))
    .sort();
  for (const path of paths) {
    const f = join(root, path);
    const bytes = readFileSync(f);
    h.update(JSON.stringify([path, bytes.length]));
    h.update(bytes);
  }
  return h.digest("hex");
}
function sources() {
  const inputs = new Set(
    [
      "go.mod",
      "go.sum",
      "docs/icon.png",
      "scripts/wasm.mjs",
      "scripts/wasm-targets.mjs",
      "scripts/local-player.mjs",
      "scripts/player-assets.mjs",
      "LICENSE",
      "THIRD_PARTY_NOTICES.txt",
    ].map((f) => join(root, f)),
  );
  walk(frontend, inputs, false);
  for (const dir of ["engine", "overlay"]) walk(join(frontend, dir), inputs);
  for (const { name, main, flags } of players) {
    const packages = new Set();
    const graph = go(
      "list",
      "-deps",
      ...flags,
      "-f",
      "{{.ImportPath}}{{if .Module}}{{if .Module.Main}}\t{{.Dir}}{{range .EmbedFiles}}\t{{.}}{{end}}{{end}}{{end}}",
      main,
    );
    const local = new Set();
    for (const row of graph.split(/\r?\n/)) {
      const [pkg, dir, ...embedded] = row.split("\t");
      packages.add(pkg);
      if (!dir) continue;
      local.add(relative(root, dir).replaceAll("\\", "/"));
      for (const f of embedded) inputs.add(join(dir, f));
      // Include alternate platform files in shared libraries, so an edit
      // to a native-only implementation invalidates the parity check too.
      for (const entry of readdirSync(dir, { withFileTypes: true })) {
        if (
          entry.isFile() &&
          /\.(go|s|json|txt)$/.test(entry.name) &&
          !entry.name.endsWith("_test.go")
        )
          inputs.add(join(dir, entry.name));
      }
    }
    const lua = packages.has("github.com/yuchanns/moelua");
    if (name === "dzs-lua-worker") {
      if (
        !lua ||
        !local.has("luaplay") ||
        [...local].some((d) => /^(?:luaauthor|luaext|dzsp|internal\/)/.test(d))
      )
        throw Error(
          "Playback worker must contain only the restricted evaluator and portable data protocol",
        );
      continue;
    }
    if (
      lua ||
      [...local].some((d) =>
        /^(?:lua|dzsp|internal\/(?:compose|mcp|pkgmanager))/.test(d),
      )
    )
      throw Error(
        "Standard player must not link Lua or author services: " + name,
      );
    for (const shared of [
      "core/motion",
      "core/expr",
      "internal/pose",
      "internal/engine",
      "internal/webplayer",
    ])
      if (!local.has(shared))
        throw Error(name + " is missing shared package " + shared);
  }
  return digest(inputs, go("env", "GOVERSION"));
}
function products() {
  const outputs = new Set(
    [
      "internal/exporter/player.html",
      "internal/exporter/worker.bundle",
      "build/player/DeziroSlides.html",
    ].map((f) => join(root, f)),
  );
  walk(join(frontend, "dist"), outputs);
  return digest(outputs);
}
function fresh(input) {
  if (!existsSync(manifest)) return false;
  try {
    const m = JSON.parse(readFileSync(manifest, "utf8"));
    return m.input === input && m.output === products();
  } catch {
    return false;
  }
}
export function buildPlayers(mode = "ensure") {
  if (!["build", "ensure", "check"].includes(mode))
    throw Error("Invalid player build mode");
  const version = JSON.parse(
    readFileSync(join(frontend, "package.json"), "utf8"),
  ).version;
  if (
    !/^\d+\.\d+\.\d+(?:-rc\.[1-9]\d*)?$/.test(version) ||
    readFileSync(join(root, "internal/dzs/types.go"), "utf8").match(
      /^\s*Writer\s*=\s*"([^"]+)"/m,
    )?.[1] !== version
  )
    throw Error("Player version must match the DZS writer");
  const input = sources();
  if (mode !== "build" && fresh(input)) return;
  if (mode === "check")
    throw Error("Stale player. Run npm run build --prefix frontend.");
  if (mode === "ensure")
    console.log("Player inputs changed. Rebuilding both WASM players.");
  const run = (bin, ...args) =>
    execFileSync(process.execPath, [join(frontend, bin), ...args], {
      cwd: frontend,
      stdio: "inherit",
    });
  run("../scripts/wasm.mjs");
  run("node_modules/typescript/bin/tsc", "--noEmit");
  run("node_modules/vite/bin/vite.js", "build");
  run("node_modules/vite/bin/vite.js", "build", "--mode", "player");
  // Both entry points inherit this identity before their WASM payloads
  // diverge. Exported decks retain their original identity when copied.
  const path = join(root, "internal/exporter/player.html");
  const template = readFileSync(path, "utf8");
  if (!template.includes("<head>")) throw Error("Invalid player template");
  writeFileSync(
    path,
    template.replace(
      "<head>",
      '<head><meta name="deziroslides-player" content="' +
        version +
        "/" +
        input.slice(0, 16) +
        '">',
    ),
  );
  run("../scripts/local-player.mjs");
  if (input !== sources())
    throw Error(
      "Player sources changed during the build. Run the build again.",
    );
  writeFileSync(manifest, JSON.stringify({ input, output: products() }) + "\n");
}
if (process.argv[1] && resolve(process.argv[1]) === file)
  buildPlayers(process.argv[2]);

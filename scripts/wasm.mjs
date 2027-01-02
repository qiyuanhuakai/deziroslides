// Always use the shim from the compiler that produced the WASM module.
import { execFileSync } from "node:child_process";
import { renameSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { gzipSync } from "node:zlib";
import { fileURLToPath } from "node:url";
import { join } from "node:path";
import { players } from "./wasm-targets.mjs";

const cwd = fileURLToPath(new URL("..", import.meta.url));
const root = execFileSync("go", ["env", "GOROOT"], {
  cwd,
  encoding: "utf8",
}).trim();
const output = join(cwd, "frontend", "generated");
mkdirSync(output, { recursive: true });
const testing = process.argv.includes("--test");
function build({ name, main, flags }) {
  const file = join(output, name + ".wasm");
  execFileSync(
    "go",
    [
      "build",
      "-trimpath",
      "-buildvcs=false",
      "-ldflags=-s -w -buildid=",
      ...flags,
      "-o",
      file,
      main,
    ],
    {
      cwd,
      env: { ...process.env, CGO_ENABLED: "0", GOOS: "js", GOARCH: "wasm" },
      stdio: "inherit",
    },
  );
  if (testing) return;
  const wasm = readFileSync(file);
  const compressed = gzipSync(wasm, { level: 9 });
  writeFileSync(join(output, name + ".gz.txt"), compressed.toString("base64"));
  console.log(
    name + ": " + wasm.length + " bytes, gzip " + compressed.length + " bytes",
  );
}
// Go's downloadable toolchain ships read-only files. Write fresh bytes
// without inheriting their mode, even after an earlier read-only build.
const shim = join(output, "wasm_exec.js");
const temporary = shim + "." + process.pid + ".tmp";
writeFileSync(
  temporary,
  readFileSync(join(root, "lib", "wasm", "wasm_exec.js")),
);
renameSync(temporary, shim);
const localOnly = testing || process.argv.includes("--local");
for (const player of players)
  if (!localOnly || player.name === "dzs-player") build(player);

if (!localOnly) {
  // Only these official bytes may start an evaluator. Inert base64 keeps
  // both the Go shim and compressed module out of page JS parsing.
  const source = Buffer.concat([
    readFileSync(shim),
    Buffer.from("\n;\n"),
    readFileSync(join(cwd, "frontend", "engine", "playback.worker.js")),
  ]);
  const payload =
    source.toString("base64") +
    "." +
    readFileSync(join(output, "dzs-lua-worker.gz.txt"), "ascii");
  writeFileSync(
    join(cwd, "internal", "exporter", "worker.bundle"),
    '<script type="application/octet-stream" id="dzs-lua">' +
      payload +
      "</script>",
  );
}

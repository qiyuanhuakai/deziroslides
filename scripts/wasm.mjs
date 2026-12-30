// Always use the shim from the compiler that produced the WASM module.
import { execFileSync } from "node:child_process";
import { renameSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { gzipSync } from "node:zlib";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

const cwd = fileURLToPath(new URL("..", import.meta.url));
const root = execFileSync("go", ["env", "GOROOT"], {
  cwd,
  encoding: "utf8",
}).trim();
const output = join(cwd, "frontend", "generated");
mkdirSync(output, { recursive: true });
const testing = process.argv.includes("--test");
function build(name, ...tags) {
  const file = join(output, name + ".wasm");
  execFileSync(
    "go",
    [
      "build",
      "-trimpath",
      "-buildvcs=false",
      "-ldflags=-s -w -buildid=",
      ...tags,
      "-o",
      file,
      "./cmd/dzs-player-wasm",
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
build("dzs-player");
if (!testing && !process.argv.includes("--local"))
  build("dzs-compiled", "-tags", "dzs_compiled");

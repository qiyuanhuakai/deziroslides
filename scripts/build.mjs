// Native releases always embed the matching player.
import { buildPlayers } from "./player-assets.mjs";
import { execFileSync } from "node:child_process";
import { copyFileSync, readFileSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { prepareGraphics } from "./native-gpu.mjs";
// Local builds include the same artwork, CLI and offline player, without
// enabling the self-updater or replacing production packing inputs.
const args = process.argv.slice(2);
const local = args[0] === "--local";
if (local) args.shift();
const current = JSON.parse(
  readFileSync("frontend/package.json", "utf8"),
).version;
const [
  os = process.platform === "win32" ? "windows" : "linux",
  arch = process.arch === "arm64" ? "arm64" : "amd64",
  version = current,
] = args;
if (
  !/^(windows|linux)$/.test(os) ||
  !/^(amd64|arm64)$/.test(arch) ||
  !/^\d+\.\d+\.\d+(?:-rc\.[1-9]\d{0,3})?$/.test(version)
)
  throw Error("Bad build target");
if (version !== current || args.length > 3)
  throw Error("Build target must match frontend/package.json");
buildPlayers();
const key = readFileSync("internal/updates/public.key.txt", "utf8").trim();
const target = os + "-" + arch;
const out = local
  ? join("build", "local", target, version)
  : join("build", target);
const suffix = os === "windows" ? ".exe" : "";
const output = join(out, "DeziroSlides" + suffix);
const defs = {
  production: "1",
  packageVersion: version,
  packageName: "DeziroSlides",
  packageIdentifier: "io.github.qiyuanhuakai.deziroslides",
  packageUpdateKey: key,
  packageUpdateFeed:
    "https://github.com/qiyuanhuakai/deziroslides/releases/latest/download/update-" +
    target +
    ".json",
};
const modfile = "-modfile=" + prepareGraphics();
const flags = [
  "-s",
  "-w",
  "-X main.version=" + version,
  ...Object.entries(local ? {} : defs).map(
    ([k, v]) => "-X github.com/egoist/mygo." + k + "=" + v,
  ),
];
mkdirSync(join(out, "bin"), { recursive: true });
if (os === "windows")
  execFileSync("go", ["run", "./cmd/resources", arch, version], {
    stdio: "inherit",
  });
for (const cli of [false, true]) {
  const binary = cli ? join(out, "bin", "dzs" + suffix) : output;
  const tags = [
    "mygo_nowebview",
    "dzs_graphics",
    "mygo_noinspector",
    ...(cli ? ["dzscli"] : local ? [] : ["mygo_updates"]),
  ].join(",");
  const env = { ...process.env, GOOS: os, GOARCH: arch, CGO_ENABLED: "0" };
  // Both executables share the renderer. Check the target graph, not the
  // build machine's graph or the module cache (which includes optional code).
  const packages = execFileSync(
    "go",
    ["list", modfile, "-deps", "-tags", tags, "."],
    {
      env,
      encoding: "utf8",
    },
  )
    .trim()
    .split(/\r?\n/);
  const forbidden = packages.filter((p) =>
    /(^|\/)(webview2?|goja|moejs|moego|jsruntime)(\/|$)/i.test(p),
  );
  if (
    forbidden.length ||
    ["internal/engine", "internal/pose", "core/expr", "core/motion"].some(
      (name) =>
        !packages.includes("github.com/qiyuanhuakai/deziroslides/" + name),
    )
  )
    throw Error(
      "Expected Go playback core without a JS interpreter for " +
        binary +
        ". Unexpected packages " +
        forbidden.join(", "),
    );
  const ldflags = [...flags];
  if (!cli && os === "windows") ldflags.push("-H windowsgui");
  execFileSync(
    "go",
    [
      "build",
      modfile,
      "-trimpath",
      "-tags",
      tags,
      "-ldflags",
      ldflags.join(" "),
      "-o",
      binary,
      ".",
    ],
    {
      stdio: "inherit",
      env,
    },
  );
  console.log(binary);
}

if (local) {
  for (const name of ["LICENSE", "THIRD_PARTY_NOTICES.txt"])
    copyFileSync(name, join(out, name));
  copyFileSync(
    "build/player/DeziroSlides.html",
    join(out, "DeziroSlides.html"),
  );
  const files = readFileSync("packaging/skill-files.txt", "utf8")
    .trim()
    .split(/\s+/);
  for (const name of files) {
    if (!/^[\w./-]+$/.test(name) || name.includes("..") || name.startsWith("/"))
      throw Error(name);
    const path = join(out, "bin", "resources", name);
    mkdirSync(dirname(path), { recursive: true });
    copyFileSync(name, path);
  }
}

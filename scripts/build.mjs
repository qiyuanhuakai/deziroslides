// Build the native executable after npm run build in frontend.
import { execFileSync } from "node:child_process";
import { readFileSync, mkdirSync } from "node:fs";
import { prepareGraphics } from "./native-gpu.mjs";
const [
  os = process.platform === "win32" ? "windows" : "linux",
  arch = process.arch === "arm64" ? "arm64" : "amd64",
  version = JSON.parse(readFileSync("frontend/package.json")).version,
] = process.argv.slice(2);
if (
  !/^(windows|linux)$/.test(os) ||
  !/^(amd64|arm64)$/.test(arch) ||
  !/^\d+\.\d+\.\d+(?:-rc\.[1-9]\d{0,3})?$/.test(version)
)
  throw Error("Bad build target");
const key = readFileSync("internal/updates/public.key.txt", "utf8").trim();
const target = os + "-" + arch;
const output =
  "build/" + target + "/DeziroSlides" + (os === "windows" ? ".exe" : "");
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
  ...Object.entries(defs).map(
    ([k, v]) => "-X github.com/egoist/mygo." + k + "=" + v,
  ),
];
mkdirSync("build/" + target, { recursive: true });
if (os === "windows")
  execFileSync("go", ["run", "./cmd/resources", arch, version], {
    stdio: "inherit",
  });
for (const cli of [false, true]) {
  const binary = cli
    ? "build/" + target + "/bin/dzs" + (os === "windows" ? ".exe" : "")
    : output;
  const tags = [
    "mygo_nowebview",
    "dzs_graphics",
    "mygo_noinspector",
    cli ? "dzscli" : "mygo_updates",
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
    !packages.includes("github.com/qiyuanhuakai/deziroslides/internal/engine")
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

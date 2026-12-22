// Build the native executable after npm run build in frontend.
import { execFileSync } from "node:child_process";
import { readFileSync, mkdirSync } from "node:fs";
const [
  os = process.platform === "win32" ? "windows" : "linux",
  arch = process.arch === "arm64" ? "arm64" : "amd64",
  version = JSON.parse(readFileSync("frontend/package.json")).version,
] = process.argv.slice(2);
if (
  !/^(windows|linux)$/.test(os) ||
  !/^(amd64|arm64)$/.test(arch) ||
  !/^\d+\.\d+\.\d+$/.test(version)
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
const flags = [
  "-s",
  "-w",
  "-X main.version=" + version,
  ...Object.entries(defs).map(
    ([k, v]) => "-X github.com/egoist/mygo." + k + "=" + v,
  ),
];
if (os === "windows") flags.push("-H windowsgui");
mkdirSync("build/" + target, { recursive: true });
if (os === "windows")
  execFileSync("go", ["run", "./cmd/resources", arch, version], {
    stdio: "inherit",
  });
execFileSync(
  "go",
  [
    "build",
    "-trimpath",
    "-tags",
    "mygo_noinspector,mygo_updates",
    "-ldflags",
    flags.join(" "),
    "-o",
    output,
    ".",
  ],
  {
    stdio: "inherit",
    env: { ...process.env, GOOS: os, GOARCH: arch, CGO_ENABLED: "0" },
  },
);
if (os === "windows") {
  execFileSync(
    "go",
    [
      "build",
      "-trimpath",
      "-ldflags",
      "-s -w",
      "-o",
      "build/" + target + "/bin/deziroslides.exe",
      "./cmd/console",
    ],
    {
      stdio: "inherit",
      env: { ...process.env, GOOS: os, GOARCH: arch, CGO_ENABLED: "0" },
    },
  );
}
console.log(output);

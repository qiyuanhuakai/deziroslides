// Fetch only the previous public installer for this runner. Authenticate the
// exact bytes against the release digests before executing anything.
import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const { version, sha256: hashes } = JSON.parse(
  readFileSync(new URL("./baseline.json", import.meta.url), "utf8"),
);
const current = JSON.parse(
  readFileSync("frontend/package.json", "utf8"),
).version;
const [target, ...extra] = process.argv.slice(2);
const releases = /^\d+\.\d+\.\d+$/;
const base = current.replace(/-rc\.[1-9]\d{0,3}$/, "");
if (
  !releases.test(version) ||
  !releases.test(base) ||
  version.localeCompare(base, "en", { numeric: true }) >= 0
)
  throw Error("Pin one release older than " + current);
if (
  extra.length ||
  !Object.hasOwn(hashes, target) ||
  !/^(?:linux-(?:amd64|arm64)\.deb|windows-(?:amd64|arm64)-setup\.exe)$/.test(
    target,
  ) ||
  !/^[a-f0-9]{64}$/.test(hashes[target])
)
  throw Error("Expected one pinned installer target");
const name = "DeziroSlides-" + version + "-" + target;
const path = join(".tmp", "upgrade", name);
mkdirSync(".tmp/upgrade", { recursive: true });
if (!existsSync(path))
  execFileSync(
    process.platform === "win32" ? "curl.exe" : "curl",
    [
      "--fail",
      "--location",
      "--silent",
      "--show-error",
      "--retry",
      "3",
      "--max-time",
      "120",
      "--output",
      path,
      "https://github.com/qiyuanhuakai/deziroslides/releases/download/v" +
        version +
        "/" +
        name,
    ],
    { stdio: "inherit", windowsHide: true },
  );
if (
  createHash("sha256").update(readFileSync(path)).digest("hex") !==
  hashes[target]
)
  throw Error("Wrong SHA-256 for " + name);
// Both platform scripts read the one verified version from stdout.
console.log(version);

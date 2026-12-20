// Fetch only the previous public installer for this runner. Authenticate the
// exact bytes against the release digests before executing anything.
import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

const hashes = {
  "windows-amd64-setup.exe":
    "29141eaee3644fa792c84cbad7431f8984340406398c0375f5ca181aee1650ce",
  "windows-arm64-setup.exe":
    "089b4cada612209e1fc07ceda1d6c3a927f61965b2bb7f4f6daad142c5fd7d31",
  "linux-amd64.deb":
    "04366dcc82d9379f80359662ae8530c889e9f8d5df8f361b55d0c38503f36826",
  "linux-arm64.deb":
    "203010ff71cfc34e2c923454259fe30c5ec40da47bbdb2e290c1c259956773dd",
};
const target = process.argv[2];
if (!Object.hasOwn(hashes, target)) throw Error("Unknown upgrade baseline");
const name = "DeziroSlides-0.0.2-" + target;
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
      "https://github.com/qiyuanhuakai/deziroslides/releases/download/v0.0.2/" +
        name,
    ],
    { stdio: "inherit", windowsHide: true },
  );
if (
  createHash("sha256").update(readFileSync(path)).digest("hex") !==
  hashes[target]
)
  throw Error("Wrong SHA-256 for " + name);
console.log("Verified " + name);

// Launch the installed desktop entry with a single file argument. A fresh
// profile provides an observable receipt without a test API in the release.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { once } from "node:events";
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { setTimeout as delay } from "node:timers/promises";

const app = process.argv[2];
assert(app, "usage: node packaging/test-open.mjs APP");
const home = mkdtempSync(join(tmpdir(), "dzs-launch-"));
const documents = join(home, "演示 #1 50%");
mkdirSync(documents);
const config = join(home, "config");
const dir = join(config, "DeziroSlides");
mkdirSync(dir, { recursive: true });
writeFileSync(join(dir, "settings.json"), '{"auto":false}');
const recent = join(dir, "recent.json");

for (const ext of ["dzs", "dzst", "dzss"]) {
  const sample = resolve("examples/dzs/minimal." + ext);
  const file = join(documents, "我的 演示." + ext);
  copyFileSync(sample, file);
  // File managers can launch the editor in the document's own directory.
  const child = spawn(resolve(app), [file], {
    cwd: documents,
    windowsHide: true,
    stdio: ["ignore", "ignore", "inherit"],
    env: {
      ...process.env,
      HOME: home,
      XDG_CONFIG_HOME: config,
      XDG_CACHE_HOME: join(home, "cache"),
      XDG_DATA_HOME: join(home, "data"),
      APPDATA: config,
      LOCALAPPDATA: join(home, "local"),
      WEBVIEW2_USER_DATA_FOLDER: join(home, "webview-" + ext),
    },
  });
  const done = once(child, "exit");
  try {
    const deadline = Date.now() + 30000;
    while (
      !existsSync(recent) ||
      JSON.parse(readFileSync(recent, "utf8"))[0] !== file
    ) {
      assert.equal(child.exitCode, null, "early exit for " + ext);
      assert(Date.now() < deadline, "desktop did not accept " + ext);
      await delay(100);
    }
    assert.deepEqual(readFileSync(file), readFileSync(sample));
    console.log("Desktop opened a " + ext + " file in an isolated profile");
  } finally {
    child.kill();
    await done;
  }
}

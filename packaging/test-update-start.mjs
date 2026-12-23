// Only operate on fresh copies under the runner's temporary directory.
// Reproduce the two first-launch records written by MyGo. The signed
// download is checked separately on the final public release.
import { execFileSync, spawn } from "node:child_process";
import { createInterface } from "node:readline";
import { once } from "node:events";
import {
  readFileSync,
  writeFileSync,
  copyFileSync,
  chmodSync,
  mkdtempSync,
  mkdirSync,
  existsSync,
} from "node:fs";
import { dirname, join, resolve } from "node:path";
import { tmpdir } from "node:os";
import { createHash } from "node:crypto";
import assert from "node:assert/strict";

const [installed, baseline, from = "0.0.2"] = process.argv.slice(2);
if (!installed || !baseline)
  throw Error("usage: test-update-start.mjs CANDIDATE PREVIOUS");
const version = JSON.parse(
  readFileSync("frontend/package.json", "utf8"),
).version;
const name = process.platform === "win32" ? "DeziroSlides.exe" : "DeziroSlides";
const cliName = process.platform === "win32" ? "dzs.exe" : "dzs";
const candidate = join(dirname(installed), "bin", cliName);
const oldCLI = process.argv[5];
const resources = readFileSync("packaging/skill-files.txt", "utf8")
  .trim()
  .split(/\s+/);
const sample = resolve("examples/traversal.deziro.json");
const hash = (file) =>
  createHash("sha256").update(readFileSync(file)).digest("hex");
const current = hash(installed),
  previous = hash(baseline);
assert.notEqual(current, previous);

function setup(interrupted) {
  const home = mkdtempSync(join(tmpdir(), "deziro-start-"));
  const app = join(home, "runtime"),
    prev = join(app, ".mygo-previous"),
    config = join(home, "config");
  mkdirSync(prev, { recursive: true });
  mkdirSync(join(config, "DeziroSlides"), { recursive: true });
  writeFileSync(
    join(config, "DeziroSlides", "settings.json"),
    '{"auto":false}',
  );
  const file = join(app, name),
    old = join(prev, name),
    doc = join(app, "user.deziro.json");
  // Mirror MyGo's top-level swaps, including the file list used to
  // remove new entries when rolling back to pre-CLI versions.
  const cli = join(app, "bin", cliName);
  mkdirSync(dirname(cli));
  copyFileSync(candidate, cli);
  chmodSync(cli, 0o755);
  for (const rel of resources) {
    const path = join(app, "bin", "resources", rel);
    mkdirSync(dirname(path), { recursive: true });
    copyFileSync(rel, path);
  }
  writeFileSync(join(app, ".mygo-files"), name + "\nbin\n");
  if (oldCLI) {
    const saved = join(prev, "bin", cliName);
    mkdirSync(dirname(saved));
    copyFileSync(oldCLI, saved);
    chmodSync(saved, 0o755);
  }
  copyFileSync(installed, file);
  copyFileSync(baseline, old);
  copyFileSync(sample, doc);
  chmodSync(file, 0o755);
  chmodSync(old, 0o755);
  writeFileSync(
    join(prev, "update"),
    version + "\nfrom " + from + "\n" + (interrupted ? "started\n" : ""),
  );
  const options = {
    windowsHide: true,
    env: {
      ...process.env,
      HOME: home,
      XDG_CONFIG_HOME: config,
      XDG_DATA_HOME: join(home, "data"),
      XDG_CACHE_HOME: join(home, "cache"),
      APPDATA: config,
      LOCALAPPDATA: join(home, "local"),
      WEBVIEW2_USER_DATA_FOLDER: join(home, "webview"),
    },
  };
  const identify = (exe) =>
    execFileSync(exe, ["--version"], {
      ...options,
      encoding: "utf8",
      timeout: 15000,
    }).trim();
  assert.equal(identify(file), "DeziroSlides v" + version);
  assert.equal(identify(old), "DeziroSlides v" + from);
  return { options, file, doc, prev, identify, cli };
}

// Establish an actual session, opening a v1 document without saving it.
// On an unconfirmed launch the new app must leave its main loop before
// servicing any requests and put the old executable back in place.
for (const interrupted of [false, true]) {
  const { options, file, doc, prev, identify, cli } = setup(interrupted);
  const proc = spawn(file, ["--mcp", doc], {
    ...options,
    stdio: ["pipe", "pipe", "inherit"],
  });
  const closed = once(proc, "close");
  const timeout = setTimeout(() => proc.kill(), 45000);
  try {
    if (!interrupted) {
      const lines = createInterface({ input: proc.stdout })[
        Symbol.asyncIterator
      ]();
      const send = async (method, params, id) => {
        proc.stdin.write(
          JSON.stringify({ jsonrpc: "2.0", method, params, id }) + "\n",
        );
        if (!id) return;
        for (;;) {
          const { done, value } = await lines.next();
          assert(!done, "editor closed before responding");
          const response = JSON.parse(value);
          if (response.id !== id) continue;
          assert(!response.error);
          return response.result;
        }
      };
      await send(
        "initialize",
        {
          protocolVersion: "2025-06-18",
          capabilities: {},
          clientInfo: { name: "start-check", version: "1" },
        },
        1,
      );
      await send("notifications/initialized", {});
      const data = await send(
        "tools/call",
        { name: "get_document", arguments: {} },
        2,
      );
      const page = JSON.parse(data.content[0].text).document;
      assert.equal(page.schemaVersion, "2.0.0");
      assert.equal(page.slides.length, 1);
      assert.deepEqual(
        page.scenes[0].steps,
        JSON.parse(readFileSync(sample)).steps,
      );
    }
    proc.stdin.end();
    const [code] = await closed;
    assert.equal(code, 0);
    assert.equal(
      existsSync(prev),
      false,
      "first launch did not confirm or roll back",
    );
    assert.equal(hash(file), interrupted ? previous : current);
    assert.equal(hash(doc), hash(sample));
    if (interrupted) {
      assert.equal(existsSync(cli), !!oldCLI);
      if (oldCLI) {
        assert.equal(hash(cli), hash(oldCLI));
        assert.equal(identify(cli), "DeziroSlides v" + from);
      }
      assert(!existsSync(join(dirname(cli), "resources")));
    } else {
      assert.equal(hash(cli), hash(candidate));
      assert.equal(identify(cli), "DeziroSlides v" + version);
      const root = join(dirname(cli), "resources");
      for (const exe of [file, cli]) {
        const skill = execFileSync(exe, ["--skill-path"], {
          ...options,
          encoding: "utf8",
          timeout: 15000,
        }).trim();
        assert.equal(
          skill,
          join(root, "skills", "deziro-assembly-animator", "SKILL.md"),
        );
      }
      for (const rel of resources)
        assert.equal(hash(join(root, rel)), hash(rel));
      const init = JSON.stringify({
        jsonrpc: "2.0",
        id: 1,
        method: "initialize",
        params: {
          protocolVersion: "2025-06-18",
          capabilities: {},
          clientInfo: { name: "check", version: "1" },
        },
      });
      const reply = execFileSync(cli, ["mcp"], {
        ...options,
        encoding: "utf8",
        input: init + "\n",
        timeout: 20000,
      });
      assert.equal(JSON.parse(reply).result.serverInfo.version, version);
    }
    assert.equal(
      identify(file),
      "DeziroSlides v" + (interrupted ? from : version),
    );
    console.log(
      interrupted
        ? "Interrupted update restored v" +
            from +
            " without changing the project"
        : "Production editor confirmed the update and opened v1 without changing the project",
    );
  } finally {
    clearTimeout(timeout);
    if (proc.exitCode === null && proc.signalCode === null) proc.kill();
  }
}

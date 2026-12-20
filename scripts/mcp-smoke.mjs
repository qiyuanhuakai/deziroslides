// Run against an isolated project. The process stays attached to stdio.
import { spawn, execFileSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, readFileSync } from "node:fs";
import { createInterface } from "node:readline";
import { resolve } from "node:path";
import assert from "node:assert/strict";
mkdirSync(".tmp", { recursive: true });
const auto = process.env.MYGO_CLI;
const proc = spawn(
  process.argv[2],
  ["--mcp", "examples/traversal.deziro.json"],
  {
    windowsHide: true,
    stdio: ["pipe", "pipe", "inherit"],
    env: { ...process.env, MYGO_AUTOMATION: resolve(".tmp/mcp-test.sock") },
  },
);
const lines = createInterface({ input: proc.stdout })[Symbol.asyncIterator]();
const timeout = setTimeout(() => {
  proc.kill();
  throw Error("MCP session timeout");
}, 45000);
let id = 0;
async function request(method, params, notify = false) {
  const msg = { jsonrpc: "2.0", method, params };
  if (!notify) msg.id = ++id;
  proc.stdin.write(JSON.stringify(msg) + "\n");
  if (notify) return;
  for (;;) {
    const { done, value } = await lines.next();
    if (done) throw Error("MCP disconnected");
    const response = JSON.parse(value);
    if (response.id !== id) continue;
    if (response.error) throw Error(JSON.stringify(response.error));
    return response.result;
  }
}
async function tool(name, args = {}) {
  const r = await request("tools/call", { name, arguments: args });
  if (r.isError) throw Error(r.content[0].text);
  return JSON.parse(r.content[0].text);
}
try {
  await request("initialize", {
    protocolVersion: "2025-06-18",
    capabilities: {},
    clientInfo: { name: "smoke", version: "1" },
  });
  await request("notifications/initialized", {}, true);
  const { tools } = await request("tools/list", {});
  assert.equal(tools.length, 9);
  const doc = await tool("get_document");
  const p = await tool("wait_for_render_settle", {
    step_index: 2,
    timeout_ms: 10000,
  });
  try {
    assert.equal(p.revision, doc.revision);
    assert.equal(p.step_id, "step_2");
    assert(existsSync(p.capture_target));
    const image = readFileSync(p.capture_target);
    assert.equal(image.readUInt32BE(0), 0x89504e47);
    assert(image.readUInt32BE(16) >= 1000 && image.readUInt32BE(20) >= 600);
    assert(image.length > 12000, "empty preview");
    copyFileSync(p.capture_target, ".tmp/preview.png");
    console.log("Captured", p.automation_window, p.step_id);
    if (auto) {
      const cli = (...args) =>
        execFileSync(auto, [...args, "--session", "slidesmcp"], {
          encoding: "utf8",
          windowsHide: true,
        });
      cli("open", "--socket", resolve(".tmp/mcp-test.sock"));
      console.log(cli("windows"));
      cli(
        "screenshot",
        resolve(".tmp/automation.png"),
        "--window",
        p.automation_window,
      );
      cli("close");
    }
  } finally {
    await tool("release_preview", { preview_id: p.preview_id });
  }
  assert(!existsSync(p.capture_target));
  const summary = await tool("get_scene_summary");
  assert.equal(summary.step_index, 0);
  for (const algo of ["dagre", "force"]) {
    const result = await tool("auto_layout_graph", {
      step_index: 1,
      node_ids: ["A", "B", "C"],
      edge_ids: ["arcAB", "arcAC"],
      algo,
    });
    assert.equal(result.positions.length, 3);
  }
  console.log("MCP preview, isolation, release and graph layouts passed");
} finally {
  clearTimeout(timeout);
  proc.stdin.end();
  const t = setTimeout(() => proc.kill(), 5000);
  proc.on("exit", () => clearTimeout(t));
}

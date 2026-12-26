import { spawn } from "node:child_process";
import { copyFileSync, mkdirSync, mkdtempSync } from "node:fs";
import { createInterface } from "node:readline";
import { resolve, extname } from "node:path";

export async function session(project, run, packages = []) {
  mkdirSync(".tmp", { recursive: true });

  const output = mkdtempSync(resolve(".tmp", "mcp-"));
  const input = resolve(
    output,
    project && extname(project).startsWith(".dz")
      ? "input" + extname(project)
      : "input.deziro.json",
  );
  if (project) copyFileSync(project, input);
  const proc = spawn(
    process.argv[2],
    [
      "mcp",
      ...(process.env.DZS_TEST_GUI || process.env.MYGO_CLI ? ["--gui"] : []),
      ...(project ? [input] : []),
      ...packages.flatMap((file) => ["--package", resolve(file)]),
      "--output-dir",
      output,
    ],
    {
      windowsHide: true,
      stdio: ["pipe", "pipe", "inherit"],
      env: { ...process.env, MYGO_AUTOMATION: resolve(output, "test.sock") },
    },
  );
  const lines = createInterface({ input: proc.stdout })[Symbol.asyncIterator]();
  const timeout = setTimeout(() => {
    proc.kill();
    throw Error("MCP session timeout");
  }, 120000);
  let id = 0;
  async function request(method, params, notify = false, progress) {
    const msg = { jsonrpc: "2.0", method, params };
    if (!notify) msg.id = ++id;
    proc.stdin.write(JSON.stringify(msg) + "\n");
    if (notify) return;
    for (;;) {
      const { done, value } = await lines.next();
      if (done) throw Error("MCP disconnected");
      const response = JSON.parse(value);
      if (response.method === "notifications/progress")
        progress?.(response.params);
      if (response.id !== id) continue;
      if (response.error) throw Error(JSON.stringify(response.error));
      return response.result;
    }
  }
  async function tool(name, args = {}, progress) {
    const r = await request(
      "tools/call",
      {
        name,
        arguments: args,
        ...(progress ? { _meta: { progressToken: "test-progress" } } : {}),
      },
      false,
      progress,
    );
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
    await run({ tool, tools, output });
  } finally {
    clearTimeout(timeout);
    proc.stdin.end();
    const t = setTimeout(() => proc.kill(), 5000);
    proc.on("exit", () => clearTimeout(t));
  }
}

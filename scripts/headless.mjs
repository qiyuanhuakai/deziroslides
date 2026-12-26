// Exercise the installed CLI contract with no editor, X11, Wayland or Xvfb.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { session } from "./mcp-client.mjs";

delete process.env.DISPLAY;
delete process.env.WAYLAND_DISPLAY;
delete process.env.DZS_TEST_GUI;
delete process.env.MYGO_CLI;
// A Chromium install on the CI runner must not mask a browser dependency.
process.env.DZS_BROWSER = resolve(".tmp/missing-chrome");
const cli = resolve(process.argv[2]);
const input = resolve("examples/dzs/geometry.dzs");
function run(args, status = 0, stdin = "") {
  const result = spawnSync(cli, args, {
    encoding: "utf8",
    windowsHide: true,
    input: stdin,
    timeout: 90000,
  });
  assert.equal(
    result.status,
    status,
    JSON.stringify([
      args,
      result.error,
      result.stderr,
      result.stdout.slice(0, 320),
    ]),
  );
  return result.stdout || result.stderr;
}
assert.doesNotMatch(run(["--help"]), /mcpServers|--mcp/);
assert.match(run(["mcp", "--help"]), /mcpServers/);
assert.equal(run(["--mcp", "--help"]), run(["mcp", "--help"]));
assert.match(run(["help", "apply"]), /--commands/);
assert.equal(JSON.parse(run(["validate", input, "--json"])).ok, true);
assert.equal(
  JSON.parse(run(["validate", input, "--layout", "--json"])).layout.renderer,
  "mygo.offscreen",
);
assert.equal(
  JSON.parse(
    run(["validate", input, "--layout", "--target", "html", "--json"], 1),
  ).code,
  "BROWSER_UNAVAILABLE",
);
const visual = JSON.parse(
  run(["validate", input, "--visual", "--pages", "1", "--json"]),
);
assert.equal(visual.layout.renderer, "mygo.offscreen");
assert.equal(visual.layout.sampled, true);
const edit = {
  type: "update_base_element",
  slide_id: "threshold",
  element_id: "title",
  patch: {
    w: 55,
    h: 15,
    style: { fontFamily: "NotInstalledDzsTestFont", fontSize: 26 },
    content:
      'Large <span style="font-size:9px">small text</span> with more text to overflow.',
  },
};
const original = readFileSync(input);
await session(input, async ({ tool, output }) => {
  const dest = resolve(output, "edited.dzs");
  const cmd = ["apply", input, dest, "--commands", "-", "--json"];
  const batch = Array.from({ length: 2000 }, (_, i) =>
    JSON.stringify({
      type: "update_slide",
      slide_id: "threshold",
      patch: { title: "Slide " + i },
    }),
  ).join("\n");
  const good = JSON.parse(run(cmd, 0, batch));
  assert.equal(good.applied, 2000);
  assert(good.written);
  const first = readFileSync(dest);
  const bad = JSON.parse(
    run([...cmd, "--overwrite"], 1, batch + '\n{"type":"NOT_A_COMMAND"}'),
  );
  assert.equal(bad.command_index, 2000);
  assert.deepEqual(readFileSync(dest), first);
  const failed = JSON.parse(
    run(
      [...cmd, "--overwrite", "--pages", "4", "--min-font-size", "12pt"],
      1,
      JSON.stringify([edit]),
    ),
  );
  assert.equal(failed.ok, false);
  assert.equal(failed.written, false);
  assert.deepEqual(readFileSync(dest), first);
  assert.deepEqual(readFileSync(input), original);
  const check = (report) => {
    assert.equal(report.code, "LAYOUT_FAILED");
    assert.equal(report.layout.minFontPx, 16);
    assert.equal(report.layout.statesChecked, 1);
    const issues = report.layout.issues.filter(
      (x) => x.page === 4 && x.step === 0 && x.id === "title",
    );
    assert(issues.some((x) => x.code === "CONTENT_OVERFLOW"));
    assert(issues.some((x) => x.code === "FONT_MISSING"));
    assert(issues.some((x) => x.code === "FONT_TOO_SMALL" && x.sizePx === 9));
  };
  check(failed);
  const before = await tool("get_document_index");
  const rev = await tool("mutate_scene", {
    expected_revision: before.revision,
    commands: [edit],
  });
  check(
    await tool("validate_layout", {
      expected_revision: rev.revision,
      pages: "4",
      min_font_px: 16,
    }),
  );
  const preview = await tool("wait_for_render_settle", {
    slide_id: "threshold",
    step_index: 0,
    timeout_ms: 30000,
  });
  assert.equal(preview.capture_source, "mygo.offscreen");
  assert(!preview.automation_window);
  assert(existsSync(preview.capture_target));
  await tool("release_preview", { preview_id: preview.preview_id });
  assert(!existsSync(preview.capture_target));
  const png = resolve(output, "fresh.png");
  assert.equal(
    JSON.parse(
      run(["export", dest, png, "--pages", "4", "--headless", "--json"]),
    ).renderer,
    "mygo.offscreen",
  );
  const bytes = readFileSync(png);
  assert.equal(bytes.readUInt32BE(0), 0x89504e47);
  assert.equal(bytes.readUInt32BE(16), 1280);
});
console.log(
  "Passed headless layout gate, rich text, 2000 edits, rollback, MCP and fresh PNG",
);

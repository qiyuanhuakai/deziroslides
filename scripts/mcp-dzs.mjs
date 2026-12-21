import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync } from "node:fs";
import { resolve } from "node:path";
import { session } from "./mcp-client.mjs";

const bin = process.argv[2];
mkdirSync(".tmp", { recursive: true });
const root = mkdtempSync(resolve(".tmp", "dzs-protocol-"));
const talk = resolve(root, "public demo.dzs");
const input = resolve(root, "detail.dzss");
const run = (...args) =>
  JSON.parse(
    execFileSync(bin, [...args, "--json"], {
      encoding: "utf8",
      windowsHide: true,
    }),
  );
run("convert", "examples/geometry.deziro.json", talk, "--no-previews");
const tree = resolve(root, "src");
run("unpack", talk, tree);
run("pack", tree, resolve(root, "roundtrip.dzs"), "--no-previews");
await session(talk, async ({ tool, tools, output }) => {
  const cap = await tool("get_capabilities", { file_protocol: "dzs/1.0" });
  assert(cap.files.write_enabled);
  for (const name of cap.files.tools)
    assert(tools.some((v) => v.name === name));
  const index = await tool("get_document_index");
  assert.equal(index.slides.length, 5);
  const rev = index.revision;
  const { slide_id, scene_id } = index.slides[0];
  const { slide } = await tool("get_slide", { slide_id });
  assert.equal(slide.sceneId, scene_id);
  const assets = await tool("list_assets");
  assert(assets.assets.every((v) => v.data === undefined));
  const chunk = await tool("read_asset_chunk", {
    expected_revision: rev,
    asset_id: assets.assets[0].id,
    offset: 0,
    length: 7,
  });
  assert.equal(Buffer.from(chunk.data, "base64").length, 7);
  await assert.rejects(
    tool("save_as", { expected_revision: rev, filename: "../escape.dzs" }),
  );
  await tool("save_as", {
    expected_revision: rev,
    filename: "working.dzs",
    no_previews: true,
  });
  await tool("create_template", {
    expected_revision: rev,
    filename: "lab.dzst",
    no_previews: true,
  });
  const newFile = await tool("instantiate_template", {
    expected_revision: rev,
    package_id: "lab.dzst",
    filename: "new.dzs",
    no_previews: true,
  });
  assert(newFile.document_id !== index.document_id);
  run(
    "extract",
    talk,
    "--scene",
    scene_id,
    input,
    "--resolve",
    "detach",
    "--no-previews",
  );
  await tool("extract_scene", {
    expected_revision: rev,
    scene_id,
    filename: "sample.dzss",
    resolve: "detach",
    no_previews: true,
  });
  const args = {
    expected_revision: rev,
    package_id: "sample.dzss",
    slide_id,
    mode: "page",
  };
  const review = await tool("preflight_insert_scene", args);
  assert(!review.review.issues);
  assert.equal((await tool("get_document_index")).revision, rev);
  const result = await tool("insert_scene", args);
  await assert.rejects(tool("insert_scene", args), /CONFLICT/);
  const rendered = await tool("wait_for_render_settle", {
    slide_id: result.slide_id,
    step_index: 0,
    timeout_ms: 15000,
  });
  await tool("release_preview", { preview_id: rendered.preview_id });
  await tool("save_document", {
    expected_revision: result.revision,
    no_previews: true,
  });
  assert.equal(
    run("validate", resolve(output, "working.dzs"), "--full").pageCount,
    6,
  );
  assert.equal(
    (await tool("validate_package", { package_id: "sample.dzss" })).valid,
    true,
  );
});
await session(
  talk,
  async ({ tool }) => {
    const r = await tool("get_capabilities");
    assert.equal(r.files.package_grants[0].package_id, "detail.dzss");
    const ok = await tool("preflight_insert_scene", {
      expected_revision: r.revision,
      package_id: "detail.dzss",
      mode: "page",
    });
    assert(!ok.review.issues);
  },
  [input],
);
console.log("DZS MCP checks passed");

import { fileURLToPath } from "node:url";
import assert from "node:assert/strict";
import { readFileSync, existsSync } from "node:fs";
import { resolve } from "node:path";
import { session } from "./mcp-client.mjs";

// Run the published JSON requests unchanged except for session revisions.
const guide = readFileSync(new URL("../docs/mcp.md", import.meta.url), "utf8");
const calls = [...guide.matchAll(/```json\r?\n([\s\S]*?)```/g)].map((m) =>
  JSON.parse(m[1]),
);
assert.equal(calls.length, 6);
await session(
  fileURLToPath(new URL("../examples/geometry.deziro.json", import.meta.url)),
  async ({ tool, output }) => {
    const cap = await tool("get_capabilities"),
      before = await tool("get_document");
    assert.equal(cap.schema_version, "2.0.0");
    assert.equal(cap.export_enabled, true);
    assert.equal(cap.revision, before.revision);
    const request = (i, revision) => ({
      ...calls[i],
      expected_revision: revision,
    });
    const args = request(0, cap.revision);
    const checked = await tool("validate_commands", args);
    assert.equal(checked.revision, cap.revision);
    assert.equal((await tool("get_document")).revision, cap.revision);
    const commit = await tool("mutate_scene", args);
    assert.equal(commit.applied, 2);
    const revision = commit.revision;
    assert(revision > cap.revision);
    await assert.rejects(tool("mutate_scene", args), /CONFLICT/);
    const proof = await tool("wait_for_render_settle", request(1, revision));
    try {
      assert(proof.ready);
      assert.equal(proof.revision, revision);
      assert(proof.bounds.title);
      assert.equal(
        readFileSync(proof.capture_target).toString("ascii", 1, 4),
        "PNG",
      );
    } finally {
      await tool("release_preview", { preview_id: proof.preview_id });
      assert(!existsSync(proof.capture_target));
    }
    const res = await tool("export_document", request(2, revision));
    assert.deepEqual(res.files, ["summary.html"]);
    assert.equal(res.pages, 3);
    const html = readFileSync(resolve(output, res.files[0]), "utf8");
    assert(html.includes(args.commands[1].patch.content));
    for (const slide of before.document.slides)
      assert(!html.includes(slide.note));
    const next = await tool("history", request(3, revision));
    assert(next.revision > revision);
    const after = await tool("get_document");
    assert.equal(after.revision, next.revision);
    assert.deepEqual(after.document, before.document);
    console.log(
      "MCP guide passed: report, conflict, isolated capture, export and undo",
    );
  },
);

await session(
  fileURLToPath(new URL("../examples/dzs/geometry.dzs", import.meta.url)),
  async ({ tool, output }) => {
    const cap = await tool("get_capabilities", { file_protocol: "dzs/1.0" });
    assert.equal(cap.files.protocol, "dzs/1.0");
    assert.deepEqual(cap.files.package_grants.map((p) => p.package_id).sort(), [
      "minimal.dzss",
      "minimal.dzst",
    ]);
    const before = await tool("get_document_index");
    const args = { ...calls[4], expected_revision: before.revision };
    const preview = await tool("preflight_insert_scene", args);
    assert(!preview.review.issues);
    assert.equal(preview.revision, before.revision);
    const inserted = await tool("insert_scene", args);
    const saved = await tool("save_as", {
      ...calls[5],
      expected_revision: inserted.revision,
    });
    const path = resolve(output, calls[5].filename);
    assert(existsSync(path));
    const reopened = await tool("get_document_index", {
      package_id: saved.package_id,
    });
    assert.equal(reopened.document_id, saved.document_id);
    assert.equal(reopened.slides.length, before.slides.length + 1);
    assert(reopened.slides.some((s) => s.slide_id === inserted.slide_id));
    console.log("MCP guide passed: DZS inputs, preview, insertion and Save As");
  },
  [
    fileURLToPath(new URL("../examples/dzs/minimal.dzss", import.meta.url)),
    fileURLToPath(new URL("../examples/dzs/minimal.dzst", import.meta.url)),
  ],
);

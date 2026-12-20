import { session } from "./mcp-client.mjs";
import assert from "node:assert/strict";
import { readFileSync, existsSync } from "node:fs";
import { resolve } from "node:path";
import { createHash } from "node:crypto";

// Reuse the desktop scenario to keep command and UI assertions in sync.
const fixture = JSON.parse(
  readFileSync(new URL("./testdata/book.json", import.meta.url), "utf8"),
);
await session(process.argv[3], async ({ tool, output }) => {
  const rev = async () => (await tool("get_capabilities")).revision;
  const start = await rev();
  let current = start;
  const read = async (suffix) =>
    (await tool("get_step_state", { slide_id: "qa" + suffix, step_index: 0 })).S
      .elements;
  const commit = async (...commands) => {
    const args = { expected_revision: current, commands };
    const before = await tool("validate_commands", args);
    assert.equal(before.revision, current);
    const applied = await tool("mutate_scene", args);
    assert.equal(applied.applied, commands.length);
    assert(applied.revision > current);
    current = applied.revision;
    return applied;
  };
  const undo = async () => {
    const res = await tool("history", {
      expected_revision: current,
      direction: "undo",
    });
    assert(res.revision > current);
    current = res.revision;
  };
  const preview = async (suffix) => {
    const p = await tool("wait_for_render_settle", {
      slide_id: "qa" + suffix,
      step_index: 0,
      expected_revision: current,
      timeout_ms: 12000,
    });
    try {
      const bytes = readFileSync(p.capture_target);
      assert(bytes.length > 7000);
      assert(Object.keys(p.bounds).length > 0);
      return createHash("sha256").update(bytes).digest("hex");
    } finally {
      await tool("release_preview", { preview_id: p.preview_id });
      assert(!existsSync(p.capture_target));
    }
  };
  await commit(...fixture.initial);
  const triples = await read("Layout");
  const changed = await commit({
    type: "apply_layout",
    slide_id: "qaLayout",
    layout_id: "compare",
  });
  assert(changed.warnings.some((w) => w.code === "UNPLACED_CONTENT"));
  const halves = await read("Layout");
  assert.equal(
    Object.keys(triples).filter(
      (id) => halves[id]?.visible === false && triples[id].visible !== false,
    ).length,
    2,
  );
  await undo();
  assert.deepEqual(await read("Layout"), triples);
  const old = await read("South"),
    image = await preview("South");
  assert.equal(old.ref.content, "Plot 1");
  assert.equal(old.label.style.fontFamily, "sans-serif");
  assert.equal(old.label.style.color, "#7847ae");
  await commit(...fixture.edits);
  const edited = await read("South");
  assert.equal(edited.label.style.fontFamily, "monospace");
  assert.equal(edited.label.style.color, "#146850");
  assert.equal(edited.local.style.fontFamily, "serif");
  assert.equal(edited.local.style.color, "#336699");
  for (const id of ["plot", "sheet"])
    assert.equal(edited[id]["x-dataset"].rows[0].values.y, 23);
  assert.notEqual(image, await preview("South"));
  assert.equal(edited.ref.content, "Plot 1");
  const route = "qaShort";
  await commit(...fixture.order);
  const toc = (await read("Agenda")).contents.content;
  assert(!toc.includes("QA Layout"));
  assert(
    toc.indexOf("QA North") > toc.indexOf("QA South") &&
      toc.includes("QA South"),
  );
  assert.equal((await read("South")).ref.content, "Plot 2");
  for (const ext of ["html", "png", "pdf"]) {
    const res = await tool("export_document", {
      filename: "qa." + ext,
      expected_revision: current,
      route,
    });
    assert.equal(res.pages, 3);
    assert.equal(res.files.length, ext === "png" ? 3 : 1);
    for (const name of res.files) {
      const bytes = readFileSync(resolve(output, name));
      assert(bytes.length > 1000);
      assert(!bytes.includes("PRIVATE_NOTES_SENTINEL"));
      if (ext === "html") assert(!bytes.includes("QA Layout"));
    }
  }
  await undo();
  assert.deepEqual(await read("South"), edited);
  await undo();
  assert.deepEqual(await read("South"), old);
  await undo();
  assert.equal(await rev(), current);
  await assert.rejects(read("Layout"), /NOT_FOUND/);
  console.log(
    "MCP layouts, undo, inheritance, shared chart data, page order, previews and short-route delivery passed",
  );
});

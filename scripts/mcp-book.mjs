import { session } from "./mcp-client.mjs";
import assert from "node:assert/strict";
import { readFileSync, existsSync } from "node:fs";
import { resolve } from "node:path";
import { createHash } from "node:crypto";

const record = (collection, record) => ({
  type: "upsert_record",
  collection,
  record,
});
const scene = (suffix, elements, slide = {}) => ({
  type: "insert_slide",
  section_id: "qaSection",
  slide: {
    id: "qa" + suffix,
    title: "QA " + suffix,
    note: "PRIVATE_NOTES_SENTINEL",
    masterId: "qaMaster",
    ...slide,
  },
  scene: { id: "qaScene" + suffix, base: { elements }, steps: [] },
});
const master = (fontFamily, color) =>
  record("masters", {
    id: "qaMaster",
    pageNumbers: true,
    accent: color,
    sectionProgress: true,
    styles: { "*": { fontFamily }, Heading: { color } },
  });
const data = (val) =>
  record("datasets", {
    id: "qaData",
    columns: [
      { id: "x", title: "Sample" },
      { id: "y", title: "Count" },
    ],
    rows: [
      { id: "a", values: { x: "East", y: val } },
      { id: "b", values: { x: "West", y: 12 } },
    ],
  });
const graphics = (suffix) =>
  scene(suffix, [
    {
      id: "plot",
      type: "chart",
      x: 36,
      y: 120,
      w: 640,
      h: 410,
      datasetId: "qaData",
      data: { x: "x", series: ["y"], chartType: "bar" },
    },
    {
      id: "sheet",
      type: "table",
      x: 710,
      y: 120,
      w: 520,
      h: 370,
      datasetId: "qaData",
      data: { threeLine: true },
    },
    {
      id: "label",
      type: "text",
      content: "Sample " + suffix,
      x: 40,
      y: 20,
      w: 600,
      h: 72,
      role: "Heading",
    },
    {
      id: "local",
      type: "text",
      role: "Heading",
      content: "Override",
      x: 710,
      y: 20,
      w: 430,
      h: 72,
      style: { color: "#336699", fontFamily: "serif" },
    },
    {
      id: "ref",
      type: "reference",
      referenceKey: { sceneId: "qaSceneNorth", elementId: "plot" },
      data: { prefix: "Plot " },
      x: 80,
      y: 568,
      w: 230,
      h: 76,
    },
  ]);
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
  await commit(
    {
      type: "insert_section",
      section: { id: "qaSection", title: "Checks" },
      after_section_id: null,
    },
    master("sans-serif", "#7847ae"),
    data(8),
    scene("Layout", [], { layoutId: "cards" }),
    graphics("North"),
    graphics("South"),
    scene("Agenda", [
      {
        id: "contents",
        type: "reference",
        data: { variant: "agenda", limit: 3 },
        x: 50,
        y: 90,
        w: 1070,
        h: 470,
      },
    ]),
  );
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
  await commit(master("monospace", "#146850"), data(23));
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
  await commit(
    { type: "move_slide", slide_id: "qaSouth", after_slide_id: "qaLayout" },
    { type: "update_slide", slide_id: "qaLayout", patch: { hidden: true } },
    record("routes", {
      id: route,
      slideIds: ["qaNorth", "qaSouth", "qaAgenda"],
    }),
  );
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

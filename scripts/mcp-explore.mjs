import { fileURLToPath } from "node:url";
import { session } from "./mcp-client.mjs";
import { existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";

await session(
  fileURLToPath(new URL("../examples/explore.deziro.json", import.meta.url)),
  async ({ tool, output }) => {
    const start = await tool("get_document");
    const inspect = async (spec) => {
      const p = await tool("wait_for_render_settle", {
        step_index: 0,
        timeout_ms: 20000,
        ...spec,
      });
      try {
        assert.equal(p.revision, start.revision);
        assert.equal(
          p.capture_source,
          process.env.DZS_TEST_GUI || process.env.MYGO_CLI
            ? "mygo.CapturePage"
            : "chromium.headless",
        );
        const bytes = readFileSync(p.capture_target);
        assert(bytes.length > 10000);
        assert.equal(bytes.toString("ascii", 1, 4), "PNG");
      } finally {
        await tool("release_preview", { preview_id: p.preview_id });
      }
      assert(!existsSync(p.capture_target));
      return p;
    };
    const base = { scene_id: "root", step_index: 1, position_ms: 430 };
    const pose = [
      { type: "activate", elementId: "info" },
      { type: "fan", spacing: 90 },
      { type: "camera", camera: { tiltX: 12, tiltY: 8 } },
    ];
    const deep = [
      ...pose,
      { type: "activate", elementId: "tick1" },
      { type: "activate", elementId: "middle" },
    ];
    const ref = await inspect({ ...base, interactions: pose });
    const child = await inspect({ ...base, interactions: deep });
    assert.deepEqual(child.state.stack, ["root", "origin"]);
    assert.equal(child.state.scene_id, "zoom");
    assert(child.bounds.center);
    const again = await inspect({
      ...base,
      interactions: [...deep, { type: "return" }, { type: "return" }],
    });
    assert.deepEqual(again.state.stack, []);
    assert.deepEqual(again.state.camera, ref.state.camera);
    assert.equal(again.state.position_ms, 430);
    assert.deepEqual(again.bounds, ref.bounds);
    const matrix = { scene_id: "matrix", stage: "motion", progress: 0.58 };
    const actions = [
      { type: "activate", elementId: "dot", viewId: "view1" },
      { type: "track", locked: true },
    ];
    const snapshot = await inspect({ ...matrix, interactions: actions });
    assert(snapshot.state.columns.view2.missing);
    assert.equal(snapshot.state.columns.view1.step, 2);
    assert(Math.abs(snapshot.state.columns.view1.ms - 104) < 1e-6);
    assert.equal(snapshot.state.highlights.length, 4);
    assert(snapshot.state.tracking);
    assert(snapshot.bounds["view0/dot"]);
    assert(!snapshot.bounds["view2/dot"]);
    assert.deepEqual(Object.keys(snapshot.views).sort(), [
      "view0",
      "view1",
      "view3",
    ]);
    const single = { type: "compare", mode: "single", ids: ["view1"] };
    const pair = await inspect({
      ...matrix,
      mode: "pair",
      view_ids: ["view0", "view1"],
      interactions: [
        ...actions,
        single,
        { type: "columnStep", viewId: "view1", step: 3 },
      ],
    });
    assert.equal(pair.state.columns.view1.step, 3);
    assert.deepEqual(pair.state.columns.view3, snapshot.state.columns.view3);
    assert.deepEqual(Object.keys(pair.views).sort(), ["view0", "view1"]);
    await assert.rejects(
      inspect({ ...matrix, stage: "oops" }),
      /STAGE_CONFLICT/,
    );
    const result = await tool("export_document", {
      ...matrix,
      interactions: actions,
      expected_revision: start.revision,
      filename: "compare.png",
      width: 1280,
    });
    assert.equal(result.pages, 1);
    assert(readFileSync(resolve(output, "compare.png")).length > 12000);
    const after = await tool("get_document");
    assert.equal(after.revision, start.revision);
    assert.deepEqual(after.document, start.document);
    console.log(
      "MCP nested exploration, exact return, comparison stage, tracking and export passed",
    );
  },
);

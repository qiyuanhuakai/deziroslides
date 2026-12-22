import { execFileSync } from "node:child_process";
import { copyFileSync, existsSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import assert from "node:assert/strict";
import { session } from "./mcp-client.mjs";

const auto = process.env.MYGO_CLI;
await session(
  "examples/traversal.deziro.json",
  async ({ tool, tools, output }) => {
    assert(
      tools.some((t) => t.name === "history") &&
        tools.some((t) => t.name === "export_document"),
    );
    const capabilities = await tool("get_capabilities");
    assert(
      capabilities.command_names.includes("insert_slide") &&
        capabilities.command_schema.oneOf.length ===
          capabilities.command_names.length,
    );
    const doc = await tool("get_document");
    assert.equal(doc.document.schemaVersion, "2.0.0");
    assert(capabilities.export_enabled);
    const requestExport = (filename) =>
      tool("export_document", { expected_revision: doc.revision, filename });
    await requestExport("out.html");
    await assert.rejects(requestExport("out.html"), /OUTPUT_EXISTS/);
    await assert.rejects(requestExport("../out.html"), /INVALID_OUTPUT_NAME/);
    await requestExport("edit.deziro.json");
    assert.deepEqual(
      JSON.parse(readFileSync(resolve(output, "edit.deziro.json"), "utf8")),
      doc.document,
    );
    const p = await tool("wait_for_render_settle", {
      step_index: 2,
      timeout_ms: 10000,
    });
    try {
      assert.equal(p.revision, doc.revision);
      assert.equal(p.step_id, "step_2");
      assert(
        p.bounds?.A?.length === 4 &&
          Array.isArray(p.layout) &&
          Array.isArray(p.fonts),
      );
      assert(existsSync(p.capture_target));
      const image = readFileSync(p.capture_target);
      assert.equal(image.readUInt32BE(0), 0x89504e47);
      assert(image.readUInt32BE(16) >= 1000 && image.readUInt32BE(20) >= 600);
      assert(image.length > 12000, "empty preview");
      copyFileSync(p.capture_target, ".tmp/preview.png");
      console.log(
        "Captured",
        p.automation_window ?? p.capture_source,
        p.step_id,
      );
      if (auto) {
        const cli = (...args) =>
          execFileSync(auto, [...args, "--session", "slidesmcp"], {
            encoding: "utf8",
            windowsHide: true,
          });
        cli("open", "--socket", resolve(output, "test.sock"));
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
    const state = await tool("get_step_state", {
      slide_id: summary.slide_id,
      step_index: 2,
    });
    assert.equal(state.step_id, "step_2");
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
  },
);

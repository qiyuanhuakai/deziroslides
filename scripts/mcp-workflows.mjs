// Run from any writable folder with Node 22+ and the installed dzs binary.
// Only generated examples are read. No application settings or existing
// files are changed. All writes (including test receipts) are isolated.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { session } from "./mcp-client.mjs";

const cli = process.argv[2] ?? "dzs";
process.argv[2] = cli;
mkdirSync(".tmp", { recursive: true });
const home = mkdtempSync(resolve(".tmp", "author-demo-"));
Object.assign(process.env, { APPDATA: home, XDG_CONFIG_HOME: home });
delete process.env.DZS_TEST_GUI;
delete process.env.MYGO_CLI;
const initial = resolve(home, "sample.dzs");
execFileSync(cli, ["new", initial, "--example", "flow", "--language", "en"], {
  windowsHide: true,
});
const write = (ref, args) => ({ ...ref, request_id: randomUUID(), ...args });
async function open(tool) {
  const cap = await tool("get_capabilities", { file_protocol: "dzs/1.0" });
  assert(
    cap.authoring?.tools.includes("preflight_changes") && cap.export_enabled,
  );
  const ref = { document_id: cap.document_id, expected_revision: cap.revision };
  const context = await tool("get_authoring_context", ref);
  const { slide_id, scene_id } = context.pages[0];
  const summary = await tool("get_scene_summary", { scene_id, step_index: 0 });
  return { ref, slide_id, scene_id, summary };
}
const handoff = async (tool, output, revision, stem) => {
  const file = stem + ".dzs";
  const { files } = await tool("export_document", {
    expected_revision: revision,
    filename: stem + ".html",
    reading: true,
  });
  assert(
    readFileSync(resolve(output, files[0]), "utf8").includes(
      "From order to dispatch",
    ),
  );
  await tool("save_as", { expected_revision: revision, filename: file });
  return resolve(output, file);
};

// 1. Outline -> editable component -> sampled check -> direct commit.
let draft;
await session(initial, async ({ tool, output }) => {
  const { ref, scene_id, slide_id, summary } = await open(tool);
  const {
    items: [heading],
  } = await tool("query_semantics", { scene_id, role: "title" });
  const steps = summary.steps.map((s) => s.step_id);
  const plan = await tool("plan_narrative", {
    materials: [
      { id: "demo", citation: "Illustrative order, no measured values" },
    ],
    outline: [
      {
        id: "start",
        slideId: slide_id,
        title: "Dispatch",
        question: "Who is responsible?",
        conclusion: "Each arrow passes responsibility.",
        materialId: "demo",
        visual: "Flow",
        durationMs: 30000,
      },
    ],
    beats: [
      {
        scene_id,
        id: "handoff",
        title: "Handoffs",
        stepIds: steps,
        materialId: "demo",
      },
    ],
  });
  assert.deepEqual(plan.gaps, []);
  const candidate = await tool("preflight_changes", {
    ...ref,
    mode: "direct",
    operations: [
      ...plan.operations,
      {
        type: "set_parameter",
        scene_id,
        instance_id: heading.instance_id,
        parameter_id: "heading",
        value: "From order to dispatch",
      },
    ],
  });
  assert.equal(candidate.skipped, 0);
  assert(candidate.ready);
  const inspect = await tool("inspect_visuals", {
    ...ref,
    preflight_id: candidate.preflight_id,
    slide_id,
    states: "all",
  });
  assert(inspect.ok, JSON.stringify(inspect.layout.issues));
  const change = await tool(
    "apply_changes",
    write(ref, { preflight_id: candidate.preflight_id }),
  );
  draft = await handoff(tool, output, change.revision, "draft");
  console.log(
    "1. New editable source and HTML",
    draft,
    inspect.layout.statesChecked,
    "samples",
  );
});

// 2. Reopen without chat history. Only propose a second route.
// Outside this example, hand the proposal ID and digest to the local author.
await session(draft, async ({ tool }) => {
  const { ref, scene_id, summary } = await open(tool);
  const stops = summary.steps.map((s) => s.step_id);
  assert.equal(stops.length, 3);
  const ticket = await tool("preflight_changes", {
    ...ref,
    mode: "proposal",
    scope: { scene_ids: [scene_id], create_routes: true },
    task_constraints: { preserve_layout: true },
    operations: [
      {
        type: "derive_route",
        scene_id,
        target_route: "brief",
        stops: [stops[0], stops[2]],
        preserve_source: true,
      },
    ],
  });
  const review = await tool(
    "create_proposal",
    write(ref, { preflight_id: ticket.preflight_id }),
  );
  assert(review.pending_review);
  const { proposal_id, digest } = review;
  const check = await tool("inspect_visuals", {
    ...ref,
    proposal_id,
    route: "brief",
    states: "all",
  });
  assert(check.ok, JSON.stringify(check.layout.issues));
  assert.equal(check.layout.stopsChecked, 3); // initial frame + two stops
  const status = await tool("get_proposal", { proposal_id });
  assert.equal(status.digest, digest);
  const active = await tool("get_authoring_context", ref);
  assert(!active.routes?.some((v) => v.id === "brief"));
  console.log(
    "2. Two-stop proposal awaits review. The full route still has",
    stops.length,
    "steps.",
  );
});

// 3. A second edit wins the race. Keep the new caption, recheck a
// disjoint edit and verify the receipt before retrying the identical call.
await session(draft, async ({ tool, output }) => {
  const { ref, scene_id, summary } = await open(tool);
  const footer = summary.elements.find((v) => v.id === "footer");
  const patch = (patch) => ({
    type: "update_base_element",
    scene_id,
    element_id: footer.id,
    patch,
  });
  const plan = await tool("preflight_changes", {
    ...ref,
    mode: "direct",
    operations: [patch({ content: footer.text + " Follow the order." })],
  });
  const earlier = await tool(
    "apply_changes",
    write(ref, { preflight_id: plan.preflight_id }),
  );
  assert(earlier.revision > ref.expected_revision);
  await assert.rejects(
    tool("preflight_changes", {
      ...ref,
      operations: [patch({ content: "Obsolete wording" })],
    }),
    /CONFLICT/,
  );
  const current = await open(tool);
  const caption = current.summary.elements.find((v) => v.id === footer.id);
  assert(caption.text.includes("Follow the order."));
  // The author's example decision is to keep this caption and change its color.
  const updated = await tool("preflight_changes", {
    ...current.ref,
    mode: "direct",
    scope: {
      scene_ids: [scene_id],
      element_ids: [footer.id],
      properties: ["style"],
    },
    operations: [patch({ style: { color: "#304C7B" } })],
  });
  assert.equal(updated.skipped, 0);
  const report = await tool("inspect_visuals", {
    ...current.ref,
    preflight_id: updated.preflight_id,
    scene_id,
    step_index: 0,
  });
  assert(report.ok && report.candidate);
  const request = write(current.ref, { preflight_id: updated.preflight_id });
  const done = await tool("apply_changes", request);
  const status = await tool("get_change_status", {
    document_id: ref.document_id,
    request_id: request.request_id,
  });
  assert.equal(status.status, "committed");
  assert(status.matches_current);
  assert.equal((await tool("apply_changes", request)).revision, done.revision);
  const state = await tool("get_step_state", { scene_id, step_index: 0 });
  assert.equal(state.S.elements[footer.id].content, caption.text);
  assert.equal(state.S.elements[footer.id].style.color, "#304C7B");
  console.log(
    "3. Conflict recovered. One write, current caption retained.",
    await handoff(tool, output, done.revision, "recovered"),
  );
});

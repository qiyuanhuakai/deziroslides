import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { session } from "./mcp-client.mjs";

mkdirSync(".tmp", { recursive: true });
const home = mkdtempSync(resolve(".tmp", "public-author-"));
const file = resolve(home, "intro.dzs");
execFileSync(
  process.argv[2],
  ["new", file, "--example", "flow", "--language", "en"],
  { windowsHide: true },
);
const settings = resolve(home, "settings");
mkdirSync(settings);
Object.assign(process.env, { APPDATA: settings, XDG_CONFIG_HOME: settings });
const env = async (tool) => {
  const cap = await tool("get_capabilities");
  assert.equal(cap.authoring.approval, "local_author_only");
  assert.equal(cap.authoring.selection, false);
  assert(cap.export.formats.includes("mp4"));
  return { document_id: cap.document_id, expected_revision: cap.revision };
};
const write = (ref, fields) => ({
  ...ref,
  request_id: randomUUID(),
  ...fields,
});
let pending, request;
await session(file, async ({ tool, tools, output }) => {
  const ref = await env(tool);
  for (const name of [
    "inspect_visuals",
    "apply_changes",
    "query_semantics",
    "resolve_proposal",
  ])
    assert(tools.some((t) => t.name === name));
  const ctx = await tool("get_authoring_context", { ...ref, limit: 1 });
  assert(!ctx.selection);
  assert.equal(ctx.next_offset, 1);
  const { scene_id, slide_id } = ctx.pages[0];
  const {
    items: [heading],
  } = await tool("query_semantics", { scene_id, role: "title" });
  const { items } = await tool("trace_dependencies", {
    path: heading.path,
    direction: "upstream",
  });
  assert(items.some((s) => s.includes(heading.entity_id)));
  const plan = await tool("plan_narrative", {
    outline: [{ id: "point", title: "One idea", slideId: slide_id }],
  });
  assert(plan.gaps.some((g) => g.field === "source"));
  assert.equal(plan.persisted, false);
  const patch = {
    type: "update_base_element",
    scene_id,
    element_id: "footer",
    patch: { x: 88, content: "One change, one decision." },
  };
  const suggestion = await tool("preflight_changes", {
    ...ref,
    mode: "suggest",
    operations: [patch],
  });
  await assert.rejects(
    tool("mutate_scene", {
      expected_revision: ref.expected_revision,
      commands: [patch],
    }),
    /READ_ONLY_TASK/,
  );
  await assert.rejects(
    tool(
      "apply_changes",
      write(ref, { preflight_id: suggestion.preflight_id }),
    ),
    /READ_ONLY_TASK/,
  );
  await tool("end_task", write(ref, { task_id: suggestion.task_id }));
  const scope = { scene_ids: [scene_id], properties: ["text"] };
  const local = await tool("preflight_changes", {
    ...ref,
    scope,
    operations: [patch],
    reason: "Clarify the caption",
  });
  assert.equal(local.mode, "direct");
  assert.equal(local.groups[0].skipped[0].command_index, 0);
  assert(
    local.groups[0].skipped[0].impact_chain.includes(
      local.groups[0].skipped[0].path,
    ),
  );
  await assert.rejects(
    tool("preflight_changes", { ...ref, scope: {}, operations: [patch] }),
    /TASK_MISMATCH/,
  );
  const checked = await tool("validate_commands", {
    expected_revision: ref.expected_revision,
    commands: [patch],
  });
  assert.deepEqual(checked.skipped, local.groups[0].skipped);
  const report = await tool("inspect_visuals", {
    ...ref,
    preflight_id: local.preflight_id,
    slide_id,
    step_index: 0,
    capture: true,
    target: "native",
  });
  assert(report.candidate);
  assert.equal(report.preview.ready, true);
  assert.equal(report.layout.renderer, report.preview.capture_source);
  assert.equal(report.layout.renderer, "mygo.offscreen");
  const shot = report.preview.capture_target;
  assert.equal(readFileSync(shot).toString("ascii", 1, 4), "PNG");
  await tool("release_preview", { preview_id: report.preview.preview_id });
  assert(!existsSync(shot));
  const sample = await tool("inspect_visuals", {
    ...ref,
    preflight_id: local.preflight_id,
    scene_id,
    step_index: 1,
    position_ms: 20,
    width: 640,
    height: 360,
    capture: true,
    target: "html",
  });
  assert.equal(sample.layout.renderer, "chromium.headless");
  assert.equal(sample.preview.capture_source, sample.layout.renderer);
  assert.deepEqual(sample.layout.viewport, [640, 360]);
  assert.equal(sample.layout.statesChecked, 1);
  assert.equal(sample.preview.state.position_ms, 20);
  const png = readFileSync(sample.preview.capture_target);
  assert.equal(png.readUInt32BE(16), 640);
  assert.equal(png.readUInt32BE(20), 360);
  await tool("release_preview", { preview_id: sample.preview.preview_id });
  request = write(ref, { preflight_id: local.preflight_id });
  const edit = await tool("apply_changes", request);
  assert.equal(edit.applied, 1);
  const replay = await tool("apply_changes", request);
  assert(replay.replayed && replay.revision === edit.revision);
  await assert.rejects(
    tool("apply_changes", { ...request, preflight_id: "stale" }),
    /REQUEST_ID_REUSED/,
  );
  await tool("export_document", {
    filename: "review.html",
    expected_revision: edit.revision,
  });
  assert(
    readFileSync(resolve(output, "review.html"), "utf8").includes(
      patch.patch.content,
    ),
  );
  const undo = await tool("history", {
    expected_revision: edit.revision,
    direction: "undo",
  });
  assert(
    !JSON.stringify(await tool("get_document")).includes(patch.patch.content),
  );
  const next = { ...ref, expected_revision: undo.revision };
  const change = await tool("preflight_changes", {
    ...next,
    groups: [
      { id: "first", operations: [patch] },
      {
        id: "other",
        requires: ["first"],
        operations: [
          {
            type: "set_parameter",
            scene_id,
            instance_id: heading.instance_id,
            parameter_id: "heading",
            value: "Five observations",
          },
        ],
      },
    ],
  });
  assert.equal(change.mode, "proposal");
  const p = await tool(
    "create_proposal",
    write(next, { preflight_id: change.preflight_id }),
  );
  assert(p.pending_review);
  pending = { proposal_id: p.proposal_id, digest: p.digest };
  await assert.rejects(
    tool("history", { expected_revision: undo.revision, direction: "redo" }),
    /PROPOSAL_REQUIRED/,
  );
  assert(
    !JSON.stringify(await tool("get_document")).includes("Five observations"),
  );
  console.log(
    "MCP scoped edits, isolated preview, retry, HTML and single undo passed",
    report.layout.renderer,
    report.preview.capture_source,
  );
});
await session(file, async ({ tool }) => {
  const base = await env(tool);
  const status = await tool("get_change_status", {
    document_id: base.document_id,
    request_id: request.request_id,
  });
  assert.equal(status.status, "committed");
  assert.equal(status.matches_current, false);
  await assert.rejects(
    tool("apply_changes", request),
    /REQUEST_STATUS_REQUIRED/,
  );
  const review = await tool("get_proposal", {
    proposal_id: pending.proposal_id,
  });
  assert.equal(review.digest, pending.digest);
  const decision = await tool(
    "resolve_proposal",
    write(base, { ...pending, action: "accept" }),
  );
  assert.equal(decision.approval, "local_author_only");
  assert.equal(decision.status, "pending_review");
  assert.deepEqual(await env(tool), base);
  console.log("MCP restart, local review and private task boundary passed");
});

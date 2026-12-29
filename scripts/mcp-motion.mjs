import { session } from "./mcp-client.mjs";
import assert from "node:assert/strict";
import { existsSync, readFileSync } from "node:fs";
import { createHash } from "node:crypto";

// Use the public three-page fixture. Trigger the actual authoring protocol over stdio.
await session("examples/route.deziro.json", async ({ tool, tools }) => {
  for (const name of [
    "get_motion_catalog",
    "get_motion_targets",
    "preflight_motion",
    "apply_motion",
  ])
    assert(tools.some((t) => t.name === name));
  const cap = await tool("get_motion_catalog");
  assert.equal(cap.version, 1);
  const catalog = cap.catalog["x-catalog"];
  assert.equal(Object.keys(catalog).length, 52);
  assert.equal(catalog.shapePath.channel, "shape");
  assert.ok(cap.features.includes("motion.contours.v1"));
  const capabilities = await tool("get_capabilities");
  for (const feature of [
    "motion.contours.v1",
    "science.diagrams.v1",
    "science.events.v1",
    "authoring.parameters.v2",
  ])
    assert.ok(capabilities.content_features.includes(feature));
  assert.ok(tools.some((t) => t.name === "preview_algorithm"));
  for (const command of ["rebuild_algorithm", "pair_terms", "set_parameter"])
    assert.ok(capabilities.command_names.includes(command));
  assert.ok(cap.features.includes("motion.timeline.v1"));
  assert.ok(cap.features.includes("motion.keyframes.v1"));
  assert.ok(cap.features.includes("motion.sequence.v1"));
  assert.equal(cap.catalog["x-properties"]["camera.focus"].type, "vector");
  const targets = () =>
    tool("get_motion_targets", { scene_id: "sceneA", step_index: 0 });
  const before = await targets();
  const orb = before.targets.find((t) => t.id === "orb");
  assert.equal(orb.key, "common");
  assert.deepEqual(orb.path, ["sceneA", "orb"]);
  assert.equal(before.steps.length, 0);
  const plan = JSON.parse(
    readFileSync(
      new URL("../examples/motion-plan.json", import.meta.url),
      "utf8",
    ),
  );
  const args = { expected_revision: before.revision, plan };
  const track = structuredClone(args);
  const action = {
    kind: "keyframes",
    id: "trackOpacity",
    version: 1,
    targets: ["orb"],
    property: "opacity",
    keys: [
      { t: 0, value: 1 },
      { t: 0.6, value: 0.4, ease: "smooth" },
      { t: 1, value: 1 },
    ],
  };
  track.plan.steps[0].actions = [action];
  const probe = await tool("preflight_motion", track);
  assert.ok(probe.requiredFeatures.includes("motion.keyframes.v1"));
  action.keys[1].value = 5;
  await assert.rejects(tool("preflight_motion", track), /KEYFRAME_VALUE/);
  assert.deepEqual(await targets(), before);
  const check = await tool("preflight_motion", args);
  assert.deepEqual(
    check.order.map((a) => [a.start, a.end]),
    [
      [0, 800],
      [0, 800],
      [0, 300],
      [0, 280],
    ],
  );
  assert.equal(check.durationMs, 1080);
  assert.equal(check.stops.length, 2);
  assert.ok(check.requiredFeatures.includes("motion.timeline.v1"));
  assert.deepEqual(await targets(), before);
  const invalid = structuredClone(args);
  invalid.plan.steps[1].actions[0].targets = ["absent"];
  await assert.rejects(
    tool("apply_motion", { ...invalid, request_id: "invalid" }),
    /MOTION_TARGET/,
  );
  assert.deepEqual(await targets(), before);
  const request = { ...args, request_id: "demo-v1" };
  const result = await tool("apply_motion", request);
  assert.equal(result.revision, before.revision + 1);
  const again = await tool("apply_motion", request);
  assert.ok(again.replayed);
  assert.equal(result.revision, again.revision);
  await assert.rejects(
    tool("apply_motion", { ...invalid, request_id: "demo-v1" }),
    /REQUEST_ID_REUSED/,
  );
  await assert.rejects(
    tool("apply_motion", { ...args, request_id: "new" }),
    /CONFLICT/,
  );
  const after = await targets();
  assert.equal(after.steps.length, 2);
  assert.equal(after.steps[0].motion[0].style, "Technical");
  const frame = async (position_ms) => {
    const shot = await tool("wait_for_render_settle", {
      expected_revision: result.revision,
      slide_id: "A",
      step_index: 1,
      position_ms,
      timeout_ms: 15000,
    });
    try {
      assert(shot.ready);
      assert(
        Array.isArray(shot.layers) &&
          Array.isArray(shot.matches) &&
          shot.renderers.length > 0,
      );
      assert(Object.keys(shot.bounds).length > 0);
      const png = readFileSync(shot.capture_target);
      assert.equal(png.subarray(1, 4).toString(), "PNG");
      return createHash("sha256").update(png).digest("hex");
    } finally {
      await tool("release_preview", { preview_id: shot.preview_id });
      assert(!existsSync(shot.capture_target));
    }
  };
  const frames = new Set();
  for (const t of [0, 400, 800]) frames.add(await frame(t));
  assert.equal(frames.size, 3);
  const undone = await tool("history", {
    expected_revision: result.revision,
    direction: "undo",
  });
  assert.deepEqual(await targets(), { ...before, revision: undone.revision });
  const directory = await tool("get_capabilities");
  for (const name of [
    "edit_text_range",
    "edit_part",
    "edit_grid",
    "edit_timeline",
  ]) {
    assert(directory.command_names.includes(name));
  }
  const changes = {
    expected_revision: undone.revision,
    scene_id: "sceneA",
    commands: [
      {
        type: "edit_text_range",
        element_id: "title",
        start: 0,
        end: 6,
        expected: "Origin",
        replacement: "Start",
      },
      {
        type: "insert_step",
        after_step_id: null,
        step: {
          id: "alpha",
          ops: [],
          motion: [
            {
              ...action,
              keys: [
                { t: 0, value: 1 },
                { t: 1, value: 0 },
              ],
            },
          ],
        },
      },
      {
        type: "edit_timeline",
        operation: "insert_key",
        step_id: "alpha",
        action_id: action.id,
        key_time: 0.5,
        patch: { value: 0.75 },
      },
    ],
  };
  await tool("validate_commands", changes);
  const text = async (slide_id) =>
    (await tool("get_step_state", { slide_id, step_index: 0 })).S.elements.title
      .content;
  assert.equal(await text("A"), "Origin");
  const edited = await tool("mutate_scene", changes);
  assert.equal(edited.applied, 3);
  assert.equal((await targets()).steps[0].motion[0].keys[1].value, 0.75);
  assert.equal(await text("A"), "Start");
  assert.equal(await text("B"), "Motion");
  await assert.rejects(
    tool("mutate_scene", {
      ...changes,
      expected_revision: edited.revision,
      commands: [
        {
          ...changes.commands[2],
          operation: "patch_key",
          expected: 0.75,
          patch: { value: 0.9 },
        },
        { ...changes.commands[0], end: 5, expected: "stale" },
      ],
    }),
    /CONFLICT/,
  );
  assert.equal((await targets()).steps[0].motion[0].keys[1].value, 0.75);
  await tool("history", {
    direction: "undo",
    expected_revision: edited.revision,
  });
  assert.equal(await text("A"), "Origin");
  assert.equal((await targets()).steps.length, 0);
  console.log(
    "Motion catalog, atomic plan, idempotent retry, three native samples and single undo passed",
  );
});

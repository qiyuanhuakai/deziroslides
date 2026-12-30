// Compare the production WASM decoder + sampler with the last script-based
// desktop evaluator on the same compiled inputs. No private slides or snapshots.
import "./boot";
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { Deck, release, type Packet } from "../engine/browser";
import { openDocument } from "../engine/wasm";
import type { Plan, Obj } from "../engine/plan";
import { bind } from "./reference/nativeFrame";

function close(a: unknown, b: unknown, where: string) {
  if (a === b) return;
  if (Array.isArray(a) && Array.isArray(b)) {
    assert.equal(a.length, b.length, where);
    for (let i = 0; i < a.length; i++) close(a[i], b[i], where + "[" + i + "]");
    return;
  }
  // Float32 coordinates in the native painter and float64 in CSS.
  if (
    typeof a === "number" &&
    typeof b === "number" &&
    Math.abs(a - b) <= Math.max(0.0001, Math.abs(b) * 1e-7)
  )
    return;
  assert.deepEqual(a, b, where);
}
function compare(p: Packet, old: Obj, where: string) {
  assert.ok(!old.error, where + " " + old.error);
  for (const k of ["step", "scene", "time", "background"] as const)
    close(p[k], old[k], where + " " + k);
  close(
    p.nodes.map((n) => n.id),
    old.nodes.map((n: Obj) => n.id),
    where + " visible order",
  );
  p.nodes.forEach((n, i) => {
    const ref = old.nodes[i],
      el = p.state.elements[n.id],
      label = where + "/" + n.id + " ";
    for (const field of ["alpha", "box", "z", "source"] as const)
      close(n[field], ref[field], label + field);
    if (n.wire) {
      close(n.wire.path, ref.path, label + "path");
      close(n.wire.draw, ref.draw, label + "draw");
    } else {
      close(n.transform, ref.transform, label + "transform");
      close(n.corners, ref.quad, label + "quad");
      const text =
        n.text ?? (n.back ? el.backContent : (el.content ?? el.text));
      close(text ?? "", ref.text ?? "", label + "caption");
      if (n.plot) {
        close(
          n.plot.items.map((s) => [
            s.id,
            s.content,
            s.q.x,
            s.q.y,
            s.q.height,
            s.focus,
          ]),
          ref.plot.items.map((s: Obj) => [
            s.id,
            s.content,
            s.q.x,
            s.q.y,
            s.q.height,
            s.focus,
          ]),
          label + "series",
        );
      }
    }
  });
  const panes = p.panes ?? [];
  close(
    panes.map((v) => v.id),
    (old.panes ?? []).map((v: Obj) => v.id),
    where + " visible panes",
  );
  panes.forEach((v, i) => {
    const match = old.panes[i];
    for (const field of ["sceneId", "box", "clip", "pose", "opacity"] as const)
      close(v[field], match[field], where + " " + field);
    assert.equal(!!v.packet, !!match.frame);
    if (v.packet) compare(v.packet, match.frame, where + "/" + v.id);
  });
}

test("Go/WASM agrees with RC.3 geometry, public content, step order and pane clocks", (t) => {
  const examples = new URL("../../examples/", import.meta.url);
  let frames = 0;
  function sample(plan: Plan, name: string) {
    const ref = bind(JSON.stringify({ version: 1, plan }));
    const deck = new Deck(plan);
    try {
      for (let i = 0; i <= plan.steps.length; i++) {
        for (const fraction of [0, 0.21, 0.5, 0.853, 1]) {
          const ms = (plan.steps[i - 1]?.durationMs ?? 0) * fraction;
          const opts =
            fraction === 0.21
              ? { handles: true, preview: true, simulate: true }
              : fraction === 1
                ? { preview: true }
                : {};
          const old = JSON.parse(ref(i, ms, JSON.stringify(opts)));
          const packet = deck.render(i, ms, opts);
          compare(packet, old, name + " stop " + i + " at " + ms + "ms");
          frames++;
        }
      }
    } finally {
      release(plan);
    }
  }
  for (const file of readdirSync(examples).filter((f) =>
    f.endsWith(".deziro.json"),
  )) {
    const plan = openDocument(readFileSync(new URL(file, examples)));
    sample(plan, file);
    for (const [sid, sub] of Object.entries(
      plan.document.meta["x-subplans"] ?? {},
    ))
      sample(sub as Plan, file + "/" + sid);
  }
  assert.ok(frames >= 200);
  t.diagnostic(frames + " comparable frames");
});

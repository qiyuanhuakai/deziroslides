import assert from "node:assert/strict";
import test from "node:test";
import { planFeed } from "./feed.mjs";

const manifest =
  (version, props = {}) =>
  (path) =>
    Buffer.from(
      JSON.stringify({
        version,
        target: path.split("/").pop().slice(7, -5),
        proof: "checked",
        signature: "checked",
        signature2: "checked",
        ...props,
      }),
    );

test("mirror only writes the four files for the requested channel", () => {
  for (const [version, prefix] of [
    ["0.5.0-rc.3", "preview/"],
    ["0.5.0", ""],
  ]) {
    const read = manifest(version);
    const { status, additions } = planFeed("v" + version, read, (path) => {
      assert.ok(path.startsWith(prefix + "update-"));
      return null;
    });
    assert.equal(status, "publish");
    assert.equal(new Set(additions.map((x) => x.path)).size, 4);
    for (const { path, contents } of additions) {
      assert.ok(path.startsWith(prefix + "update-"));
      assert.deepEqual(Buffer.from(contents, "base64"), read(path));
    }
  }
});

test("release reruns cannot replace a newer feed or rewrite existing versions", () => {
  for (const [a, b, want] of [
    ["0.5.0-rc.10", "0.5.0-rc.2", "publish"],
    ["0.5.0-rc.2", "0.5.0-rc.10", "older"],
    ["0.6.0-rc.1", "0.5.0-rc.9999", "publish"],
    ["0.5.0-rc.3", "0.5.0-rc.3", "current"],
    ["0.4.22", "0.5.0", "older"],
    ["0.5.0", "0.5.0", "current"],
    ["1.0.0", "0.9.99", "publish"],
  ]) {
    const plan = planFeed("v" + a, manifest(a), manifest(b));
    assert.equal(plan.status, want);
    assert.equal(plan.additions.length, want === "publish" ? 4 : 0);
  }
  const v = "0.5.0-rc.3";
  assert.throws(
    () => planFeed("v" + v, manifest(v), manifest(v, { proof: "other" })),
    /refusing/,
  );
});

test("reject malformed tags, misplaced or incomplete sets and unsigned candidates", () => {
  const v = "0.5.0-rc.3";
  for (const bad of [
    "0.5.0-rc.0",
    "0.5.0-rc.01",
    "0.5.0-rc.10000",
    "0.5.0-beta.1",
    "0.5.0/latest",
  ]) {
    assert.throws(() => planFeed("v" + bad, manifest(bad), () => null));
  }
  for (const props of [
    { target: "linux-arm64" },
    { version: "0.5.0" },
    { proof: "" },
    { signature: "" },
    { signature2: "" },
  ]) {
    assert.throws(() => planFeed("v" + v, manifest(v, props), () => null));
  }
  assert.throws(
    () => planFeed("v" + v, manifest(v), manifest("0.4.22")),
    /inconsistent/,
  );
  assert.throws(
    () =>
      planFeed("v" + v, manifest(v), (path) =>
        path.includes("windows") ? manifest(v)(path) : null,
      ),
    /inconsistent/,
  );
});

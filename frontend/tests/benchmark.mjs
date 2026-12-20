// Run with node tests/benchmark.mjs <path-to-built-app> [rounds]
// in frontend/. Includes one additional warm-up round.
import { chromium } from "playwright";
import { execFileSync } from "node:child_process";
import { mkdirSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { cpus, totalmem, platform, release } from "node:os";
import { performance } from "node:perf_hooks";
const app = resolve(process.argv[2]),
  root = resolve(process.env.BENCH_OUT ?? "../.tmp");
mkdirSync(root, { recursive: true });
const count = Number(process.argv[3] ?? 3);
if (!Number.isInteger(count) || count < 1)
  throw Error("expected positive round count");
const elements = [],
  steps = [];
for (let i = 0; i < 80; i++)
  elements.push({
    type: "text",
    id: "t" + i,
    x: 20 + (i % 20) * 63,
    y: 20 + Math.floor(i / 20) * 27,
    w: 56,
    h: 24,
    content: "v" + i,
    style: { fontSize: 18 },
  });
for (let i = 0; i < 60; i++)
  elements.push({
    type: "shape",
    shape: "pill",
    id: "a" + i,
    x: 30 + (i % 10) * 124,
    y: 147 + Math.floor(i / 10) * 90,
    w: 62,
    h: 44,
    text: String(i),
    backContent: "F" + i,
    style: { fontSize: 20 },
  });
for (let i = 0; i < 60; i++)
  elements.push({
    type: "edge",
    id: "e" + i,
    from: "a" + i,
    to: "a" + ((i + 1) % 60),
  });
for (let j = 1; j <= 100; j++) {
  const ops = [];
  for (let i = 0; i < 30; i++) {
    const set =
      i < 20
        ? {
            x: 30 + (i % 10) * 124 + 22 * (j % 2),
            y: 147 + Math.floor(i / 10) * 90 + 14 * (j % 2),
          }
        : { rotateY: 180 * (j % 2) };
    ops.push({
      op_id: "u" + j + "_" + i,
      action: "update",
      targetId: "a" + i,
      at: 0,
      set,
      anim: { type: i < 20 ? "morph" : "flip3d", duration: 800 },
    });
  }
  ops.push({
    op_id: "c" + j,
    action: "camera",
    to: { x: 640 - 12 * (j % 2), tiltX: 8 * (j % 2), zoom: 1 + 0.02 * (j % 2) },
    at: 0,
    anim: { type: "camera3d", duration: 800 },
  });
  steps.push({ id: "s" + j, ops });
}
const input = resolve(root, "bench.deziro.json"),
  output = resolve(root, "bench.html");
writeFileSync(
  input,
  JSON.stringify({
    schemaVersion: "1.0.0",
    meta: {},
    base: { elements },
    steps,
  }),
);
execFileSync(app, ["export", input, output, "--overwrite"], {
  windowsHide: true,
});
const boot = performance.now();
const browser = await chromium.launch({
  channel: process.env.BENCH_BROWSER || undefined,
  args: ["--enable-precise-memory-info"],
});
try {
  const page = await browser.newPage({
    viewport: { width: 1920, height: 1080 },
    deviceScaleFactor: 1,
    offline: true,
  });
  page.on("pageerror", (e) => console.error(e.message));
  const open = performance.now();
  await page.goto(pathToFileURL(output).href);
  await page.waitForSelector("[data-id=a0]");
  await page.evaluate(async () => {
    await document.fonts.ready;
    await new Promise((r) =>
      requestAnimationFrame(() => requestAnimationFrame(r)),
    );
  });
  const now = performance.now();
  const env = await page.evaluate(() => {
    const gl = document.createElement("canvas").getContext("webgl"),
      dbg = gl?.getExtension("WEBGL_debug_renderer_info");
    return {
      agent: navigator.userAgent,
      renderer: dbg ? gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) : "unknown",
      ratio: devicePixelRatio,
      viewport: [innerWidth, innerHeight],
      fonts: getComputedStyle(document.querySelector("[data-id=t0]"))
        .fontFamily,
    };
  });
  Object.assign(env, {
    os: platform() + " " + release(),
    processor: cpus()[0]?.model,
    ramGiB: totalmem() / 2 ** 30,
    version: browser.version(),
    launchAndLoadMs: now - boot,
    loadMs: now - open,
  });
  const rounds = [];
  console.log(env);
  for (let i = 0; i <= count; i++) {
    const run = await page.evaluate(async () => {
      const raf = () => new Promise((r) => requestAnimationFrame(r));
      const key = (k) =>
        window.dispatchEvent(new KeyboardEvent("keydown", { key: k }));
      const go = (n) => {
        for (const d of String(n)) key(d);
        key("Enter");
      };
      await document.fonts.ready;
      go(0);
      await raf();
      const sample = document.querySelector("[data-id=a0]"),
        before = sample.style.transform;
      const painted = document.querySelector("#screen .frame").dataset;
      let total = 0,
        elapsed = 0,
        peakUsedJSHeapBytes = 0;
      for (let j = 0; j < 100; j++) {
        const start = performance.now();
        key("ArrowRight");
        if (+painted.stepIndex !== j + 1)
          throw Error("unexpected step " + painted.stepIndex);
        let last = -1;
        while (painted.playback === "playing") {
          await raf();
          const pos = Number(painted.positionMs);
          if (pos > last && pos <= 800) {
            total++;
            last = pos;
          }
          if (performance.now() - start > 5000) throw Error("step timed out");
        }
        if (last !== 800) throw Error("frame did not settle");
        elapsed += performance.now() - start;
        peakUsedJSHeapBytes = Math.max(
          peakUsedJSHeapBytes,
          performance.memory?.usedJSHeapSize ?? 0,
        );
      }
      const seeks = [];
      for (let j = 0; j < 100; j++) {
        const n = ((37 * j) % 100) + 1,
          t = performance.now();
        go(n);
        await raf();
        await raf();
        if (
          document.querySelector("[data-id=a20]").textContent !==
          (n % 2 ? "F20" : "20")
        )
          throw Error("seek failed at " + n);
        seeks.push(performance.now() - t);
      }
      go(0);
      if (before !== sample.style.transform) throw Error("base drift");
      return {
        fps: (total * 1000) / elapsed,
        maxSeekMs: Math.max(...seeks),
        p95SeekMs: [...seeks].sort((a, b) => a - b)[
          Math.ceil(seeks.length * 0.95) - 1
        ],
        peakUsedJSHeapBytes: peakUsedJSHeapBytes || null,
        frames: total,
        elapsed,
        baseRestored: true,
      };
    });
    console.log(i === 0 ? "warmup" : "round " + i, run);
    if (i > 0 && (run.maxSeekMs > 100 || run.fps < 60)) process.exitCode = 1;
    rounds.push(run);
    writeFileSync(
      resolve(root, "benchmark.json"),
      JSON.stringify({ env, rounds }, null, 2),
    );
  }
} finally {
  await browser.close();
}

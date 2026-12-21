// Run with node frontend/tests/benchmark-motion.mjs [output-directory].
// --quick performs a smoke pass, --software disables GL, --leaks-only skips timing.
// Synthetic inputs only. Benchmark results are local and never embedded in a deck.
import { fileURLToPath } from "node:url";
import { resolve } from "node:path";
import { mkdirSync, writeFileSync } from "node:fs";
import { buildSync } from "esbuild";
import { chromium } from "playwright";
import assert from "node:assert/strict";
const root = fileURLToPath(new URL("../", import.meta.url));
const args = process.argv.slice(2),
  quick = args.includes("--quick"),
  software = args.includes("--software");
const dir = resolve(
  args.find((x) => !x.startsWith("--")) ??
    resolve(root, "../.tmp/benchmark-motion"),
);
mkdirSync(dir, { recursive: true });
const cfg = {
  viewport: { width: 1600, height: 900 },
  deviceScaleFactor: 1,
  offline: true,
};
const { outputFiles } = buildSync({
  stdin: {
    contents: `
 import { Deck } from './engine/plan'
 import { Scene } from './engine/scene'
 import { Display } from './engine/display'
 import { AtlasView } from './engine/atlasView'
 import { preferBackend } from './engine/motion/effects'
 Object.assign(window,{Deck,Scene,Display,AtlasView,preferBackend})`,
    loader: "ts",
    resolveDir: root,
  },
  loader: { ".woff2": "dataurl", ".woff": "dataurl", ".ttf": "dataurl" },
  bundle: true,
  write: false,
  format: "iife",
  platform: "browser",
  outfile: "bench.js",
});
const browser = await chromium.launch({
  channel: process.env.SLIDES_BENCH_CHANNEL || undefined,
  args: [
    "--enable-precise-memory-info",
    ...(software ? ["--disable-webgl", "--disable-gpu"] : []),
  ],
});
const record = (id, v) =>
  writeFileSync(resolve(dir, id + ".json"), JSON.stringify(v, null, 2));
const mark = (id) => writeFileSync(resolve(dir, "current"), id);
async function setup() {
  const page = await browser.newPage(cfg);
  await page.setContent(
    '<!doctype html><body style="margin:0;overflow:hidden"><main></main>',
  );
  for (const f of outputFiles)
    if (f.path.endsWith(".css")) await page.addStyleTag({ content: f.text });
    else await page.addScriptTag({ content: f.text });
  await page.evaluate(() => {
    window.state = { textures: 0, created: 0, refs: [] };
    if (window.WebGL2RenderingContext) {
      const g = WebGL2RenderingContext.prototype;
      for (const op of ["createTexture", "deleteTexture"]) {
        const fn = g[op];
        g[op] = function (...args) {
          const tex = fn.apply(this, args);
          if (op === "createTexture" && tex) {
            state.textures++;
            state.created++;
          }
          if (op === "deleteTexture" && args[0]) state.textures--;
          return tex;
        };
      }
    }
    window.buildLoad = (kind, mode) => {
      const host = document.createElement("div");
      host.style.cssText = "position:relative;width:100vw;height:100vh";
      document.querySelector("main").append(host);
      const remember = (type, object) =>
        state.refs.push({ type, ref: new WeakRef(object) });
      remember("host", host);
      if (kind === "atlas") {
        const offset = 10000000;
        const items = Array.from({ length: 100 }, (_, i) => ({
          id: "tile" + i,
          title: "Slide " + (i + 1),
          chapter: "",
          section: "",
          scene: "scene" + i,
          number: i + 1,
          index: i,
          x: offset + (i % 10) * 1420,
          y: offset + Math.floor(i / 10) * 820,
          w: 1280,
          h: 720,
        }));
        const atlas = new AtlasView(host, { t: (s) => s, select: () => {} });
        remember("atlas", atlas);
        atlas.update(
          items,
          items.map((t) => t.id),
          [items[0].id],
        );
        return {
          paint(t) {
            const p = Math.sin(t / 1800);
            atlas.c = {
              x: offset + 7100 + 3100 * p,
              y: offset + 4100 + 1650 * Math.sin(t / 1100),
              zoom: 0.097 + 0.14 * p * p,
            };
            atlas.draw();
          },
          report: () => ({ backend: "Canvas+DOM", objects: atlas.nodes.size }),
          dispose() {
            atlas.destroy();
            host.remove();
          },
        };
      }
      preferBackend(mode);
      const elements = {};
      const dot = (id, x, y) =>
        (elements[id] = {
          id,
          type: "shape",
          x,
          y,
          w: 12,
          h: 12,
          style: { bg: "#3f81ec" },
        });
      dot("source", 90, 450);
      const curves = kind === "curves";
      if (curves) {
        for (let i = 0; i < 20; i++) {
          dot("l" + i, 130, 50 + i * 41);
          dot("r" + i, 1440, 50 + i * 41);
        }
        for (let i = 0; i < 200; i++) {
          const id = "line" + i;
          elements[id] = {
            id,
            type: "edge",
            from: "l" + (i % 20),
            to: "r" + ((i + Math.floor(i / 20)) % 20),
            curve: 12 + (i % 10) * 6,
            style: { color: "#436999", strokeWidth: 1.5 },
            "x-anchor": {},
          };
        }
      }
      const span = 60000;
      const spec = {
        version: 1,
        id: "move",
        durationMs: span,
        targets: ["source"],
        ease: "linear",
        ...(curves
          ? { kind: "camera.orbit", targets: [], amount: 22, axis: "y" }
          : {
              kind: "particles",
              count: 2000,
              seed: 239,
              trail: 0.015,
              feather: 3,
              color: "#2b77de",
              rate: 12,
              amount: 5,
              path: [
                { x: 90, y: 450 },
                { x: 400, y: 80 },
                { x: 1000, y: 840 },
                { x: 1510, y: 450 },
              ],
            }),
      };
      const camera = {
        x: 800,
        y: 450,
        zoom: 1,
        tiltX: 0,
        tiltY: 0,
        roll: 0,
        perspective: 1900,
      };
      const plan = {
        base: { elements, camera, order: Object.keys(elements) },
        document: {
          meta: { viewport: { width: 1600, height: 900 } },
          steps: [{ id: "motion", ops: [] }],
        },
        steps: [
          {
            durationMs: span,
            tracks: [],
            motion: [{ start: 0, end: span, spec }],
          },
        ],
      };
      const scene = new Scene(new Deck(plan), host),
        display = new Display(scene);
      remember("scene", scene);
      remember("viewer", display);
      const stage = scene.stage;
      return {
        paint(t) {
          display.draw(1, 4500 + (t % 50000));
        },
        report() {
          return {
            backend: stage.dataset.backend,
            fallback: stage.dataset.fallback,
            objects: curves ? scene.lines.size : scene.effects.batch.count / 2,
            path: curves
              ? scene.lines.get("line83")?.firstElementChild?.getAttribute("d")
              : undefined,
          };
        },
        dispose() {
          for (const c of host.querySelectorAll("canvas"))
            remember("buffer", c);
          display.destroy();
          host.remove();
        },
      };
    };
  });
  return page;
}
async function run(kind, mode) {
  const page = await setup();
  const key = kind + "-" + mode,
    results = [];
  const env = await page.evaluate(
    ({ kind, mode }) => {
      const c = document.createElement("canvas").getContext("webgl2");
      const d = c?.getExtension("WEBGL_debug_renderer_info"),
        gpu = d ? c.getParameter(d.UNMASKED_RENDERER_WEBGL) : null;
      c?.getExtension("WEBGL_lose_context")?.loseContext();
      window.load = buildLoad(kind, mode);
      return {
        gpu,
        dpr: devicePixelRatio,
        agent: navigator.userAgent,
        width: innerWidth,
        height: innerHeight,
      };
    },
    { kind, mode },
  );
  for (let i = 0; i <= (quick ? 1 : 3); i++) {
    mark(key + "-" + i);
    const sample = await page.evaluate(
      async (ms) => {
        const raf = () => new Promise((r) => requestAnimationFrame(r));
        const stamp = [],
          cost = [];
        const start = await raf();
        let t = 0,
          next = 0,
          peakJS = 0,
          initial;
        while (t < ms - 0.25) {
          const now = await raf();
          if (now - start < next - 0.25) continue;
          t = now - start;
          next = Math.max(
            next + 1000 / 60,
            ((1 + Math.floor(t / (1000 / 60))) * 1000) / 60,
          );
          const t0 = performance.now();
          load.paint(t);
          cost.push(performance.now() - t0);
          stamp.push(t0);
          if (!initial) initial = load.report();
          if (stamp.length % 12 === 1)
            peakJS = Math.max(peakJS, performance.memory.usedJSHeapSize);
        }
        const gaps = stamp.slice(1).map((t, i) => t - stamp[i]);
        const percentile = (arr) =>
          arr.slice().sort((a, b) => a - b)[
            Math.max(Math.ceil(0.95 * arr.length) - 1, 0)
          ];
        const { path, ...details } = load.report();
        return {
          ...details,
          fps: (1000 * gaps.length) / (stamp.at(-1) - stamp[0]),
          p95: percentile(gaps),
          paint: percentile(cost),
          long: gaps.filter((d) => d > 50).length,
          peakJS,
          frames: stamp.length,
          moving: path ? initial.path !== path : undefined,
        };
      },
      quick ? 700 : i ? 20000 : 3500,
    );
    console.log(
      key,
      i,
      sample.backend,
      sample.objects,
      sample.fps.toFixed(2),
      sample.p95.toFixed(2),
      sample.long,
      sample.fallback ?? "",
    );
    if (kind === "curves") {
      assert.equal(sample.objects, 200);
      assert.equal(sample.moving, true);
    }
    if (kind === "atlas")
      assert.ok(sample.objects > 0 && sample.objects <= 100);
    if (kind === "particles") {
      assert.equal(sample.objects, 2000);
      assert.match(sample.backend, /^(WebGL2|Canvas)$/);
      if (software || mode === "compatGPU")
        assert.equal(sample.backend, "Canvas");
      if (software && mode !== "compatGPU")
        assert.equal(sample.fallback, "GL_UNAVAILABLE");
    }
    if (i) results.push(sample);
  }
  await page.evaluate(() => load.dispose());
  await page.close();
  record(key, { env, results });
}
async function checkRelease() {
  const page = await setup(),
    cdp = await page.context().newCDPSession(page);
  mark("release");
  const results = [];
  for (let i = 0; i <= 20; i++) {
    await page.evaluate(async () => {
      for (const k of ["atlas", "curves", "particles"]) {
        const a = buildLoad(k, "forceGPU");
        a.paint(310);
        await new Promise((r) => requestAnimationFrame(r));
        a.paint(1730);
        a.dispose();
      }
    });
    await page.evaluate(
      () =>
        new Promise((r) =>
          requestAnimationFrame(() => requestAnimationFrame(r)),
        ),
    );
    await cdp.send("HeapProfiler.collectGarbage");
    const data = await cdp.send("Memory.getDOMCounters");
    const live = await page.evaluate(() => ({
      heap: performance.memory.usedJSHeapSize,
      textures: state.textures,
      created: state.created,
      instances: state.refs.filter((o) => o.ref.deref()).map((o) => o.type),
      active: document.querySelectorAll("main *,canvas").length,
    }));
    results.push({ i, ...data, ...live });
    if (i % 5 === 0) console.log("release", i, JSON.stringify(results.at(-1)));
  }
  record("release", results);
  const last = results.at(-1),
    first = results[1];
  assert.equal(last.textures, 0);
  assert.equal(last.active, 0);
  assert.ok(last.instances.length <= first.instances.length + 1);
  assert.ok(last.jsEventListeners <= first.jsEventListeners + 1);
  assert.ok(last.nodes <= first.nodes + 10);
  await page.close();
}
try {
  if (!args.includes("--leaks-only")) {
    for (const mode of ["autoGPU", "compatGPU", "forceGPU"])
      await run("particles", mode);
    for (const k of ["curves", "atlas"]) await run(k, "autoGPU");
  }
  await checkRelease();
} finally {
  await browser.close();
}

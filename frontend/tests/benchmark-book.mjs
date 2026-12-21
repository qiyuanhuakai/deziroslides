// From frontend: node tests/benchmark-book.mjs <e2e executable> [pages|linked]
import { chromium } from "playwright";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { cpus, totalmem, platform, release } from "node:os";
import { performance } from "node:perf_hooks";

const app = resolve(process.argv[2]),
  mode = process.argv[3] ?? "both";
if (!["pages", "linked", "both"].includes(mode))
  throw Error("select pages, linked or both");
const root = resolve(process.env.BENCH_OUT ?? "../.tmp/benchmark");
mkdirSync(root, { recursive: true });
const profile = mkdtempSync(resolve(root, "profile-"));
const env = {
  ...process.env,
  APPDATA: profile,
  WEBVIEW2_USER_DATA_FOLDER: resolve(profile, "webview"),
  XDG_CONFIG_HOME: profile,
  XDG_DATA_HOME: profile,
};
const system = {
  os: platform() + " " + release(),
  processor: cpus()[0]?.model,
  ramGiB: totalmem() / 2 ** 30,
};
const write = (file, obj) => {
  const path = resolve(root, file);
  writeFileSync(path, JSON.stringify(obj, null, 2) + "\n");
  return path;
};
const list = (count, map) => Array.from({ length: count }, (_, i) => map(i));
function book(slides, scenes) {
  return {
    schemaVersion: "2.0.0",
    meta: { title: "Benchmark", viewport: { width: 1280, height: 720 } },
    sections: [{ id: "main", slideIds: slides.map((s) => s.id) }],
    slides,
    scenes,
  };
}
const palette = ["#3863be", "#188371", "#bd5c29", "#863883"];
function pages() {
  const slides = list(100, (i) => ({
    id: "p" + i,
    title: "Page " + (i + 1),
    sceneId: "s" + i,
  }));
  const scenes = slides.map(({ sceneId: id, title }, i) => ({
    id,
    base: {
      elements: [
        {
          id: "marker",
          type: "text",
          content: title,
          x: 60,
          y: 36,
          w: 1000,
          h: 72,
          style: { fontSize: 48 },
        },
        ...list(20, (j) => ({
          id: "node" + j,
          type: "shape",
          shape: "rect",
          x: 70 + 230 * (j % 5),
          y: 144 + Math.floor(j / 5) * 134,
          w: 206,
          h: 106,
          text: i + 1 + " / " + (j + 1),
          style: {
            fontSize: 24,
            color: "#ffffff",
            bg: palette[(i + j) % 4],
            radius: 18,
          },
        })),
      ],
    },
    steps: [],
  }));
  const file = write("pages.deziro.json", book(slides, scenes));
  const start = Date.now();
  const output = execFileSync(app, [file], {
    windowsHide: true,
    timeout: 200000,
    env: { ...env, SLIDES_BENCH: "pages" },
    encoding: "utf8",
  });
  const report = JSON.parse(output.trim().split("\n").at(-1));
  Object.assign(report.env, system, {
    launchAndLoadMs: report.env.coldStartEpochMs - start,
  });
  delete report.env.coldStartEpochMs;
  write("pages.json", report);
  console.log(
    "Native editor",
    report.env,
    report.rounds.map(({ timings, ...stats }) => stats),
    {
      peakUsedJSHeapBytes: report.peakUsedJSHeapBytes,
      peakGoHeapBytes: report.peakGoHeapBytes,
      peakThumbnailCount: report.peakThumbnailCount,
    },
  );
  if (report.rounds[1].p95Ms > 200) process.exitCode = 1;
}
if (mode !== "linked") pages();

async function linked() {
  const duration = Number(process.env.BENCH_MS ?? 30000);
  if (!Number.isFinite(duration) || duration < 2500)
    throw Error("BENCH_MS must be at least 2500");
  const stages = list(6, (i) => ({ id: "phase" + i, title: "Stage " + i }));
  const lane = list(4, (k) => ({
    id: "lane" + k,
    base: {
      elements: list(50, (i) => ({
        id: "dot" + i,
        type: "shape",
        shape: "rect",
        x: 514 + (i % 5) * 54,
        y: 84 + Math.floor(i / 5) * 58,
        w: 36,
        h: 36,
        text: String(i + 1),
        style: { fontSize: 14, color: "#ffffff", bg: palette[k], radius: 10 },
      })),
    },
    steps: list(5, (i) => ({
      id: "s" + i,
      ops: [
        {
          action: "update",
          op_id: "n" + i,
          targetId: "dot0",
          set: { text: "S" + (i + 1) },
        },
      ],
    })),
  }));
  const matrix = {
    id: "matrix",
    mode: "four",
    linked: true,
    base: { elements: [] },
    stages,
    views: lane.map((l, i) => ({
      id: "view" + i,
      sceneId: l.id,
      title: "View " + (i + 1),
      region: { x: 474, y: 0, w: 332, h: 720 },
      stages: Object.fromEntries(stages.map((s, j) => [s.id, j])),
    })),
    steps: stages.slice(1).map((s) => ({ ...s, ops: [] })),
  };
  const source = write(
    "linked.deziro.json",
    book([{ id: "p", title: "Linked", sceneId: matrix.id }], [matrix, ...lane]),
  );
  const file = resolve(root, "linked.html");
  execFileSync(app, ["export", source, file, "--overwrite"], {
    env,
    windowsHide: true,
  });
  const start = performance.now();
  const browser = await chromium.launch({
    channel: process.env.BENCH_BROWSER || undefined,
    args: ["--enable-precise-memory-info"],
  });
  try {
    const width = Number(process.env.BENCH_WIDTH ?? 1920);
    const page = await browser.newPage({
      offline: true,
      viewport: { width, height: Math.round((width * 9) / 16) },
      deviceScaleFactor: 1,
    });
    const errors = [];
    page.on("pageerror", (e) => errors.push(e.message));
    const load = performance.now();
    await page.goto(pathToFileURL(file).href);
    await page.locator("#screen [data-view=view3] [data-id=dot49]").waitFor();
    await page.evaluate(async () => {
      await document.fonts.ready;
      await new Promise((r) =>
        requestAnimationFrame(() => requestAnimationFrame(r)),
      );
    });
    const now = performance.now();
    const environment = await page.evaluate(() => {
      const gl = document.createElement("canvas").getContext("webgl");
      const dbg = gl?.getExtension("WEBGL_debug_renderer_info");
      return {
        agent: navigator.userAgent,
        ratio: devicePixelRatio,
        viewport: [innerWidth, innerHeight],
        renderer: dbg
          ? gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL)
          : "unknown",
        fonts: getComputedStyle(
          document.querySelector("#screen [data-id=dot0]"),
        ).fontFamily,
      };
    });
    Object.assign(environment, system, {
      version: browser.version(),
      launchAndLoadMs: now - start,
      loadMs: now - load,
    });
    const cell = await page
      .locator("#screen [data-view=view0] .compare-canvas")
      .boundingBox();
    const center = { x: cell.x + cell.width / 2, y: cell.y + cell.height / 2 };
    await page.mouse.move(center.x, center.y);
    // Slide playback and Ctrl zoom are separate gestures. Sending a wheel
    // while a pointer is held must not interfere with the active drag.
    const movement = async (pan, duration) => {
      if (pan) {
        await page.keyboard.down("Shift");
        await page.mouse.down();
      }
      const measured = await page.evaluate(
        async ({ x, y, duration, pan }) => {
          const panes = [...document.querySelectorAll("#screen .compare-cell")];
          const contents = panes.map((cell) => [
            ...cell.querySelectorAll(".atom"),
          ]);
          if (
            panes.length !== 4 ||
            contents.some((items) => items.length !== 50)
          )
            throw Error("object count");
          const visible = () =>
            contents.every((items, k) => {
              const pane = panes[k]
                .querySelector(".compare-canvas")
                .getBoundingClientRect();
              return items.every((el) => {
                const rect = el.getBoundingClientRect();
                return (
                  rect.width > 0 &&
                  rect.height > 0 &&
                  rect.top >= pane.top &&
                  rect.left >= pane.left &&
                  rect.bottom <= pane.bottom &&
                  rect.right <= pane.right &&
                  getComputedStyle(el).visibility === "visible"
                );
              });
            });
          if (!visible()) throw Error("objects outside viewport");
          const frame = () => new Promise((r) => requestAnimationFrame(r));
          const poses = () =>
            contents.map(
              (group) =>
                group[0].style.transform +
                "|" +
                group[0].closest(".stage").style.transform,
            );
          const first = contents[0][0];
          let last = poses(),
            peak = 0,
            zoom = 0;
          const loop = async (ms) => {
            const start = performance.now();
            const samplesMs = [];
            let frames = 0,
              updates = 0,
              samples = 0,
              since = 0,
              t = 0,
              lo = 1e6,
              hi = 0,
              min = 1e6,
              max = 0;
            while (t < ms) {
              const u = t / 680;
              const pointer = {
                clientX: x + 12 * Math.cos(u),
                clientY: y + 15 * Math.sin(u),
                buttons: 1,
                bubbles: true,
                cancelable: true,
                shiftKey: true,
              };
              if (pan)
                panes[0].dispatchEvent(
                  new PointerEvent("pointermove", { ...pointer, pointerId: 1 }),
                );
              const next = 0.05 * (1 - Math.cos(1.34 * u));
              if (!pan)
                panes[0].dispatchEvent(
                  new WheelEvent("wheel", {
                    ...pointer,
                    ctrlKey: true,
                    buttons: 0,
                    shiftKey: false,
                    deltaY: (zoom - next) / 0.002,
                  }),
                );
              zoom = next;
              await frame();
              const changed = poses();
              if (changed.every((s, i) => s !== last[i])) frames++;
              if (changed.some((s) => s !== changed[0]))
                throw Error("diverging transforms");
              last = changed;
              updates++;
              peak = Math.max(peak, performance.memory?.usedJSHeapSize ?? 0);
              const elapsed = performance.now() - start;
              samplesMs.push(elapsed - t);
              t = elapsed;
              if (t >= since) {
                if (!visible())
                  throw Error("viewport clipped a shape during motion");
                samples++;
                since = t + 180;
                const r = first.getBoundingClientRect();
                lo = Math.min(lo, r.width);
                hi = Math.max(hi, r.width);
                min = Math.min(min, r.y);
                max = Math.max(max, r.y);
              }
            }
            if (pan ? max - min < 15 : hi - lo < 2)
              throw Error(
                "camera did not " +
                  (pan ? "pan" : "zoom") +
                  " ranges " +
                  (hi - lo) +
                  ", " +
                  (max - min),
              );
            return {
              elapsed: t,
              frames,
              updates,
              visibilitySamples: samples,
              scaleRatio: hi / lo,
              verticalRangePx: max - min,
              fps: (frames * 1000) / t,
              p95Ms: samplesMs.sort((a, b) => a - b)[
                Math.ceil(samplesMs.length * 0.95) - 1
              ],
              longFrames: samplesMs.filter((n) => n > 25).length,
            };
          };
          return {
            warmup: await loop(2500),
            measurement: await loop(duration),
            peakUsedJSHeapBytes: peak || null,
          };
        },
        { ...center, duration, pan },
      );
      if (pan) {
        await page.mouse.up();
        await page.keyboard.up("Shift");
      }
      return measured;
    };
    const pan = await movement(true, duration / 2);
    const zoom = await movement(false, duration / 2);
    const combine = (k) => {
      const a = pan[k],
        b = zoom[k];
      return {
        elapsed: a.elapsed + b.elapsed,
        frames: a.frames + b.frames,
        updates: a.updates + b.updates,
        visibilitySamples: a.visibilitySamples + b.visibilitySamples,
        scaleRatio: b.scaleRatio,
        verticalRangePx: a.verticalRangePx,
        fps: (1000 * (a.frames + b.frames)) / (a.elapsed + b.elapsed),
        pan: a,
        zoom: b,
      };
    };
    const motion = {
      warmup: combine("warmup"),
      measurement: combine("measurement"),
      peakUsedJSHeapBytes: Math.max(
        pan.peakUsedJSHeapBytes,
        zoom.peakUsedJSHeapBytes,
      ),
    };
    const seek = await page.evaluate(async () => {
      const times = [];
      let peak = 0;
      const frame = () => new Promise((r) => requestAnimationFrame(r));
      for (let i = 0; i < 100; i++) {
        const n = (37 * i + 1) % 6,
          t = performance.now();
        for (const key of ["1", ".", String(n), "Enter"])
          window.dispatchEvent(new KeyboardEvent("keydown", { key }));
        await frame();
        await frame();
        const nodes = [...document.querySelectorAll("#screen [data-id=dot0]")];
        if (
          nodes.length !== 4 ||
          nodes.some((el) => el.textContent !== (n ? "S" + n : "1"))
        )
          throw Error(
            "stage seek " + n + " " + nodes.map((n) => n.textContent),
          );
        times.push(performance.now() - t);
        peak = Math.max(peak, performance.memory?.usedJSHeapSize ?? 0);
      }
      const sorted = [...times].sort((a, b) => a - b);
      return {
        count: times.length,
        p95Ms: sorted[94],
        maxMs: sorted[99],
        peakUsedJSHeapBytes: peak || null,
      };
    });
    if (errors.length) throw Error(errors[0]);
    const result = { env: environment, ...motion, seek };
    write("linked.json", result);
    console.log("Offline comparison", result);
    if (Math.min(result.measurement.pan.fps, result.measurement.zoom.fps) < 30)
      process.exitCode = 1;
  } finally {
    await browser.close();
  }
}
if (mode !== "pages") await linked();

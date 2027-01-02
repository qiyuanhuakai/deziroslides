import { test, expect, type TestInfo, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
async function load(page: Page, info: TestInfo, folder = false) {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const doc = JSON.parse(readFileSync("../examples/route.deziro.json", "utf8"));
  const scene = doc.scenes[0];
  const dots = (prefix: string, y: number, color: string) =>
    Array.from({ length: 55 }, (_, i) => ({
      id: prefix + i,
      type: "shape",
      shape: "ellipse",
      x: 80 + i * 20,
      y,
      w: 14,
      h: 14,
      style: { fill: color },
    }));
  scene.base.elements = [
    ...dots("navy", 180, "#132775"),
    {
      id: "move",
      type: "shape",
      shape: "ellipse",
      x: 80,
      y: 420,
      w: 18,
      h: 18,
      style: { fill: "#e02266" },
    },
    {
      id: "cover",
      type: "shape",
      shape: "rect",
      text: "A",
      x: 388,
      y: 146,
      w: 172,
      h: 182,
      style: { fill: "#df461e", radius: 0 },
    },
    ...dots("mint", 280, "#22b774"),
    {
      id: "stroke",
      type: "shape",
      shape: "rect",
      x: 0,
      y: 510,
      w: 1200,
      h: 100,
      style: { fill: "transparent", radius: 0 },
    },
  ];
  scene.steps = [
    {
      id: "shift",
      ops: [],
      motion: [
        {
          id: "travel",
          kind: "path",
          version: 1,
          targets: ["move"],
          ease: "linear",
          durationMs: 1000,
          path: [
            { x: 80, y: 420 },
            { x: 1080, y: 420 },
          ],
        },
        {
          id: "draw",
          kind: "trace",
          version: 1,
          targets: ["stroke"],
          color: "#6022d0",
          amount: 6,
          controlPoints: [
            { x: 80, y: 10 },
            { x: 1080, y: 10 },
          ],
          trigger: "with",
          durationMs: 1000,
          ease: "linear",
        },
      ],
    },
  ];
  const file = info.outputPath("points.deziro.json"),
    html = info.outputPath("points.html");
  writeFileSync(file, JSON.stringify(doc));
  const dir = info.outputPath("directory");
  execFileSync(
    cli,
    ["export", file, ...(folder ? [dir, "--folder"] : [html])],
    { windowsHide: true },
  );
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(
    pathToFileURL(folder ? resolve(dir, "index.html") : html).href,
  );
  const screen = page.locator("#screen .frame");
  await expect(screen).toHaveAttribute("data-step-index", "0");
  await page
    .locator("[data-cmd=startWindowed]")
    .evaluate((el) => (el as HTMLButtonElement).click());
  await page.clock.runFor(48);
  return { screen, errors, stage: screen.locator(".stage").first() };
}
// Read the browser's actual composite in tests only. Checking individual
// canvases cannot detect a misplaced overlay or an incorrectly ordered layer.
async function sample(page: Page, points: number[][]) {
  const png = (await page.screenshot()).toString("base64");
  return page.evaluate(
    async ({ png, points }) => {
      const img = new Image();
      img.src = "data:image/png;base64," + png;
      await img.decode();
      const c = document.createElement("canvas");
      c.width = img.width;
      c.height = img.height;
      const g = c.getContext("2d")!;
      g.drawImage(img, 0, 0);
      return points.map(([x, y]) =>
        Array.from(g.getImageData(x, y, 1, 1).data.slice(0, 3)),
      );
    },
    { png, points },
  );
}
test("dense planes respect occlusion, replace old pixels, and hand off on seek and resize", async ({
  page,
}, info) => {
  const { stage, screen, errors } = await load(page, info);
  const planes = stage.locator(".motion-points");
  await expect(planes).toHaveCount(2);
  const probe = [
    [87, 187],
    [407, 187],
    [407, 287],
    [1167, 287],
  ];
  const reference = [
    [19, 39, 117],
    [223, 70, 30],
    [34, 183, 116],
    [34, 183, 116],
  ];
  expect(await sample(page, probe)).toEqual(reference);
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(496);
  const move = stage.locator('[data-id="move"]');
  const box = await move.boundingBox();
  expect(box!.x).toBeGreaterThan(400);
  await expect(move).toHaveAttribute("data-batched", "");
  await expect(stage.locator('[data-id="stroke"] svg')).toHaveCount(0);
  const samples = await sample(page, [
    ...probe,
    [89, 429],
    [Math.round(box!.x + 9), Math.round(box!.y + 9)],
    [250, 520],
    [1020, 520],
  ]);
  expect(samples.slice(0, 4)).toEqual(reference);
  expect(samples[4]).not.toEqual([224, 34, 102]);
  expect(samples[5]).toEqual([224, 34, 102]);
  expect(samples[6]).toEqual([96, 34, 208]);
  expect(samples[7]).not.toEqual([96, 34, 208]);
  await page.clock.runFor(580);
  await expect(screen).toHaveAttribute("data-position-ms", "1000");
  const seq = Number(await screen.getAttribute("data-frame-seq"));
  await page.setViewportSize({ width: 960, height: 540 });
  await expect
    .poll(async () => {
      await page.clock.runFor(48);
      return Number(await screen.getAttribute("data-frame-seq"));
    })
    .toBeGreaterThan(seq);
  expect(
    await sample(
      page,
      probe.map(([x, y]) => [Math.floor(x * 0.75), Math.floor(y * 0.75)]),
    ),
  ).toEqual(reference);
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(1100);
  await expect(screen).toHaveAttribute("data-step-index", "0");
  await expect(planes).toHaveCount(2);
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(1100);
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(800);
  await expect(planes).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("directory export falls back to live DOM and restores the same frame on surface recovery", async ({
  page,
}, info) => {
  const { screen, stage, errors } = await load(page, info, true);
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(400);
  await page.keyboard.press("k");
  await page.clock.runFor(16);
  await expect(screen).toHaveAttribute("data-playback", "paused");
  const time = await screen.getAttribute("data-position-ms");
  const target = stage.locator('[data-id="move"]');
  const box = await target.boundingBox();
  const probes = [
    [87, 187],
    [407, 187],
    [407, 287],
    [250, 520],
    [Math.floor(box!.x + 9), Math.floor(box!.y + 9)],
  ];
  const first = await sample(page, probes);
  await page.evaluate(() => {
    const orig = HTMLCanvasElement.prototype.getContext;
    (window as any).originalContext = orig;
    HTMLCanvasElement.prototype.getContext = function (
      this: HTMLCanvasElement,
      ...args: any[]
    ) {
      if (this.classList.contains("motion-points")) return null;
      return Reflect.apply(orig, this, args);
    } as typeof orig;
    document
      .querySelector(".motion-points")!
      .dispatchEvent(new Event("contextlost"));
  });
  await page.clock.runFor(48);
  await expect(stage).toHaveAttribute("data-layer-reason", "canvas-fallback");
  await expect(target).not.toHaveAttribute("data-batched", "");
  await expect(stage.locator('[data-id="stroke"] svg')).toHaveCount(1);
  expect(await sample(page, probes)).toEqual(first);
  await page.evaluate(() => {
    HTMLCanvasElement.prototype.getContext = (window as any).originalContext;
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await page.clock.runFor(48);
  await expect(stage).toHaveAttribute("data-layer-reason", "dense");
  await expect(target).toHaveAttribute("data-batched", "");
  await expect(screen).toHaveAttribute("data-position-ms", time!);
  expect(await sample(page, probes)).toEqual(first);
  expect(errors).toEqual([]);
});

for (const local of [false, true]) {
  test(
    (local ? "standalone" : "embedded") +
      " retains sampled contours and a thin guide when seeking",
    async ({ page }, info) => {
      const errors: string[] = [];
      page.on("pageerror", (e) => errors.push(e.message));
      const source = JSON.parse(
        readFileSync(
          "../internal/engine/testdata/particle.deziro.json",
          "utf8",
        ),
      );
      const endpoints = (y: number) =>
        Array.from({ length: 18 }, (_, i) => ({ x: i / 17, y }));
      source.scenes = [
        {
          id: "lab",
          base: {
            elements: [
              {
                id: "wave",
                type: "shape",
                shape: "polyline",
                x: 120,
                y: 200,
                w: 400,
                h: 200,
                appearance: { geometry: { points: endpoints(0.1) } },
                style: { border: "#287ac4", borderWidth: 8 },
              },
              {
                id: "label",
                type: "text",
                content: "Sample",
                x: 120,
                y: 95,
                w: 320,
                h: 62,
              },
              {
                id: "guide",
                type: "shape",
                shape: "polyline",
                x: 120,
                y: 470,
                w: 200,
                h: 1,
                appearance: { geometry: { points: endpoints(0.5) } },
                style: { border: "transparent", fill: "transparent" },
              },
            ],
          },
          steps: [
            {
              id: "move",
              ops: [],
              motion: [
                {
                  id: "morph",
                  kind: "shapePath",
                  version: 1,
                  targets: ["wave"],
                  durationMs: 1000,
                  ease: "linear",
                  trigger: "click",
                  shapeKeys: [
                    {
                      t: 0,
                      points: endpoints(0.1),
                      closed: false,
                      keepStart: true,
                    },
                    {
                      t: 1,
                      points: endpoints(0.9),
                      closed: false,
                      keepStart: true,
                    },
                  ],
                },
                {
                  id: "reveal",
                  kind: "trace",
                  version: 1,
                  targets: ["guide"],
                  color: "#e02266",
                  amount: 8,
                  ease: "linear",
                  durationMs: 1000,
                  trigger: "with",
                  controlPoints: [
                    { x: 0, y: 0.5 },
                    { x: 200, y: 0.5 },
                  ],
                },
              ],
            },
          ],
        },
      ];
      const file = info.outputPath("path.deziro.json");
      writeFileSync(file, JSON.stringify(source));
      const html = local
        ? resolve("../build/player/DeziroSlides.html")
        : info.outputPath("path.html");
      if (!local)
        execFileSync(cli, ["export", file, html], { windowsHide: true });
      await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
      await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
      await page.goto(pathToFileURL(html).href);
      if (local) await page.locator(".local-open input").setInputFiles(file);
      const frame = page.locator("#screen .frame").first();
      const stage = frame.locator(".stage").first();
      await expect(frame).toHaveAttribute("data-step-index", "0");
      await page
        .locator("[data-cmd=startWindowed]")
        .first()
        .evaluate((el: HTMLElement) => el.click());
      await page.clock.runFor(40);
      await expect(stage).toHaveAttribute("data-layer-reason", "retained");
      await expect(stage.locator('[data-id="label"]')).toContainText("Sample");
      const start = await sample(page, [
        [220, 220],
        [318, 470],
        [318, 473],
        [220, 380],
      ]);
      expect(start[0]).toEqual([40, 122, 196]);
      await page.keyboard.press("ArrowRight");
      await page.clock.runFor(1100);
      const end = await sample(page, [
        [220, 220],
        [318, 470],
        [318, 473],
        [220, 380],
      ]);
      expect(end.slice(1)).toEqual([
        [224, 34, 102],
        [224, 34, 102],
        [40, 122, 196],
      ]);
      expect(end[0]).not.toEqual(start[0]);
      await page.keyboard.press("ArrowLeft");
      await page.clock.runFor(1100);
      expect(
        await sample(page, [
          [220, 220],
          [318, 470],
          [318, 473],
          [220, 380],
        ]),
      ).toEqual(start);
      // Losing a surface must repaint the very same timestamp via the complete
      // frame path. A failed vector plane must never hide its fallback objects.
      await stage
        .locator("canvas.sheet-layer")
        .first()
        .evaluate((el) => el.dispatchEvent(new Event("contextlost")));
      await page.clock.runFor(64);
      await expect(stage.locator("canvas.sheet-layer")).toHaveCount(0);
      await expect(stage.locator('[data-id="wave"] svg')).toHaveCount(1);
      expect(errors).toEqual([]);
    },
  );
}

function longLines() {
  const doc = JSON.parse(
    readFileSync("../internal/engine/testdata/particle.deziro.json", "utf8"),
  );
  const points = (y: number) =>
    Array.from({ length: 101 }, (_, i) => ({ x: i / 100, y }));
  const lines = Array.from({ length: 12 }, (_, i) => ({
    id: "line" + i,
    type: "shape",
    shape: "polyline",
    x: 100,
    y: 120 + i * 34,
    w: 600,
    h: 20,
    appearance: { geometry: { points: points(0.1) } },
    style: { border: i === 0 ? "#287ac4" : "#c42a56", borderWidth: 6 },
  }));
  doc.scenes = [
    {
      id: "lab",
      base: {
        elements: [
          {
            id: "label",
            type: "text",
            content: "Sample",
            x: 120,
            y: 40,
            w: 200,
            h: 55,
          },
          ...lines,
          {
            id: "region",
            type: "shape",
            shape: "freeform",
            x: 740,
            y: 120,
            w: 100,
            h: 100,
            opacity: 0.7,
            appearance: {
              geometry: {
                points: [
                  { x: 0, y: 0 },
                  { x: 1, y: 0 },
                  { x: 1, y: 1 },
                  { x: 0, y: 1 },
                ],
              },
            },
            style: { bg: "#92ace1", border: "transparent" },
          },
        ],
      },
      steps: [
        {
          id: "rise",
          ops: [],
          motion: [
            {
              id: "one",
              version: 1,
              kind: "shapePath",
              targets: ["line0"],
              durationMs: 1000,
              ease: "linear",
              trigger: "click",
              shapeKeys: [
                { t: 0, points: points(0.1), closed: false, keepStart: true },
                { t: 1, points: points(0.9), closed: false, keepStart: true },
              ],
            },
          ],
        },
      ],
    },
  ];
  return doc;
}
test("long strokes can switch paint surfaces without changing pose or covering labels", async ({
  page,
}, info) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  const doc = longLines();
  const file = info.outputPath("lines.deziro.json");
  writeFileSync(file, JSON.stringify(doc));
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(
    pathToFileURL(resolve("../build/player/DeziroSlides.html")).href,
  );
  await page.locator(".local-open input").setInputFiles(file);
  const frame = page.locator("#screen .frame").first(),
    stage = frame.locator(".stage").first();
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await page
    .locator("[data-cmd=startWindowed]")
    .first()
    .evaluate((el) => (el as HTMLElement).click());
  await page.clock.runFor(32);
  const probe = [
    [220, 122],
    [220, 138],
    [220, 156],
    [790, 170],
  ];
  const initial = await sample(page, probe);
  expect(initial[0]).toEqual([40, 122, 196]);
  expect(initial[2]).toEqual([196, 42, 86]);
  // Inject a deterministic measured cost, without sleeping or assuming
  // anything about the host graphics driver.
  await page.evaluate(() => {
    const now = performance.now.bind(performance);
    let extra = 0;
    Object.defineProperty(performance, "now", {
      configurable: true,
      value: () => now() + extra,
    });
    const proto = CanvasRenderingContext2D.prototype,
      clear = proto.clearRect;
    proto.clearRect = function (...args) {
      if (this.canvas.classList.contains("sheet-layer")) extra += 6;
      return clear.apply(this, args);
    };
  });
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(240);
  const layer = stage.locator("svg.sheet-layer");
  await expect(layer.locator("path")).toHaveCount(13);
  await expect(stage.locator("canvas.sheet-layer")).toHaveCount(0);
  await expect(stage.locator('[data-id="label"]')).toContainText("Sample");
  const z = await layer.evaluate((el) => (el as SVGSVGElement).style.zIndex);
  expect(Number(z)).toBeGreaterThan(0);
  await page.clock.runFor(920);
  const finish = await sample(page, probe);
  expect(finish[1]).toEqual(initial[0]);
  expect(finish[0]).not.toEqual(initial[0]);
  expect(finish[2]).toEqual(initial[2]);
  expect(finish[3]).toEqual(initial[3]);
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(1200);
  expect(await sample(page, probe)).toEqual(initial);
  expect(errors).toEqual([]);
});

for (const kind of ["strokes", "mixed contours", "software GL"]) {
  const mixed = kind === "mixed contours";
  const software = kind === "software GL";
  test(`dense ${kind} retain winding, opacity and frame on context loss`, async ({
    page,
  }, info) => {
    const errors: string[] = [];
    page.on("pageerror", (e) => errors.push(e.message));
    await page.setViewportSize({ width: 1920, height: 1080 });
    // Tests can exercise the shader with a software WebGL implementation.
    // Real playback declines major performance caveats.
    await page.addInitScript((software) => {
      const original = HTMLCanvasElement.prototype.getContext;
      HTMLCanvasElement.prototype.getContext = function (
        this: HTMLCanvasElement,
        type: string,
        options?: WebGLContextAttributes,
      ) {
        if (type === "webgl2" && this.classList.contains("sheet-layer")) {
          const gl = original.call(this, type, {
            ...options,
            failIfMajorPerformanceCaveat: false,
          }) as WebGL2RenderingContext | null;
          if (gl) {
            // Emulate known software GL or a privacy-restricted provider.
            // An unknown provider can still test the shader on a CI runner.
            const extension = gl.getExtension.bind(gl);
            if (software) {
              const get = gl.getParameter.bind(gl);
              gl.getParameter = (id: number) =>
                id === gl.RENDERER ? "SwiftShader" : get(id);
            }
            gl.getExtension = ((id: string) =>
              id === "WEBGL_debug_renderer_info"
                ? null
                : extension(id)) as typeof gl.getExtension;
          }
          document.documentElement.dataset.probe =
            gl &&
            (!options?.antialias || gl.getParameter(gl.SAMPLES) === 4) &&
            gl.getParameter(gl.STENCIL_BITS) >= 8 &&
            gl.getParameter(gl.DEPTH_BITS) >= 16
              ? "available"
              : "unavailable";
          return gl;
        }
        return original.call(this, type, options);
      } as typeof original;
    }, software);
    const doc = longLines();
    const elements = doc.scenes[0].base.elements;
    const region = elements.pop();
    elements.push({
      id: "cross",
      type: "shape",
      shape: "polyline",
      x: 760,
      y: 120,
      w: 120,
      h: 120,
      opacity: 0.5,
      style: { border: "#ef8040", borderWidth: 6 },
      appearance: {
        geometry: {
          points: [
            { x: 0, y: 0 },
            { x: 1, y: 1 },
            { x: 0, y: 1 },
            { x: 1, y: 0 },
          ],
        },
      },
    });
    if (mixed) {
      Object.assign(region, { x: 940, y: 120, w: 120, h: 120 });
      region.appearance.geometry = {
        closed: true,
        points: [
          { x: 0, y: 0 },
          { x: 1, y: 0 },
          { x: 1, y: 0.3 },
          { x: 0.35, y: 0.3 },
          { x: 0.35, y: 1 },
          { x: 0, y: 1 },
        ],
      };
      elements.push(region);
    }
    const file = info.outputPath("crossing.deziro.json");
    writeFileSync(file, JSON.stringify(doc));
    await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
    await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
    await page.goto(
      pathToFileURL(resolve("../build/player/DeziroSlides.html")).href,
    );
    if (kind === "strokes") {
      // Simulate a compositor without idle time. The first animation
      // frame arrives before the sheet's reservation callback.
      await page.evaluate(() => {
        window.requestIdleCallback = (fn, opts) =>
          window.setTimeout(
            () => fn({ didTimeout: true, timeRemaining: () => 0 }),
            opts?.timeout ?? 10000,
          );
        window.cancelIdleCallback = (task) => window.clearTimeout(task);
      });
    }
    await page.locator(".local-open input").setInputFiles(file);
    const frame = page.locator("#screen .frame").first(),
      stage = frame.locator(".stage").first();
    await expect(frame).toHaveAttribute("data-step-index", "0");
    await page
      .locator("[data-cmd=startWindowed]")
      .first()
      .evaluate((el) => (el as HTMLElement).click());
    await page.clock.runFor(kind === "strokes" ? 20 : 90);
    await page.keyboard.press("ArrowRight");
    await page.clock.runFor(1140);
    const points = [
      [220, 138],
      [99, 138],
      [220, 156],
      [790, 150],
      [820, 180],
      [954, 204],
      [1020, 204],
      [1020, 142],
      [1100, 204],
    ].map(([x, y]) => [Math.floor(x * 1.5), Math.floor(y * 1.5)]);
    // A mocked rAF clock doesn't wait for a browser's GPU compositor.
    // Only inspect the composite after the moving line reaches its stop.
    await expect(frame).toHaveAttribute("data-position-ms", "1000");
    let pixels: number[][] = [];
    await expect
      .poll(async () => {
        pixels = await sample(page, points);
        return pixels[0];
      })
      .toEqual([40, 122, 196]);
    expect(pixels[1]).toEqual(pixels[8]);
    expect(pixels[2]).toEqual([196, 42, 86]);
    expect(pixels[3]).not.toEqual(pixels[8]);
    expect(pixels[4]).toEqual(pixels[3]);
    if (mixed) {
      expect(pixels[5]).toEqual(pixels[7]);
      expect(pixels[6]).toEqual(pixels[8]);
      expect(pixels[5]).not.toEqual(pixels[6]);
    }
    await expect(stage.locator('[data-id="label"]')).toContainText("Sample");
    const probed = await page.locator("html").getAttribute("data-probe");
    info.annotations.push({
      type: "graphics",
      description: probed ?? "no idle callback",
    });
    if (await page.evaluate(() => typeof requestIdleCallback === "function"))
      expect(probed).not.toBeNull();
    if (probed === "available" && !software) {
      await expect(stage).toHaveAttribute("data-dense-backend", "WebGL2");
      const paused = await frame.getAttribute("data-position-ms");
      await stage.locator("canvas.sheet-layer").evaluate((el) => {
        const gl = (el as HTMLCanvasElement).getContext("webgl2")!;
        const ext = gl.getExtension("WEBGL_lose_context");
        if (ext) ext.loseContext();
        else el.dispatchEvent(new Event("webglcontextlost"));
      });
      await expect(stage.locator("canvas.sheet-layer")).toHaveCount(0);
      await page.clock.runFor(64);
      await expect(frame).toHaveAttribute("data-position-ms", paused!);
      let fallback: number[][] = [];
      await expect
        .poll(async () => {
          fallback = await sample(page, points);
          return fallback[0];
        })
        .toEqual(pixels[0]);
      for (let i = 0; i < points.length; i++)
        for (let j = 0; j < 3; j++)
          expect(Math.abs(fallback[i][j] - pixels[i][j])).toBeLessThanOrEqual(
            2,
          );
    }
    await expect(stage).toHaveAttribute("data-dense-backend", "SVG");
    await expect(stage.locator("svg.sheet-layer")).toHaveCount(1);
    await page.keyboard.press("ArrowLeft");
    await page.clock.runFor(1170);
    await expect(frame).toHaveAttribute("data-step-index", "0");
    expect(await sample(page, [[330, 183]])).toEqual([[40, 122, 196]]);
    expect(errors).toEqual([]);
  });
}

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

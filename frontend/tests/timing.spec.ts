import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
test("offline waits for Start, holds after animation, exports a rehearsal and resets for manual use", async ({
  page,
  context,
}, info) => {
  const data = JSON.parse(
    readFileSync("../examples/route.deziro.json", "utf8"),
  );
  const file = info.outputPath("pace.deziro.json"),
    html = info.outputPath("pace.html");
  data.slides[0].advanceMs = 1600;
  data.slides[1].advanceMs = 700;
  data.slides[0].note = "TIMING_PRIVATE_NOTE";
  writeFileSync(file, JSON.stringify(data));
  execFileSync(cli, ["export", file, html], { windowsHide: true });
  const errors: string[] = [];
  context.on("weberror", (e) => errors.push(e.error().message));
  context.on("request", (e) => {
    if (/^https?:/.test(e.url())) errors.push(e.url());
  });
  await page.clock.install({ time: new Date("2026-05-01T09:00:00Z") });
  await page.clock.pauseAt(new Date("2026-05-01T09:00:01Z"));
  await page.goto(pathToFileURL(html).href);
  const frame = page.locator("#screen .frame");
  // Run the simulated clock only after the offline module has painted.
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await page.clock.runFor(2500);
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await page
    .locator("[data-cmd=start]")
    .evaluate((n: HTMLElement) => n.click());
  await page.clock.runFor(600);
  await page.keyboard.press("a");
  await page.clock.runFor(2250);
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await page.keyboard.press("a");
  await page.clock.runFor(1030);
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await page.clock.runFor(1750);
  await expect(frame).toHaveAttribute("data-step-index", "2");
  const wasFull = await page.evaluate(() => !!document.fullscreenElement);
  await page.keyboard.press("Escape");
  if (wasFull && !(await page.locator(".bar").isVisible())) {
    await expect
      .poll(() => page.evaluate(() => !!document.fullscreenElement))
      .toBe(false);
    await expect(frame).toHaveAttribute("data-step-index", "2");
    await page.keyboard.press("Escape");
  }
  await expect(page.locator("[data-cmd=rehearse]")).toBeVisible();
  await page
    .locator("[data-cmd=rehearse]")
    .evaluate((n: HTMLElement) => n.click());
  await page.clock.runFor(2450);
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(1580);
  await page.keyboard.press("Escape");
  await expect(page.locator(".timing-report")).toBeVisible();
  await expect(page.locator(".timing-report td")).toHaveCount(8);
  const save = page.waitForEvent("download");
  await page
    .locator(".timing-report .primary")
    .evaluate((e: HTMLElement) => e.click());
  const download = await save;
  const contents = readFileSync(await download.path(), "utf8");
  expect(contents).not.toContain("TIMING_PRIVATE_NOTE");
  const { visits } = JSON.parse(contents);
  expect(visits[0].elapsedMs).toBeCloseTo(2450, 0);
  expect(visits[1].elapsedMs).toBeCloseTo(1580, 0);
  expect(visits[1].motionMs).toBeGreaterThan(0);
  expect(visits[2].visits).toBe(0);
  await page.keyboard.press("Escape");
  await expect(page.locator("[data-cmd=start]")).toBeVisible();
  expect(errors).toEqual([]);
});

test("visible slides keep time when the browser suspends animation frames", async ({
  page,
}, info) => {
  const data = JSON.parse(
    readFileSync("../examples/route.deziro.json", "utf8"),
  );
  data.scenes[0].steps = [
    {
      id: "reveal",
      ops: [],
      motion: [
        {
          id: "enter",
          version: 1,
          kind: "float",
          durationMs: 800,
          targets: ["title"],
        },
      ],
    },
  ];
  const file = info.outputPath("frames.deziro.json");
  const html = info.outputPath("frames.html");
  writeFileSync(file, JSON.stringify(data));
  execFileSync(cli, ["export", file, html], { windowsHide: true });
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.clock.install({ time: new Date("2026-05-01T09:00:00Z") });
  await page.clock.pauseAt(new Date("2026-05-01T09:00:01Z"));
  await page.goto(pathToFileURL(html).href);
  const frame = page.locator("#screen .frame");
  // Run the simulated clock only after the offline module has painted.
  await expect(frame).toHaveAttribute("data-step-index", "0");
  const position = async () =>
    Number(await frame.getAttribute("data-position-ms"));
  await page.clock.runFor(64);
  // Delay delivery, then resume the original frame callbacks. JS timers
  // remain active and document.visibilityState stays visible throughout.
  expect(
    await page.evaluate(() => {
      const request = window.requestAnimationFrame.bind(window);
      const resume = performance.now() + 3200;
      window.requestAnimationFrame = function schedule(cb) {
        return request((now) => {
          if (performance.now() < resume) schedule(cb);
          else cb(now);
        });
      };
      return document.visibilityState;
    }),
  ).toBe("visible");
  await page.clock.runFor(64);
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(490);
  expect(await position()).toBeGreaterThan(0);
  expect(await position()).toBeLessThan(800);
  await page.keyboard.press("k");
  const paused = await position();
  await page.clock.runFor(510);
  expect(await frame.getAttribute("data-playback")).toBe("paused");
  expect(await position()).toBe(paused);
  await page.keyboard.press("k");
  await page.clock.runFor(660);
  expect(await position()).toBe(800);
  expect(await frame.getAttribute("data-playback")).toBe("idle");
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(1150);
  expect(await frame.getAttribute("data-step-index")).toBe("0");
  await page.clock.runFor(670);
  expect(await frame.getAttribute("data-step-index")).toBe("0");
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(80);
  expect(await position()).toBeGreaterThan(0);
  expect(await position()).toBeLessThan(130);
  expect(errors).toEqual([]);
});

test("static and paused slides sleep until input, resume or invalidation", async ({
  page,
}) => {
  await page.clock.install({ time: new Date("2026-05-01T09:00:00Z") });
  await page.clock.pauseAt(new Date("2026-05-01T09:00:01Z"));
  await page.goto(
    pathToFileURL(resolve("../build/player/DeziroSlides.html")).href,
  );
  await page
    .locator(".local-open input")
    .setInputFiles("../internal/engine/testdata/particle.deziro.json");
  const frame = page.locator("#screen .frame").first();
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await page.clock.runFor(250);
  await page.evaluate(() => {
    const request = window.requestAnimationFrame.bind(window);
    const clone = window.structuredClone;
    let frames = 0,
      copies = 0;
    window.requestAnimationFrame = (cb) => {
      frames++;
      return request(cb);
    };
    window.structuredClone = (value, options) => {
      copies++;
      return clone(value, options);
    };
    Object.assign(window, {
      sampleIdle: () => {
        const counts = [frames, copies];
        frames = copies = 0;
        return counts;
      },
    });
  });
  const counts = () =>
    page.evaluate(() =>
      (window as typeof window & { sampleIdle: () => number[] }).sampleIdle(),
    );
  async function checkIdle() {
    await page.clock.runFor(80);
    const before = await frame.getAttribute("data-frame-seq");
    await counts();
    await page.clock.runFor(2400);
    expect(await counts()).toEqual([0, 0]);
    expect(await frame.getAttribute("data-frame-seq")).toBe(before);
  }
  await checkIdle();
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(304);
  await page.keyboard.press("k");
  await expect(frame).toHaveAttribute("data-playback", "paused");
  await checkIdle();
  const sequence = await frame.getAttribute("data-frame-seq");
  await frame
    .locator(".view")
    .first()
    .evaluate((n) => n.dispatchEvent(new Event("repaintframe")));
  await page.clock.runFor(32);
  expect(await frame.getAttribute("data-frame-seq")).not.toBe(sequence);
  await page.keyboard.press("k");
  await page.clock.runFor(400);
  await expect(frame).toHaveAttribute("data-playback", "playing");
  expect(Number(await frame.getAttribute("data-position-ms"))).toBeGreaterThan(
    600,
  );
  await page.clock.runFor(1700);
  await expect(frame).toHaveAttribute("data-playback", "idle");
  await checkIdle();
});

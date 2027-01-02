import { expect, test, type Page, type TestInfo } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { pathToFileURL } from "node:url";
import { resolve } from "node:path";

import { lessonEnv } from "./lesson-fixtures";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");

async function openLesson(page: Page, info: TestInfo, name: string) {
  const src = info.outputPath(name + ".dzs");
  const html = info.outputPath(name + ".html");
  const env = lessonEnv(cli, info, name);
  for (const args of [
    ["new", src, "--example", name, "--language", "en"],
    ["export", src, html, "--language", "en"],
  ])
    execFileSync(cli, args, { windowsHide: true, env });
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (/^https?:/.test(r.url())) errors.push(r.url());
  });
  await page.clock.install({ time: new Date("2026-05-01T09:00:00Z") });
  await page.clock.pauseAt(new Date("2026-05-01T09:00:01Z"));
  await page.goto(pathToFileURL(html).href);
  await page
    .locator("[data-cmd=startWindowed]")
    .evaluate((el: HTMLElement) => el.click());
  await page.clock.runFor(96);
  const frame = page.locator("#screen .frame").first();
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await page.evaluate(async () => {
    await document.fonts.ready;
  });
  // Inspect inner panes as well as the top-level scene. Linux's fallback
  // fonts can wrap a heading or pseudocode line that fits on Windows.
  const captions = frame.locator('[data-id="title"], [data-id^="line_"]');
  await expect(captions.first()).toBeVisible();
  const overflow = await captions.evaluateAll((nodes) =>
    nodes
      .filter(
        (el) =>
          el.scrollHeight > el.clientHeight + 1 ||
          el.scrollWidth > el.clientWidth + 1,
      )
      .map((el) => [
        el.getAttribute("data-id"),
        el.textContent,
        el.scrollWidth,
        el.scrollHeight,
      ]),
  );
  expect(overflow).toEqual([]);
  const step = async (key: string, ms: number) => {
    await page.keyboard.press(key);
    await page.clock.runFor(64);
    if (ms > 128) await page.clock.fastForward(ms - 128);
    await page.clock.runFor(64);
  };
  return { frame, errors, step };
}

test("offline lesson recomputes a paused probe and preserves its clock", async ({
  page,
}, info) => {
  const { frame, errors, step } = await openLesson(page, info, "sine");
  const value = (id: string) => frame.locator('[data-id="' + id + '"]');
  const path = () => value("wave").locator("path").first().getAttribute("d");
  await step("ArrowRight", 1500);
  await page.keyboard.press("k");
  await page.clock.runFor(48);
  await expect(frame).toHaveAttribute("data-playback", "paused");
  const before = await frame.getAttribute("data-position-ms");
  const curve = await path();
  await expect(value("height")).toHaveText("y = 1.00");
  for (const [id, v] of [
    ["amplitude", "1.6"],
    ["omega", "2"],
  ]) {
    await page
      .locator('input[data-control="' + id + '"]')
      .evaluate((el: HTMLInputElement, v) => {
        el.value = v;
        el.dispatchEvent(new Event("input", { bubbles: true }));
        el.dispatchEvent(new Event("change", { bubbles: true }));
      }, v);
    await page.clock.runFor(96);
  }
  await expect(value("period")).toHaveText("T = 3.14 s");
  await expect(value("values")).toContainText("A = 1.6");
  expect(await path()).not.toBe(curve);
  expect(await frame.getAttribute("data-position-ms")).toBe(before);
  await step("k", 13000);
  await expect(value("seconds")).toHaveText("t = 12.57 s");
  await step("ArrowLeft", 13000);
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await expect(value("seconds")).toHaveText("t = 0.00 s");
  expect(errors).toEqual([]);
});

for (const name of [
  "waves",
  "sort",
  "sortCompare",
  "linear",
  "tangent",
  "rearrange",
  "contours",
  "spring",
  "vortex",
  "gridRule",
  "layers",
]) {
  test(
    "offline lesson reaches a stop and reverses: " + name,
    async ({ page }, info) => {
      const { frame, errors, step } = await openLesson(page, info, name);
      const state = () =>
        frame.evaluate((el) =>
          Array.from(el.querySelectorAll("[data-id]")).map((n) => [
            n.getAttribute("data-id"),
            (n as HTMLElement).innerText,
            n.getAttribute("style"),
            n.querySelector("svg path")?.getAttribute("d"),
          ]),
        );
      const initial = await state();
      if (name === "layers") {
        const neon = frame
          .locator(".dz-layer")
          .filter({ has: page.locator('[data-id="wave"]') });
        await expect(neon.locator("feGaussianBlur")).toHaveCount(2); // glow and mask feather
        await expect(neon.locator("feComposite[operator=in]")).toHaveCount(1);
        await expect(neon.locator("[data-id]")).toHaveCount(3);
        await expect(frame.locator(".dz-layer [data-id=title]")).toHaveCount(0);
      }
      await step("ArrowRight", name === "waves" ? 2400 : 12000);
      await expect(frame).toHaveAttribute("data-step-index", "1");
      if (name === "waves") {
        // The emitter intentionally goes idle at the end. Its underlying paths
        // are unchanged, so assert against the live particle layer mid-step.
        const particles = frame.locator(
          ".motion-effects:not([hidden]),svg[stroke-linecap=round] > line",
        );
        await expect(particles.first()).toBeVisible();
        await page.keyboard.press("k");
        const pos = await frame.getAttribute("data-position-ms");
        await page
          .getByRole("slider", { name: "Local flow" })
          .evaluate((el: HTMLInputElement) => {
            el.value = "2.7";
            el.dispatchEvent(new Event("input", { bubbles: true }));
          });
        await page.clock.runFor(96);
        await expect(
          page.getByRole("slider", { name: "Local flow" }),
        ).toHaveValue("2.7");
        expect(await frame.getAttribute("data-position-ms")).toBe(pos);
        await step("k", 12000);
      } else expect(await state()).not.toEqual(initial);
      if (name === "linear")
        await expect(frame.locator("[data-id=det]")).toContainText("1.84");
      if (name === "tangent")
        await expect(frame.locator("[data-id=limit]")).toContainText("2a");
      if (name === "sortCompare")
        await expect(frame.locator("[data-id=progress]")).toContainText(
          "Insertion 1",
        );
      if (name === "rearrange")
        await expect(frame).toContainText("cancel the constant");
      await step("ArrowLeft", 12000);
      await expect(frame).toHaveAttribute("data-step-index", "0");
      expect(errors).toEqual([]);
    },
  );
}

test("spring rewinds its live slider without changing the earlier trace", async ({
  page,
}, info) => {
  const { frame, step, errors } = await openLesson(page, info, "spring");
  const slider = page.locator('input[data-control="damping"]');
  const path = () =>
    frame.locator('[data-id="trace"] path').first().getAttribute("d");
  await step("ArrowRight", 1380);
  await page.keyboard.press("k");
  await page.clock.runFor(80);
  const point = await frame.getAttribute("data-position-ms");
  const trace = await path();
  expect(trace?.length).toBeGreaterThan(12);
  await slider.evaluate((el: HTMLInputElement) => {
    el.value = "0.5";
    for (const type of ["input", "change"])
      el.dispatchEvent(new Event(type, { bubbles: true }));
  });
  await page.clock.runFor(96);
  await expect(slider).toHaveValue("0.5");
  expect(await frame.getAttribute("data-position-ms")).toBe(point);
  expect(await path()).toBe(trace);
  await step("k", 6000);
  await step("ArrowLeft", 6000);
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await expect(slider).toHaveValue("0.075");
  await step("ArrowRight", 6000);
  await expect(slider).toHaveValue("0.5");
  expect(errors).toEqual([]);
});

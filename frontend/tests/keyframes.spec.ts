import { expect, test } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");

test("offline keyframe example follows the same easing on play and reverse", async ({
  page,
}, info) => {
  const html = info.outputPath("pace.html");
  execFileSync(
    cli,
    ["export", resolve("../examples/keyframes.deziro.json"), html],
    { windowsHide: true },
  );
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(pathToFileURL(html).href);
  const slide = page.locator("#screen .frame");
  await expect(slide).toHaveAttribute("data-step-index", "0");
  const center = async (id: string) => {
    const box = await slide
      .locator('.atom[data-id="' + id + '"]')
      .boundingBox();
    expect(box).not.toBeNull();
    return box!.x + box!.width / 2;
  };
  // The toolbar can switch between the fitted and immersive stage. Measure
  // the two markers against the ruler in the same viewport on every sample.
  const delta = async (id: string) => {
    const x = await center(id);
    const ruler = await slide
      .locator(".atom[data-id=linearTrack]")
      .boundingBox();
    return ((x - ruler!.x) / ruler!.width) * 840;
  };
  for (const id of ["linear", "smooth"])
    expect(Math.abs(await delta(id))).toBeLessThan(1);
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(600);
  const elapsed = Number(await slide.getAttribute("data-position-ms"));
  const t = elapsed / 2400;
  expect(t).toBeGreaterThan(0.18);
  expect(t).toBeLessThan(0.3);
  expect(Math.abs((await delta("linear")) - 840 * t)).toBeLessThan(1);
  expect(
    Math.abs((await delta("smooth")) - 840 * t * t * (3 - 2 * t)),
  ).toBeLessThan(1);
  await page.clock.runFor(2200);
  await expect(slide).toHaveAttribute("data-position-ms", "2400");
  expect(Math.abs((await delta("linear")) - 840)).toBeLessThan(1);
  expect(Math.abs((await delta("smooth")) - 840)).toBeLessThan(1);
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(2700);
  await expect(slide).toHaveAttribute("data-step-index", "0");
  expect(Math.abs(await delta("linear"))).toBeLessThan(1);
  expect(Math.abs(await delta("smooth"))).toBeLessThan(1);
});

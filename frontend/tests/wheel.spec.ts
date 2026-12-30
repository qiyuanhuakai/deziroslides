import {
  test,
  expect,
  type Locator,
  type TestInfo,
  type Page,
} from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
async function open(page: Page, info: TestInfo, compare = false) {
  const doc = JSON.parse(
    readFileSync(
      "../examples/" + (compare ? "explore" : "route") + ".deziro.json",
      "utf8",
    ),
  );
  if (!compare) {
    for (const slide of doc.slides) {
      delete slide.transition;
      slide.advanceMs = 5000;
    }
    for (const scene of doc.scenes) scene.steps = [];
  }
  const file = info.outputPath("wheel.deziro.json"),
    html = info.outputPath("wheel.html");
  writeFileSync(file, JSON.stringify(doc));
  execFileSync(cli, ["export", file, html], { windowsHide: true });
  await page.goto(pathToFileURL(html).href);
  const f = page.locator("#screen .frame");
  await expect(f).toHaveAttribute("data-step-index", "0");
  return f;
}
async function wheel(
  target: Locator,
  deltaY = 100,
  ctrlKey = false,
  x = 0.32,
  y = 0.62,
) {
  return target.evaluate(
    (el, args) => {
      const r = el.getBoundingClientRect();
      const e = new WheelEvent("wheel", {
        ...args,
        clientX: r.left + r.width * args.x,
        clientY: r.top + r.height * args.y,
        bubbles: true,
        cancelable: true,
      });
      el.dispatchEvent(e);
      return e.defaultPrevented;
    },
    { ctrlKey, deltaY, x, y },
  );
}
test("wheel uses keyboard stops and stops at controls; ctrl zoom fixes the pointer and undo coalesces", async ({
  page,
}, info) => {
  const frame = await open(page, info);
  const at = (n: number) =>
    expect(frame).toHaveAttribute("data-step-index", String(n));
  expect(await wheel(frame)).toBe(true);
  await at(1);
  await wheel(frame);
  await at(2);
  await wheel(frame, -120);
  await at(1);
  await page.keyboard.press("b");
  await wheel(frame);
  await at(1);
  await page.keyboard.press("b");
  const canvas = frame.locator(".view").first();
  const before = (await canvas.boundingBox())!;
  const scale = await page.evaluate(() => visualViewport?.scale);
  await wheel(frame, -100, true);
  await wheel(frame, -100, true);
  await expect
    .poll(async () => (await canvas.boundingBox())!.width)
    .toBeGreaterThan(before.width * 1.4);
  const after = (await canvas.boundingBox())!;
  expect(
    Math.abs(before.x + 0.32 * before.width - after.x - 0.32 * after.width),
  ).toBeLessThan(2);
  expect(
    Math.abs(before.y + 0.62 * before.height - after.y - 0.62 * after.height),
  ).toBeLessThan(2);
  expect(await page.evaluate(() => visualViewport?.scale)).toBe(scale);
  await wheel(frame, 90);
  await at(1);
  await page.keyboard.press("Control+z");
  await expect
    .poll(async () =>
      Math.abs((await canvas.boundingBox())!.width - before.width),
    )
    .toBeLessThan(1);
  await page.keyboard.press("n");
  expect(await wheel(page.locator("#floating"))).toBe(false);
  await at(1);
  await page.keyboard.press("n");
  await page.mouse.move(630, 718);
  await page.locator("[data-playback-command=more]").click();
  await page.locator(".playback-menu [data-op=menuDisplay]").click();
  await page.locator(".playback-menu [data-op=wheelSettings]").click();
  await page.locator("[data-setting=wheelZoom]").check();
  await page.keyboard.press("Escape");
  await wheel(frame, -100);
  await at(1);
  await expect
    .poll(async () => (await canvas.boundingBox())!.width)
    .toBeGreaterThan(before.width * 1.1);
  await page.keyboard.press("r");
  await at(1);
});
test("presenter wheel navigates, notes stay private and ctrl zoom only changes one unlinked pane", async ({
  page,
  context,
}, info) => {
  const frame = await open(page, info, true);
  const child = context.waitForEvent("page");
  await page
    .locator("[data-cmd=presenter]")
    .evaluate((b: HTMLElement) => b.click());
  const speaker = await child;
  const current = speaker.locator("#main .frame");
  await expect(current).toHaveAttribute("data-step-index", "0");
  await wheel(speaker.locator("#notes"));
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await wheel(current);
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await speaker.keyboard.press("2");
  await speaker.keyboard.press("Enter");
  const cells = current.locator(".compare-canvas");
  await expect(cells).toHaveCount(4);
  const linked = speaker.locator("[data-live=cameraLink]");
  if ((await linked.getAttribute("class"))?.includes("on"))
    await linked.click();
  const scales = () =>
    frame
      .locator(".compare-canvas .stage")
      .evaluateAll((a) => a.map((n) => n.getBoundingClientRect().width));
  const before = await scales();
  await wheel(cells.first(), -120, true);
  await expect
    .poll(async () => (await scales())[0])
    .toBeGreaterThan(before[0] * 1.2);
  expect((await scales()).slice(1)).toEqual(before.slice(1));
  await speaker.keyboard.press("r");
  await expect.poll(scales).toEqual(before);
  await linked.click();
  await wheel(cells.nth(1), -100, true);
  await expect
    .poll(async () => (await scales()).every((w, i) => w > before[i] * 1.1))
    .toBe(true);
});

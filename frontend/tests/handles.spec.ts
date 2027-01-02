import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

import { lessonEnv } from "./lesson-fixtures";

test.use({ hasTouch: true });
test("offline handle adjusts the curve with a pointer, touch and keyboard", async ({
  page,
  browserName,
}, info) => {
  const bin =
    process.env.SLIDES_BIN ??
    resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
  const source = info.outputPath("curve.dzs"),
    html = info.outputPath("curve.html");
  const env = lessonEnv(bin, info, "curve");
  const run = (args: string[]) =>
    execFileSync(bin, args, { windowsHide: true, env });
  run(["new", source, "--example", "curve", "--language", "en"]);
  run(["export", source, html, "--language", "en"]);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto(pathToFileURL(html).href);
  const dot = page.locator('#screen [data-handle="slope"]'),
    value = page.locator('#screen [data-id="value"]'),
    range = page.locator('input[data-control="slope"]');
  const check = async (n: number) => {
    await expect(dot).toHaveAttribute("aria-valuenow", String(n));
    await expect(value).toContainText("a = " + n);
    await expect(range).toHaveValue(String(n));
  };
  await check(1);
  await expect(dot).toHaveRole("slider");
  const center = async () => {
    const b = (await dot.boundingBox())!;
    return { x: b.x + b.width / 2, y: b.y + b.height / 2 };
  };
  const stage = page.locator("#screen .frame");
  const scale = (await stage.boundingBox())!.width / 1280;
  const pos = await center();
  await page.mouse.move(pos.x, pos.y);
  await page.mouse.down();
  await page.mouse.move(pos.x, pos.y - 69.75 * scale, { steps: 12 });
  await page.mouse.up();
  await check(1.5);
  expect(Math.abs((await center()).y - (pos.y - 69.75 * scale))).toBeLessThan(
    2,
  );
  await page.keyboard.press("Control+z");
  await check(1);
  await page.locator(".bar [data-cmd=startWindowed]").click();
  await expect(page.locator(".bar")).toBeHidden();
  await expect.poll(async () => (await stage.boundingBox())!.width).toBe(1280);
  await dot.focus();
  await page.keyboard.press("ArrowUp");
  await check(1.25);
  await page.keyboard.press("End");
  await check(2);
  await page.keyboard.press("Home");
  await check(0.25);
  await page.keyboard.press("ArrowRight");
  await check(0.5);
  await page.setViewportSize({ width: 768, height: 600 });
  await page.mouse.move(372, 596);
  await page.locator('[data-live="semReset"]').click();
  await check(1);
  if (browserName === "chromium") {
    const session = await page.context().newCDPSession(page);
    const start = await center();
    for (const [type, offset] of [
      ["touchStart", 0],
      ["touchMove", 20],
      ["touchMove", 42],
      ["touchEnd", 0],
    ] as const) {
      await session.send("Input.dispatchTouchEvent", {
        type,
        touchPoints:
          type === "touchEnd"
            ? []
            : [{ x: start.x, y: start.y + offset, id: 1 }],
      });
    }
    await check(0.5);
  }
  await page.reload();
  await check(1);
  expect(errors).toEqual([]);
});

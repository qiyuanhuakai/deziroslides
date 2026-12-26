import { test, expect } from "@playwright/test";
import { writeFileSync, readFileSync, renameSync, readdirSync } from "node:fs";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { execFileSync } from "node:child_process";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
test("offline reading, moved media folder, timeline handoff and native scrolling", async ({
  page,
}, info) => {
  page.setDefaultTimeout(6000);
  const root = info.outputPath("导出 示例"),
    moved = info.outputPath("移动后的资料"),
    src = info.outputPath("source.deziro.json");
  const svg = Buffer.from(
    '<svg xmlns="http://www.w3.org/2000/svg" width="48" height="32"><rect width="48" height="32" fill="navy"/></svg>',
  );
  const png = await page.screenshot({
    clip: { x: 1, y: 1, width: 16, height: 16 },
  });
  const asset = (id: string, mediaType: string, b: Buffer) => ({
    id,
    mediaType,
    digest: createHash("sha256").update(b).digest("hex"),
    data: b.toString("base64"),
  });
  const node = (id: string, x: number, assetId: string) => ({
    id,
    x,
    y: 130,
    w: 320,
    h: 180,
    type: "image",
    assetId,
  });
  const deck = {
    schemaVersion: "2.0.0",
    meta: { title: "Topic", viewport: { width: 1280, height: 720 } },
    sections: [{ id: "all", slideIds: ["a", "b", "c"] }],
    slides: [
      { id: "a", sceneId: "x", title: "First", note: "CONFIDENTIAL-SPEAKER" },
      { id: "b", sceneId: "y", title: "Second" },
      { id: "c", sceneId: "z", title: "CONFIDENTIAL-HIDDEN", hidden: true },
    ],
    scenes: [
      {
        id: "x",
        base: {
          elements: [
            { ...node("box", 70, "poster"), data: { videoAssetId: "clip" } },
            node("one", 450, "one"),
            node("two", 830, "two"),
          ],
        },
        steps: [
          {
            id: "more",
            title: "Move",
            note: "CONFIDENTIAL-STEP",
            ops: [
              {
                op_id: "up",
                action: "update",
                targetId: "box",
                set: { y: 320 },
                anim: { type: "morph", duration: 640 },
              },
            ],
          },
        ],
        beats: [
          {
            id: "u",
            title: "Unit one",
            publicText: "Public explanation",
            stepIds: ["more"],
            source: "Reference https://example.org/paper",
          },
        ],
      },
      { id: "y", base: { elements: [node("one", 300, "two")] }, steps: [] },
      { id: "z", base: { elements: [] }, steps: [] },
    ],
    assets: [
      asset("poster", "image/svg+xml", svg),
      asset("clip", "video/mp4", readFileSync("tests/fixtures/fade.mp4")),
      asset("one", "image/png", png),
      asset("two", "image/png", png),
    ],
  };
  writeFileSync(src, JSON.stringify(deck));
  const result = JSON.parse(
    execFileSync(
      cli,
      ["export", src, root, "--folder", "--reading", "--json"],
      { encoding: "utf8", windowsHide: true },
    ),
  );
  expect(result.delivery.uniqueMedia).toBe(3);
  expect(result.delivery.requiresHTTP).toBe(false);
  expect(readdirSync(resolve(root, "media")).length).toBe(3);
  expect(readFileSync(resolve(root, "index.html"), "utf8")).not.toContain(
    "CONFIDENTIAL-",
  );
  renameSync(root, moved);
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (/^https?:/.test(r.url())) errors.push(r.url());
  });
  await page.goto(pathToFileURL(resolve(moved, "index.html")).href);
  await expect(page.locator("#reader")).toBeVisible();
  await expect(page.locator("#reader section")).toHaveCount(2);
  await expect(page.locator("#reader main>article")).toContainText(
    "Public explanation",
  );
  await expect(page.locator("#screen .photo img")).toHaveCount(3);
  expect(
    await page
      .locator("#screen img")
      .evaluateAll((items) =>
        items.every((i) => (i as HTMLImageElement).naturalWidth > 0),
      ),
  ).toBeTruthy();
  // Keep this test off the host clipboard. The copy action must see the
  // selected paragraph after the popup takes keyboard focus.
  const paragraph = page
    .locator("#reader section p")
    .filter({ hasText: "Public explanation" })
    .first();
  const selected = await paragraph.evaluate((el) => {
    const sel = getSelection()!;
    sel.selectAllChildren(el);
    const value = sel.toString();
    document.execCommand = (cmd: string) => {
      if (cmd === "copy") document.body.dataset.copied = sel.toString();
      return true;
    };
    return value;
  });
  await paragraph.dispatchEvent("contextmenu", { clientX: 120, clientY: 140 });
  await page.locator(".playback-menu [data-op=copy]").click();
  await expect(page.locator("body")).toHaveAttribute("data-copied", selected);
  await expect(page.locator("#reader")).toBeVisible();
  await page.evaluate(() => getSelection()?.removeAllRanges());
  const time = page.locator(".read-tools input").first();
  await time.focus();
  await time.press("Home");
  await expect(time).toHaveValue("0");
  await page.locator("[data-read=readPlay]").click();
  await expect
    .poll(async () => Number(await time.inputValue()))
    .toBeGreaterThan(10);
  await page.locator("[data-read=readPlay]").click();
  await page.mouse.move(300, 190);
  await page.mouse.wheel(0, 525);
  await expect(page.locator("#chapter-2")).toHaveAttribute(
    "aria-current",
    "true",
  );
  await page.locator("[data-read=readSwitch]").click();
  await expect(page.locator("#reader")).toBeHidden();
  await expect(page.locator("#screen .photo img")).toHaveCount(1);
  await page.mouse.move(575, 700);
  await page.locator('[data-playback-command="reader"]').click();
  await expect(page.locator("#chapter-2")).toHaveAttribute(
    "aria-current",
    "true",
  );
  await page.setViewportSize({ width: 390, height: 820 });
  await expect(page.locator("[data-read=readPrevious]")).toBeEnabled();
  await page.locator("[data-read=readPrevious]").click({ button: "right" });
  await expect(
    page.locator(".playback-menu [data-op=readSwitch]"),
  ).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.locator(".playback-menu")).toHaveCount(0);
  await expect(page.locator("#reader")).toBeVisible();
  await page.locator("[data-read=readPrevious]").click({ button: "right" });
  await page.locator(".playback-menu [data-op=readPrevious]").click();
  await expect(page.locator("#chapter-1")).toHaveAttribute(
    "aria-current",
    "true",
  );
  await page.locator("[data-read=readEnlarge]").click();
  expect(
    (await page.locator("#screen .frame").boundingBox())!.width,
  ).toBeGreaterThan(600);
  await page.keyboard.press("Escape");
  await expect(page.locator("#reader")).not.toHaveClass(/large/);
  expect(
    await page.evaluate(() => document.body.scrollWidth),
  ).toBeLessThanOrEqual(390);
  expect(errors).toEqual([]);
});

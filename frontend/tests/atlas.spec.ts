import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
test("the speaker can inspect a 100-page atlas privately, visit two locations and return", async ({
  page,
  context,
}, info) => {
  const ids = Array.from({ length: 100 }, (_, i) => "p" + i);
  const doc = {
    schemaVersion: "2.0.0",
    meta: { title: "Colour studies", viewport: { width: 1280, height: 720 } },
    sections: [
      {
        id: "parts",
        title: "Collection",
        slideIds: ids,
        spaceOverviewId: "p4",
      },
    ],
    slides: ids.map((id, i) => ({
      id,
      title: "Frame " + (i + 1),
      sceneId: "s" + i,
      frame: {
        x: (i % 10) * 1400,
        y: Math.floor(i / 10) * 880,
        w: 1280,
        h: 720,
        note: "map-secret-" + i,
      },
      note: "speaker-secret-" + i,
    })),
    scenes: ids.map((id, i) => ({
      id: "s" + i,
      base: {
        elements: [
          {
            id: "title",
            type: "text",
            content: "Plate " + (i + 1),
            x: 100,
            y: 180,
            w: 900,
            h: 180,
          },
        ],
      },
      steps: [],
    })),
  };
  const file = info.outputPath("atlas.deziro.json"),
    html = info.outputPath("atlas.html");
  writeFileSync(file, JSON.stringify(doc));
  execFileSync(cli, ["export", file, html], { windowsHide: true });
  const bytes = readFileSync(html, "utf8");
  expect(bytes.includes("map-secret-")).toBeFalsy();
  expect(bytes.includes("speaker-secret-")).toBeFalsy();
  await page.goto(pathToFileURL(html).href);
  const f = page.locator("#screen .frame");
  const at = async (n: number, d: number) => {
    await expect(f).toHaveAttribute("data-step-index", String(n));
    await expect(f).toHaveAttribute("data-depth", String(d));
  };
  await at(0, 0);
  const child = context.waitForEvent("page");
  await page
    .locator("[data-cmd=presenter]")
    .evaluate((b: HTMLElement) => b.click());
  const peer = await child;
  await expect(peer.locator("#main .frame")).toHaveAttribute(
    "data-step-index",
    "0",
  );
  const map = peer.locator("dialog.speaker-map");
  const open = async () => {
    await peer.keyboard.press("m");
    await expect(map).toBeVisible();
  };
  await open();
  const tiles = map.locator(".atlas-tile");
  await expect(tiles).toHaveCount(100);
  await map.locator('[data-tile="p11"]').hover();
  await expect(map.locator(".map-name")).toContainText("Frame 12");
  await expect(page.locator(".speaker-map")).toHaveCount(0);
  await map.locator(".atlas-field").evaluate((el) => {
    for (const delta of [120, -120])
      el.dispatchEvent(
        new WheelEvent("wheel", {
          bubbles: true,
          cancelable: true,
          deltaY: delta,
          ctrlKey: delta < 0,
        }),
      );
  });
  await at(0, 0);
  const visit = async (n: number) => {
    await map.locator("input").fill("Frame " + (n + 1));
    await expect(map.locator(".map-name")).toContainText("Frame " + (n + 1));
    await expect.poll(() => tiles.count()).toBeLessThan(50);
    await map.locator('[data-map-action="mapTemp"]').click();
    await expect(map).toHaveCount(0);
  };
  await visit(49);
  await at(49, 1);
  await peer.keyboard.press("ArrowRight");
  await at(50, 1);
  await open();
  await visit(89);
  await at(89, 2);
  await peer.keyboard.press("Escape");
  await at(50, 1);
  await peer.keyboard.press("Backspace");
  await at(0, 0);
  await peer.keyboard.press("ArrowRight");
  await at(1, 0);
  await page.keyboard.press("m");
  const single = page.locator(".speaker-map");
  await expect(single).toBeVisible();
  await single.locator("input").fill("Frame 72");
  await at(1, 0);
  await single.locator("input").press("Enter");
  await at(71, 0);
  await expect(single).toHaveCount(0);
});

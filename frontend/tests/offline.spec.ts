import { test, expect } from "@playwright/test";
import { pathToFileURL } from "node:url";
import { execFileSync } from "node:child_process";
import { readFileSync, mkdirSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
const root = resolve(".."),
  tmp = resolve("../.tmp");
const cli =
  process.env.SLIDES_BIN ??
  resolve(tmp, process.platform === "win32" ? "dev.exe" : "dev");
const path = resolve(tmp, "e2e.html"),
  url = pathToFileURL(path).href;
test.beforeAll(() => {
  mkdirSync(tmp, { recursive: true });
  execFileSync(cli, [
    "export",
    resolve(root, "examples/traversal.deziro.json"),
    path,
    "--notes",
    "--overwrite",
  ]);
});
for (const lang of ["en", "zh"]) {
  test(
    "show context menu navigation, tools and keyboard " + lang,
    async ({ page }, info) => {
      const file = info.outputPath("menu.html");
      execFileSync(
        cli,
        [
          "export",
          resolve(root, "examples/traversal.deziro.json"),
          file,
          "--language",
          lang,
        ],
        { windowsHide: true },
      );
      const errors: string[] = [];
      page.on("pageerror", (e) => errors.push(e.message));
      await page.goto(pathToFileURL(file).href);
      const frame = page.locator("#screen .frame"),
        menu = page.locator(".playback-menu");
      const open = async () => {
        await page.mouse.click(1110, 585, { button: "right" });
        await expect(menu).toBeVisible();
      };
      const choose = async (id: string) =>
        menu.locator('[data-op="' + id + '"]').click();
      // The launch strip is part of the player even before the first step.
      await page.locator("[data-cmd=startWindowed]").click({ button: "right" });
      await expect(menu.locator("[data-op=startWindowed]")).toHaveText(
        await page.locator("[data-cmd=startWindowed]").innerText(),
      );
      await choose("startWindowed");
      await open();
      const row = menu.locator("[data-op=next]");
      await expect(row).toContainText(lang === "zh" ? "下一步" : "Next");
      await row.hover();
      await expect(row).toHaveCSS("color", "rgb(29, 29, 31)");
      await expect(row).toHaveCSS(
        "background-color",
        /rgba\(8, 132, 255, 0\.12\d?\)/,
      );
      await choose("next");
      await expect(frame).toHaveAttribute("data-step-index", "1");
      await open();
      await page.keyboard.press("Escape");
      await expect(menu).toHaveCount(0);
      await expect(frame).toHaveAttribute("data-step-index", "1");
      await open();
      await choose("menuNavigate");
      await choose("menuJump");
      const input = page.locator(".locate-dialog input");
      await input.fill("123");
      await input.click({ button: "right" });
      await expect(menu.locator("[data-op=selectAll]")).toContainText(
        lang === "zh" ? "全选" : "Select all",
      );
      await expect(menu.locator("[data-op=paste]")).toContainText(
        lang === "zh" ? "粘贴" : "Paste",
      );
      await choose("selectAll");
      await page.keyboard.type("0");
      await expect(input).toHaveValue("0");
      await page
        .locator(".locate-dialog label")
        .click({ button: "right", position: { x: 6, y: 4 } });
      await expect(menu.locator("[data-op=close]")).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(menu).toHaveCount(0);
      await expect(input).toBeVisible();
      await page.locator(".locate-dialog button").first().click();
      await expect(frame).toHaveAttribute("data-step-index", "0");
      await open();
      await menu.locator("[data-op=menuTools]").hover();
      await expect(menu.locator("[data-op=pen]")).toBeVisible();
      await expect(menu.locator("[data-op=menuTools]")).toBeVisible();
      await choose("pen");
      await open();
      await choose("menuTools");
      await expect(menu.locator("[data-op=pen]")).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await choose("menuPointer");
      await open();
      await choose("menuDisplay");
      await choose("black");
      await expect(page.locator("#mask")).toBeVisible();
      await open();
      await choose("menuUnmask");
      await expect(page.locator("#mask")).toBeHidden();
      await open();
      await choose("enterFullscreen");
      await expect
        .poll(() => page.evaluate(() => !!document.fullscreenElement))
        .toBe(true);
      await open();
      await choose("exitFullscreen");
      await expect
        .poll(() => page.evaluate(() => !!document.fullscreenElement))
        .toBe(false);
      await open();
      await choose("menuExit");
      await expect(page.locator(".bar")).toBeVisible();
      expect(errors).toEqual([]);
    },
  );
}
test("fullscreen is available both at start and after navigating in a window", async ({
  page,
}) => {
  await page.goto(url);
  const frame = page.locator("#screen .frame");
  const bar = page.locator(".bar");
  const toggle = page.locator("[data-playback-command=fullscreen]");
  const fullscreen = () =>
    page.evaluate(
      () => document.fullscreenElement === document.documentElement,
    );
  const start = page.locator("[data-cmd=start]");
  await expect(start).toHaveAttribute("aria-keyshortcuts", "F");
  await expect
    .poll(async () => {
      const slide = await frame.boundingBox(),
        controls = await bar.boundingBox();
      return !!slide && !!controls && slide.y + slide.height <= controls.y + 1;
    })
    .toBe(true);
  await start.click();
  await expect.poll(fullscreen).toBe(true);
  await expect(bar).toBeHidden();
  await expect(toggle).toHaveAccessibleName(/退出全屏|Exit fullscreen/);
  await page.keyboard.press("ArrowRight");
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await page.keyboard.press("f");
  await expect.poll(fullscreen).toBe(false);
  await expect(bar).toBeHidden();
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await page.mouse.move(120, 700);
  await expect(toggle).toHaveAccessibleName(/全屏放映|Present fullscreen/);
  await toggle.click();
  await expect.poll(fullscreen).toBe(true);
  await page.keyboard.press("Escape");
  await expect.poll(fullscreen).toBe(false);
  await expect(bar).toBeHidden();
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await page.keyboard.press("Escape");
  await expect(bar).toBeVisible();
  await page.locator("[data-cmd=startWindowed]").click();
  await expect(bar).toBeHidden();
  expect(await fullscreen()).toBe(false);
  await page.keyboard.press("f");
  await expect.poll(fullscreen).toBe(true);
  await expect(frame).toHaveAttribute("data-step-index", "0");
});

test("a blocked fullscreen request keeps the show usable and can be retried", async ({
  page,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.addInitScript(() => {
    const original = Element.prototype.requestFullscreen;
    Element.prototype.requestFullscreen = async () => {
      Element.prototype.requestFullscreen = original;
      throw new TypeError("Fullscreen disabled by embedder");
    };
  });
  await page.goto(url);
  await page.keyboard.press("f");
  await expect(page.locator("#tip")).toHaveText(
    /浏览器未能切换全屏|Could not switch fullscreen/,
  );
  await expect(page.locator(".bar")).toBeHidden();
  await page.keyboard.press("ArrowRight");
  const frame = page.locator("#screen .frame");
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await page.keyboard.press("f");
  await expect
    .poll(() => page.evaluate(() => !!document.fullscreenElement))
    .toBe(true);
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await expect(page.locator("#tip")).toBeHidden({ timeout: 1500 });
  expect(errors).toEqual([]);
});

test("offline dual display, speaker controls, reverse, seek and annotations", async ({
  page,
  context,
}) => {
  const outside: string[] = [],
    errors: string[] = [];
  context.on("request", (r) => {
    if (/^https?:/.test(r.url())) outside.push(r.url());
  });
  context.on("weberror", (e) => errors.push(e.error().message));
  await page.goto(url);
  await expect(page.locator(".atom")).toHaveCount(18);
  const next = context.waitForEvent("page");
  await page.locator("[data-cmd=presenter]").click();
  const partner = await next;
  await expect(
    partner.locator("[data-playback-command=fullscreen]"),
  ).toHaveCount(0);
  await expect(partner.locator("#counter")).toHaveText("0 / 5");
  const preview = partner.locator("#next .frame");
  await expect(preview.locator("[data-id=slot0]")).toHaveText("B");
  // A populated frame can still be clipped entirely by the preview viewport.
  await expect(preview).toBeInViewport({ ratio: 0.98 });
  await partner.keyboard.press("ArrowRight");
  await expect(partner.locator("#notes")).toContainText("两条出边");
  await expect(page.locator("[data-id=slot0]")).toHaveText("B");
  await expect(preview.locator("[data-id=slot0]")).toHaveText("C");
  await expect(preview).toBeInViewport({ ratio: 0.98 });
  await partner.keyboard.press("ArrowLeft");
  await expect(page.locator("[data-id=slot0]")).toHaveText("A");
  await partner.keyboard.press("3");
  await partner.keyboard.press("Enter");
  await expect(partner.locator("#counter")).toHaveText("3 / 5");
  await partner.setViewportSize({ width: 780, height: 540 });
  await expect(preview).toBeInViewport({ ratio: 0.98 });
  await expect(page.locator("[data-id=slot1]")).toHaveText("E");
  await partner.keyboard.press("b");
  await expect(page.locator("#mask")).toBeVisible();
  await partner.keyboard.press("b");
  await expect(page.locator("#mask")).toBeHidden();
  await partner.keyboard.press("p");
  await expect(partner.locator("[data-cmd=pen]")).toHaveClass(/on/);
  await page.mouse.move(215, 150);
  await page.mouse.down();
  await page.mouse.move(450, 330, { steps: 8 });
  await page.mouse.up();
  await expect(partner.locator("#main polyline")).toHaveCount(1);
  const frame = page.locator("#screen .frame");
  await expect(frame).toHaveAttribute("data-tool", "pen");
  const cursor = () => frame.evaluate((el) => getComputedStyle(el).cursor);
  const nib = await cursor();
  expect(nib).toContain("url(");
  await page.keyboard.down("Control");
  try {
    await page.mouse.down();
    await page.mouse.move(540, 350);
    await expect(frame.locator(".light.live")).toHaveCount(1);
    await expect(frame).toHaveCSS("cursor", "none");
    await expect(partner.locator("#main .light.live")).toHaveCount(1);
    await page.mouse.up();
  } finally {
    await page.keyboard.up("Control");
  }
  await expect(frame).toHaveCSS("cursor", nib);
  await expect(frame.locator(".light.live")).toHaveCount(0);
  await partner.keyboard.press("l");
  await expect(frame).toHaveAttribute("data-tool", "laser");
  await page.mouse.move(515, 310);
  await expect(frame).toHaveCSS("cursor", "none");
  await expect(frame.locator(".light.live")).toHaveCount(1);
  await expect(partner.locator("#main .frame").first()).toHaveCSS(
    "cursor",
    "none",
  );
  await expect(partner.locator("[data-cmd=pen]")).not.toHaveCSS(
    "cursor",
    "none",
  );
  await partner.keyboard.press("h");
  await expect(frame).toHaveAttribute("data-tool", "highlighter");
  await expect(frame).not.toHaveCSS("cursor", "none");
  expect(await cursor()).not.toEqual(nib);
  await page.mouse.move(220, 430);
  await page.mouse.down();
  await page.mouse.move(410, 430, { steps: 4 });
  await page.mouse.up();
  await expect(partner.locator("#main polyline")).toHaveCount(2);
  await partner.keyboard.press("Shift+e");
  await expect(frame).toHaveAttribute("data-tool", "eraser");
  await page.mouse.click(215, 150);
  await expect(partner.locator("#main polyline")).toHaveCount(1);
  await expect(page.locator("#screen polyline")).toHaveAttribute(
    "stroke",
    "#ffe234",
  );
  await partner.keyboard.press("e");
  await expect(page.locator("polyline")).toHaveCount(0);
  await partner.close();
  const opened = context.waitForEvent("page");
  await page.keyboard.press("s");
  const again = await opened;
  await expect(again.locator("#counter")).toHaveText("3 / 5");
  await again.keyboard.press("g");
  await expect(again.locator("#overview button")).toHaveCount(6);
  expect(outside).toEqual([]);
  expect(errors).toEqual([]);
});
test("stripped notes, inert markup, blocked speaker fallback", async ({
  page,
}) => {
  const data = JSON.parse(
    readFileSync(resolve(root, "examples/traversal.deziro.json"), "utf8"),
  );
  data.steps[0].note = "NEVER_EXPORT_123";
  data.base.elements[2].content =
    '<script>window.injected=true</script><span style="background-image:url(http://example.org);font-weight:bold" onclick="alert(1)">Good</span>';
  const json = resolve(tmp, "strip.deziro.json"),
    p = resolve(tmp, "strip.html");
  writeFileSync(json, JSON.stringify(data));
  execFileSync(cli, ["export", json, p, "--overwrite"]);
  const html = readFileSync(p, "utf8");
  expect(html.includes("NEVER_EXPORT_123")).toBe(false);
  expect(html.includes("STIX Two Math")).toBe(true);
  expect(html.includes("data:font/woff2;base64,")).toBe(true);
  expect(html.includes("SIL OPEN FONT LICENSE Version 1.1")).toBe(true);
  expect(html.includes("KaTeX_Caligraphic")).toBe(false);
  await page.addInitScript(() => {
    window.open = () => null;
  });
  await page.goto(pathToFileURL(p).href);
  const content = page.locator("[data-id=title]");
  await expect(content).toHaveText("Good");
  expect(await content.innerHTML()).not.toMatch(/script|onclick|example\.org/);
  await page.locator("[data-cmd=presenter]").click();
  await expect(page.locator("#floating")).toBeVisible();
  await expect(page.locator("#tip")).toContainText("弹窗");
});
test("UTF-16 range sample, reverse from arbitrary step, no accumulated drift", async ({
  page,
}) => {
  const raw = readFileSync(resolve(root, "docs/spec.md"), "utf8")
    .split("```json")[1]
    .split("```")[0];
  const json = resolve(tmp, "range.deziro.json"),
    p = resolve(tmp, "range.html");
  writeFileSync(json, raw);
  execFileSync(cli, ["export", json, p, "--notes", "--overwrite"]);
  await page.goto(pathToFileURL(p).href);
  const node = page.locator("[data-id=node_atg]");
  await page.keyboard.press("3");
  await page.keyboard.press("Enter");
  await expect(node).toHaveText("ATG");
  const pos = await node.boundingBox();
  await page.keyboard.press("ArrowLeft");
  await expect(node).toHaveText("Depth: 42x");
  await page.waitForTimeout(250);
  await page.keyboard.press("ArrowLeft");
  await page.waitForTimeout(680);
  await expect(node).toHaveText("ATG");
  expect(await node.boundingBox()).toEqual(pos);
  await page.keyboard.press("ArrowLeft");
  await expect(node).toHaveCount(0);
});

test("100 complete forward/reverse cycles return all CSS poses to Base", async ({
  page,
}) => {
  await page.clock.install({ time: new Date("2026-06-01T00:00:00Z") });
  await page.goto(url);
  await page.evaluate(() => document.fonts.ready.then(() => true));
  const poses = () =>
    page.locator("#screen .atom, #screen .wires g").evaluateAll((els) =>
      els.map((e) => {
        const rect = e.getBoundingClientRect();
        return {
          id: e.getAttribute("data-id"),
          text: e.textContent,
          style: e.getAttribute("style"),
          bounds: [rect.x, rect.y, rect.width, rect.height],
          path: e.querySelector("path")?.getAttribute("d"),
        };
      }),
    );
  await page
    .locator("[data-cmd=startWindowed]")
    .evaluate((el: HTMLElement) => el.click());
  const before = await poses();
  expect(before.length).toBeGreaterThan(18);
  const frame = page.locator("#screen .frame");
  for (let i = 0; i < 100; i++) {
    await page.keyboard.press("ArrowRight");
    await page.clock.fastForward(820);
    expect(await frame.getAttribute("data-step-index")).toBe("1");
    await page.keyboard.press("ArrowLeft");
    await page.clock.fastForward(820);
    expect(await frame.getAttribute("data-step-index")).toBe("0");
  }
  expect(await poses()).toEqual(before);
});

test("offline clocks and in-motion frame positions", async ({
  page,
  context,
}) => {
  await page.goto(url);
  const opened = context.waitForEvent("page");
  await page.locator("[data-cmd=presenter]").click();
  const other = await opened;
  await expect(other.locator("#counter")).toHaveText("0 / 5");
  await other.keyboard.press("ArrowRight");
  const frame = async (p: typeof page) =>
    p.evaluate(() => {
      const d = document.querySelector<HTMLElement>(".frame")!.dataset;
      return {
        pos: Number(d.positionMs),
        status: d.playback,
        index: d.stepIndex,
      };
    });
  const samples: number[] = [];
  for (let i = 0; i < 12; i++) {
    await page.waitForTimeout(32);
    const [a, b] = await Promise.all([frame(page), frame(other)]);
    if (
      a.index === "1" &&
      b.index === "1" &&
      a.status === "playing" &&
      b.status === "playing"
    )
      samples.push(Math.abs(a.pos - b.pos));
  }
  expect(samples.length).toBeGreaterThan(0);
  console.log(
    "Offline window samples",
    samples.length,
    "max frame offset",
    Math.max(...samples).toFixed(2),
    "ms",
  );
  if (process.env.SLIDES_TIMING)
    expect(Math.max(...samples)).toBeLessThanOrEqual(50);
  await expect(other.locator("#main [data-id=slot0]")).toHaveText("B");
  await expect(page.locator("#screen [data-id=slot0]")).toHaveText("B");
});

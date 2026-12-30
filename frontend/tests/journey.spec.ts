import { test, expect, type Page, type TestInfo } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { readFileSync, writeFileSync } from "node:fs";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
function exportHTML(info: TestInfo) {
  const p = info.outputPath("live.html");
  execFileSync(cli, ["export", resolve("../examples/explore.deziro.json"), p], {
    windowsHide: true,
  });
  expect(readFileSync(p, "utf8")).not.toContain("在移动时点击蓝色中点");
  return pathToFileURL(p).href;
}
function record(page: Page) {
  const warnings: string[] = [];
  page
    .context()
    .on("weberror", (error) => warnings.push(error.error().message));
  page.context().on("request", (req) => {
    if (/^https?:/.test(req.url())) warnings.push(req.url());
  });
  return warnings;
}
test("interactive controls freeze two levels, reverse the restored animation, and undo live poses", async ({
  page,
}, info) => {
  const warnings = record(page);
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(exportHTML(info));
  await page.locator("#screen .frame[data-step-index]").waitFor();
  const frame = page.locator("#screen .frame");
  const at = (id: string) => frame.locator('[data-id="' + id + '"]:visible');
  const click = async (id: string) => {
    const box = await at(id).boundingBox();
    if (!box) throw Error("hidden target " + id);
    await page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  };
  await expect(at("number")).toHaveText("计数 0");
  await click("count");
  await expect(at("number")).toHaveText("计数 1");
  await click("info");
  await expect(at("label")).toBeVisible();
  await page.screenshot({ path: info.outputPath("rail.png") });
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(480);
  const point = () => at("dot").evaluate((n: HTMLElement) => n.style.transform);
  // Force a paint at the exact controller timestamp. An animation frame
  // scheduled a few milliseconds earlier is not the point being saved.
  await page.keyboard.press("k");
  const before = await point();
  await page.keyboard.press("k");
  await expect(frame).toHaveAttribute("data-playback", "playing");
  await click("tick1");
  await expect(frame).toHaveAttribute("data-scene", "origin");
  await click("middle");
  await expect(frame).toHaveAttribute("data-depth", "2");
  await page.clock.runFor(1800);
  await page.keyboard.press("Escape");
  await expect(frame).toHaveAttribute("data-scene", "origin");
  await page.keyboard.press("Escape");
  await expect(frame).toHaveAttribute("data-depth", "0");
  await expect(frame).toHaveAttribute("data-playback", "paused");
  await expect(frame).toHaveAttribute("data-position-ms", "480");
  await expect(at("number")).toHaveText("计数 1");
  await expect(at("label")).toBeVisible();
  expect(await point()).toBe(before);
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(160);
  await page.keyboard.press("k");
  await expect(frame).toHaveAttribute("data-position-ms", "320");
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(1600);
  await expect(frame).toHaveAttribute("data-playback", "idle");
  const end = await point();
  await page.keyboard.press("x");
  await page.mouse.move(74, 400);
  await page.mouse.down();
  await page.mouse.move(216, 360, { steps: 5 });
  await page.mouse.up();
  expect(await point()).not.toBe(end);
  await page.keyboard.press("Control+z");
  expect(await point()).toBe(end);
  await page.keyboard.press("Escape");
  await page.mouse.move(78, 400);
  await page.mouse.down();
  await page.mouse.move(170, 410, { steps: 5 });
  await page.mouse.up();
  expect(await point()).not.toBe(end);
  await page.keyboard.press("r");
  expect(await point()).toBe(end);
  await at("go").focus();
  await page.keyboard.press("Enter");
  await expect(frame).toHaveAttribute("data-scene", "origin");
  await page.keyboard.press("Backspace");
  await expect(frame).toHaveAttribute("data-scene", "root");
  expect(warnings).toEqual([]);
});
test("stage interpolation, independent columns, one-to-many tracking and speaker reconnect", async ({
  page,
  context,
}, info) => {
  const warnings = record(page);
  await page.goto(exportHTML(info));
  const companion = context.waitForEvent("page");
  await page.locator("[data-cmd=presenter]").click();
  const speaker = await companion;
  await expect(speaker.locator("#counter")).not.toBeEmpty();
  await speaker.keyboard.press("2");
  await speaker.keyboard.press("Enter");
  const screen = page.locator("#screen"),
    cols = screen.locator(".compare-cell");
  const dot = (i: number) =>
    screen.locator('[data-view="view' + i + '"] [data-id="dot"]');
  const geom = (i: number) =>
    dot(i).evaluate((n: HTMLElement) => n.style.transform);
  await expect(cols).toHaveCount(4);
  await expect(speaker.locator("#main .compare-cell")).toHaveCount(4);
  await page.screenshot({ path: info.outputPath("columns.png") });
  const slider = page.locator("[data-live=phaseTrack]");
  const set = async (v: number) =>
    slider.evaluate((n: HTMLInputElement, t) => {
      n.value = String(t);
      n.dispatchEvent(new Event("input", { bubbles: true }));
    }, v);
  const start = await geom(1);
  await set(580);
  await expect(screen.locator(".compare-gap:visible")).toHaveCount(1);
  const motion = await geom(1);
  expect(motion).not.toBe(start);
  await set(0);
  expect(await geom(1)).toBe(start);
  await set(580);
  expect(await geom(1)).toBe(motion);
  await dot(1).click();
  await expect(screen.locator(".linked-mark:visible")).toHaveCount(3);
  await page.locator("[data-live=lockTrack]").click();
  await set(2000);
  await expect(screen.locator(".linked-mark:visible")).toHaveCount(4);
  await expect(screen.locator(".compare-gap:visible")).toHaveCount(0);
  const last = await geom(3);
  await page.locator("[data-focus-view=view0]").click();
  await expect(cols).toHaveCount(1);
  const focus = await geom(0);
  await page.keyboard.press("ArrowLeft");
  await expect.poll(() => geom(0)).not.toBe(focus);
  await page.locator("[data-live=compareViews]").click();
  await page.locator(".dz-picker [data-op=pair]").click();
  await page.locator("[data-live=viewLabel2]").click();
  await page.locator(".dz-picker [data-op=view2]").click();
  await expect(cols).toHaveCount(2);
  await expect(speaker.locator("#main [data-view=view2]")).toBeVisible();
  await speaker.locator("[data-live=compareViews]").click();
  await speaker.locator(".dz-picker [data-op=four]").click();
  await expect(cols).toHaveCount(4);
  expect(await geom(3)).toBe(last);
  await page.locator("[data-live=cameraLink]").click();
  await page.keyboard.press("Alt+ArrowRight");
  expect(await geom(3)).not.toBe(last);
  const rotated = await geom(3);
  await speaker.close();
  const reopened = context.waitForEvent("page");
  await page.keyboard.press("s");
  const again = await reopened;
  await expect(again.locator("#main .linked-mark:visible")).toHaveCount(4);
  await expect
    .poll(() =>
      again
        .locator("#main [data-view=view3] [data-id=dot]")
        .evaluate((n: HTMLElement) => n.style.transform),
    )
    .toBe(rotated);
  await again.screenshot({ path: info.outputPath("reconnected.png") });
  expect(warnings).toEqual([]);
});
test("a timed comparison uses one clock for the clicker, scrubber and focused view", async ({
  page,
}, info) => {
  const warnings = record(page);
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(exportHTML(info));
  await page.locator("#screen .frame[data-step-index]").waitFor();
  const frame = page.locator("#screen .frame");
  const sample = () =>
    frame
      .locator('[data-id="dot"]:visible')
      .evaluateAll((ns) => ns.map((n) => (n as HTMLElement).style.transform));
  const key = (k: string) => page.keyboard.press(k);
  const control = (q: string) =>
    page.locator(q).evaluate((n: HTMLElement) => n.click());
  await key("2");
  await key("Enter");
  const base = await sample();
  expect(base.length).toBe(4);
  await key("ArrowRight");
  await page.clock.runFor(520);
  await key("k");
  const before = await sample();
  expect(before.length).toBe(3);
  const track = page.locator("[data-live=phaseTrack]");
  await expect(track).toHaveValue("400");
  await expect(frame).toHaveAttribute("data-position-ms", "520");
  await control("[data-focus-view=view1]");
  await key("ArrowRight");
  await key("Alt+ArrowRight");
  expect((await sample())[0]).not.toEqual(before[1]);
  await key("Escape");
  expect(await sample()).toEqual(before);
  await key("ArrowLeft");
  await page.clock.runFor(260);
  await key("k");
  await expect(track).toHaveValue("200");
  expect(await sample()).not.toEqual(before);
  await track.evaluate((n: HTMLInputElement) => {
    n.value = "400";
    n.dispatchEvent(new Event("input", { bubbles: true }));
  });
  expect(await sample()).toEqual(before);
  await key("ArrowRight");
  await page.clock.runFor(860);
  await expect(frame).toHaveAttribute("data-playback", "idle");
  await expect(track).toHaveValue("1000");
  await key("ArrowRight");
  await page.clock.runFor(80);
  await expect(track).toHaveValue("2000");
  expect((await sample()).length).toBe(4);
  expect(warnings).toEqual([]);
});
test("adaptive lanes reflow public text without leaking notes or losing the illustration", async ({
  page,
}, info) => {
  const source = JSON.parse(
    readFileSync(resolve("../examples/explore.deziro.json"), "utf8"),
  );
  const host = source.scenes.find(
    (scene: { id: string }) => scene.id === "matrix",
  );
  for (const view of host.views) {
    const target = source.scenes.find(
      (scene: { id: string }) => scene.id === view.sceneId,
    );
    view.adaptive = true;
    view.accent = "#2560ac";
    view.region = { x: 190, y: 125, w: 900, h: 460 };
    target.base.elements[0].role = "Title";
    target.steps[0].note = "PRIVATE_COLUMN_SENTINEL";
    target.base.elements.push({
      id: "legend",
      type: "text",
      role: "Body",
      x: 85,
      y: 597,
      w: 930,
      h: 60,
      content: "A <strong>new</strong><br>line",
    });
    target.base.elements.push({
      id: "hidden",
      type: "text",
      role: "Caption",
      x: 85,
      y: 660,
      w: 780,
      h: 43,
      visible: false,
      content: "invisible",
    });
  }
  const file = info.outputPath("lanes.json"),
    html = info.outputPath("lanes.html");
  writeFileSync(file, JSON.stringify(source));
  execFileSync(cli, ["export", file, html], { windowsHide: true });
  expect(readFileSync(html, "utf8")).not.toContain("PRIVATE_COLUMN_SENTINEL");
  const issues = record(page);
  await page.goto(pathToFileURL(html).href);
  const k = (key: string) => page.keyboard.press(key);
  await k("2");
  await k("Enter");
  const screen = page.locator("#screen");
  const first = screen.locator('[data-view="view0"]');
  await expect(first.locator(".column-body")).toHaveText("A new line");
  await expect(first.locator(".column-caption")).toBeHidden();
  await expect(first.locator('[data-id="name"]')).not.toHaveAttribute(
    "tabindex",
    "0",
  );
  await expect(first.locator('[data-id="dot"]')).toHaveAttribute(
    "tabindex",
    "0",
  );
  await page
    .locator("[data-live=phaseTrack]")
    .evaluate((e: HTMLInputElement) => {
      e.value = "280";
      e.dispatchEvent(new Event("input", { bubbles: true }));
    });
  await expect(screen.locator(".column-body:visible")).toHaveCount(3);
  const select = first.locator(".compare-name");
  await select.focus();
  await k("Enter");
  await expect(screen.locator(".compare-cell")).toHaveCount(1);
  await expect(first.locator(".column-body")).toHaveCount(0);
  const companion = page.context().waitForEvent("page");
  await k("s");
  const speaker = await companion;
  await expect(speaker.locator("#next .compare-state")).toContainText("2 / 2");
  await speaker.locator("[data-cmd=next]").click();
  await expect(first.locator(".compare-state")).toContainText("2 / 2");
  await k("PageDown");
  await expect(screen.locator(".compare-cell")).toHaveCount(4);
  await expect(page.locator("[data-live=phaseTrack]")).toHaveValue("280");
  await expect(first.locator(".column-body")).toHaveText("A new line");
  await select.click();
  await expect(screen.locator(".compare-cell")).toHaveCount(1);
  await page.locator("[data-live=backToCompare]").click();
  await expect(screen.locator(".compare-cell")).toHaveCount(4);
  expect(issues).toEqual([]);
});
test("reduced-motion viewers can reach and exit a child by keyboard", async ({
  page,
}, info) => {
  const warnings = record(page);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto(exportHTML(info));
  await page.locator("#screen [data-id=go]").focus();
  await page.keyboard.press("Enter");
  await expect(page.locator("#screen .frame")).toHaveAttribute(
    "data-depth",
    "1",
  );
  await page.locator("[data-live=returnHome]").click();
  await expect(page.locator("#screen .frame")).toHaveAttribute(
    "data-depth",
    "0",
  );
  expect(warnings).toEqual([]);
});

test("focus inherits a running stage across column stops and respects a manual pause", async ({
  page,
}, info) => {
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(exportHTML(info));
  await page.locator("#screen .frame[data-step-index]").waitFor();
  const key = (k: string) => page.keyboard.press(k);
  const frame = page.locator("#screen .frame");
  const track = page.locator("[data-live=phaseTrack]");
  const dot = () =>
    frame
      .locator('[data-view="view1"] [data-id="dot"]')
      .evaluate((el: HTMLElement) => el.style.transform);
  await key("2");
  await key("Enter");
  await key("ArrowRight");
  await page.clock.runFor(325);
  await key("Alt+2");
  await expect(frame).toHaveAttribute("data-playback", "playing");
  await expect(track).toHaveValue("500");
  const first = await dot();
  await page.clock.runFor(500);
  expect(await dot()).not.toBe(first);
  expect(Number(await track.inputValue())).toBeGreaterThan(1200);
  await expect(page.locator("[data-live=phaseLabel]")).toHaveJSProperty(
    "value",
    "2",
  );
  await page.clock.runFor(560);
  await expect(frame).toHaveAttribute("data-playback", "idle");
  await expect(track).toHaveValue("2000");
  await key("Escape");
  await expect(track).toHaveValue("1000");
  await key("PageUp");
  await page.clock.runFor(325);
  await page.locator("[data-focus-view=view1]").click();
  await expect(frame).toHaveAttribute("data-playback", "playing");
  await page.clock.runFor(325);
  await key("k");
  await expect(track).toHaveValue("1000");
  await key("Escape");
  await key("Alt+2");
  const held = await dot();
  await page.clock.runFor(700);
  await expect(frame).toHaveAttribute("data-playback", "paused");
  expect(await dot()).toBe(held);
  await key("k");
  await page.clock.runFor(710);
  await expect(frame).toHaveAttribute("data-playback", "idle");
  await expect(track).toHaveValue("0");
  await key("Escape");
  await expect(frame.locator(".compare-cell")).toHaveCount(4);
});
test("focused playback interpolates in both directions and restores the board", async ({
  page,
}, info) => {
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(exportHTML(info));
  await page.locator("#screen .frame[data-step-index]").waitFor();
  const key = (k: string) => page.keyboard.press(k);
  await key("2");
  await key("Enter");
  const frame = page.locator("#screen .frame");
  const track = page.locator("[data-live=phaseTrack]");
  const position = () =>
    frame
      .locator('[data-view="view1"] [data-id="dot"]')
      .evaluate((el: HTMLElement) => el.style.transform);
  const boardIndex = await frame.getAttribute("data-step-index");
  await key("Alt+2");
  const start = await position();
  await expect(track).toHaveAttribute("max", "3000");
  await page.locator("[data-live=next]").click();
  await page.clock.runFor(315);
  await expect(frame).toHaveAttribute("data-playback", "playing");
  const middle = await position();
  expect(middle).not.toBe(start);
  await key("k");
  await page.clock.runFor(800);
  await expect(frame).toHaveAttribute("data-playback", "paused");
  const held = await position();
  await key("k");
  await page.clock.runFor(420);
  const end = await position();
  expect(end).not.toBe(middle);
  expect(end).not.toBe(held);
  await expect(track).toHaveValue("1000");
  await key("ArrowLeft");
  await page.clock.runFor(240);
  expect(await position()).not.toBe(end);
  expect(await position()).not.toBe(start);
  await page.clock.runFor(550);
  expect(await position()).toBe(start);
  await key("PageDown");
  await page.clock.runFor(220);
  await key("PageUp");
  await page.clock.runFor(300);
  expect(await position()).toBe(start);
  await track.evaluate((el: HTMLInputElement) => {
    el.value = "1550";
    el.dispatchEvent(new Event("input", { bubbles: true }));
  });
  await expect(track).toHaveValue("1550");
  await key("ArrowRight");
  await page.clock.runFor(400);
  await expect(track).toHaveValue("2000");
  await key("Escape");
  await expect(frame).toHaveAttribute("data-step-index", boardIndex!);
  await expect(frame.locator(".compare-cell")).toHaveCount(4);
  await expect(track).toHaveValue("0");
});

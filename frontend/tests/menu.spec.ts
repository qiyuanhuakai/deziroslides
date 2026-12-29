import { test, expect, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
async function start(
  page: Page,
  file: string,
  name: string,
  options: string[] = [],
) {
  execFileSync(
    cli,
    [
      "export",
      resolve("../examples/" + name + ".deziro.json"),
      file,
      "--language",
      "zh",
      ...options,
    ],
    { windowsHide: true },
  );
  await page.goto(pathToFileURL(file).href);
  await page.locator("[data-cmd=startWindowed]").click();
  return async (...ids: string[]) => {
    await page.mouse.click(420, 310, { button: "right" });
    for (const id of ids)
      await page
        .locator('.playback-menu [data-op="' + id + '"]')
        .click({ timeout: 2500 });
  };
}
test("right-click map visits and returns without changing the original slide", async ({
  page,
}, info) => {
  const pick = await start(page, info.outputPath("map.html"), "route");
  const frame = page.locator("#screen .frame");
  await pick("menuNavigate", "spaceMap");
  const dlg = page.locator("dialog.speaker-map");
  await expect(dlg).toBeVisible();
  await expect(dlg.locator("select")).toHaveCount(0);
  const route = dlg.locator(".dialog-picker").first();
  await route.click({ button: "right" });
  const choices = dlg.getByRole("menuitemradio");
  await expect(choices.first()).toBeChecked();
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(route).toBeFocused();
  await route.click();
  await expect(choices.nth(1)).toBeChecked();
  await page.keyboard.press("Escape");
  const steps = dlg.locator(".dialog-picker").last();
  await steps.press("ArrowDown");
  await expect(choices.first()).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(steps).toBeFocused();
  const search = dlg.locator("input[type=search]");
  await search.fill("no such page");
  await expect(route).toBeDisabled();
  await expect(steps).toBeDisabled();
  await search.click({ button: "right" });
  await dlg.locator('[data-op="selectAll"]').click();
  await page.keyboard.press("Backspace");
  await expect(search).toHaveValue("");
  await route.click();
  await choices.nth(1).click();
  await dlg.locator("header").click({ button: "right" });
  await dlg.locator('[data-op="mapTemp"]').click();
  await expect(dlg).toHaveCount(0);
  await expect(frame).toHaveAttribute("data-depth", "1");
  await pick("returnHome");
  await expect(frame).toHaveAttribute("data-depth", "0");
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await pick("menuNavigate", "menuJump");
  await page.locator(".locate-dialog input").fill("2.1");
  await page.locator(".locate-dialog button").first().click();
  await expect(frame).toHaveAttribute("data-step-index", "2");
});
test("right-click layer spacing, orbit, undo, notes and speaker controls", async ({
  page,
}, info) => {
  const pick = await start(page, info.outputPath("space.html"), "explore");
  const spacing = page.locator(".live-controls input[type=range]").first();
  await pick("menuSpace", "fanTool");
  await expect(spacing).toBeVisible();
  await pick("menuSpace", "menuFanPlus");
  await expect(spacing).toHaveValue("48");
  await pick("liveUndo");
  await expect(spacing).toHaveValue("0");
  await pick("menuSpace", "menuFanPlus");
  await pick("menuSpace", "menuFold");
  await expect(spacing).toHaveValue("0");
  await expect(spacing).toBeHidden();
  const dot = page.locator('#screen [data-id="dot"]:visible');
  const pose = () => dot.evaluate((n: HTMLElement) => n.style.transform);
  const initial = await pose();
  await pick("menuSpace", "menuOrbitRight");
  await expect.poll(pose).not.toBe(initial);
  await pick("menuSpace", "menuReset");
  await expect.poll(pose).toBe(initial);
  await pick("menuDisplay", "menuNotes");
  await expect(page.locator("#floating")).toBeVisible();
  const popup = page.waitForEvent("popup");
  await pick("menuDisplay", "presenter");
  const speaker = await popup;
  await expect(speaker.locator("#counter")).not.toBeEmpty();
  await speaker.setViewportSize({ width: 780, height: 540 });
  await expect(speaker.locator("#floating")).toHaveCount(0);
  await expect(page.locator("#floatingText")).toContainText("未包含");
  expect(
    await speaker
      .locator(".header button")
      .evaluateAll((btns) =>
        btns.every(
          (b) =>
            b.getBoundingClientRect().height < 40 &&
            b.getBoundingClientRect().right <= innerWidth,
        ),
      ),
  ).toBe(true);
  await speaker.mouse.click(220, 152, { button: "right" });
  await speaker.locator(".playback-menu [data-op=next]").click();
  await expect(page.locator("#screen .frame")).toHaveAttribute(
    "data-step-index",
    "1",
  );
  await speaker.close();
});

test("right-click can pause and resume an active step", async ({
  page,
}, info) => {
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  const pick = await start(page, info.outputPath("pause.html"), "explore");
  const frame = page.locator("#screen .frame");
  await pick("next");
  await page.clock.runFor(240);
  await pick("holdFrame");
  await expect(frame).toHaveAttribute("data-playback", "paused");
  await page.clock.runFor(1800);
  await expect(frame).toHaveAttribute("data-position-ms", "240");
  await pick("resumeFrame");
  await expect(frame).toHaveAttribute("data-playback", "playing");
  await page.clock.runFor(1800);
  await expect(frame).toHaveAttribute("data-playback", "idle");
});

test("right-click comparison supports focus and pair without modifier keys", async ({
  page,
}, info) => {
  const pick = await start(page, info.outputPath("compare.html"), "explore");
  await page.keyboard.press("2");
  await page.keyboard.press("Enter");
  const cells = page.locator("#screen .compare-cell:visible");
  await expect(cells).toHaveCount(4);
  await pick("menuFocus", "focus-view0");
  await expect(cells).toHaveCount(1);
  await pick("backToCompare");
  await expect(cells).toHaveCount(4);
  await pick("menuFocus", "compare_pair", "first-view0", "second-view2");
  await expect(cells).toHaveCount(2);
  expect(
    await cells.evaluateAll((c) => c.map((e) => e.getAttribute("data-view"))),
  ).toEqual(["view0", "view2"]);
  await pick("menuSpace", "zoomIn");
  await pick("menuSpace", "menuReset");
  await pick("menuFocus", "compare_overview");
  await expect(cells).toHaveCount(4);
});

test("audience tools float, sleep and wake without resizing the slide", async ({
  page,
}, info) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await start(page, info.outputPath("floating.html"), "explore");
  await page.mouse.move(600, 200);
  await page.keyboard.press("2");
  await page.keyboard.press("Enter");
  const frame = page.locator("#screen .frame");
  const bar = page.locator("#app > .live-controls");
  const nav = page.locator("#app > .stage-nav");
  await expect(bar).toHaveCSS("opacity", "1");
  const initial = await frame.boundingBox();
  expect(initial?.height).toBeCloseTo(720, 0);
  await page.clock.runFor(2500);
  for (const tools of [bar, nav]) {
    await expect(tools).toHaveCSS("opacity", "0");
    await expect(tools).toHaveCSS("pointer-events", "none");
  }
  await page.mouse.move(640, 718);
  await expect(nav).toHaveCSS("opacity", "1");
  await expect(bar).toHaveCSS("opacity", "1");
  expect(await frame.boundingBox()).toEqual(initial);
  const mode = bar.locator("[data-live=compareViews]");
  await mode.click();
  await page.mouse.move(800, 200);
  await page.clock.runFor(3100);
  await expect(bar).toHaveCSS("opacity", "1");
  await page.locator(".dz-picker [data-op=pair]").click();
  await expect(frame.locator(".compare-cell")).toHaveCount(2);
  await page.mouse.move(640, 710);
  const track = bar.locator("[data-live=phaseTrack]");
  await track.hover();
  await page.mouse.down();
  await page.mouse.move(730, 350);
  await page.clock.runFor(3000);
  await expect(bar).toHaveCSS("opacity", "1");
  await page.mouse.up();
  await page.mouse.move(300, 220);
  await page.clock.runFor(2600);
  await expect(bar).toHaveCSS("opacity", "0");
  await page.keyboard.press("Tab");
  await mode.focus();
  await expect(bar).toHaveCSS("opacity", "1");
  expect(await frame.boundingBox()).toEqual(initial);
});
test.describe("touch presentation", () => {
  test.use({ hasTouch: true, reducedMotion: "reduce" });
  test("a tap on the lower edge wakes the tools without advancing", async ({
    page,
  }, info) => {
    await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
    await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
    await start(page, info.outputPath("touch.html"), "explore");
    await page.keyboard.press("2");
    await page.keyboard.press("Enter");
    const frame = page.locator("#screen .frame");
    const before = await frame.getAttribute("data-step-index");
    const bar = page.locator("#app > .live-controls");
    await page.clock.runFor(2700);
    await expect(bar).toHaveCSS("pointer-events", "none");
    await page.touchscreen.tap(640, 710);
    await page.clock.runFor(250);
    await expect(bar).toHaveCSS("pointer-events", "auto");
    await expect(frame).toHaveAttribute("data-step-index", before!);
    await bar.locator("[data-live=compareViews]").tap();
    await expect(page.locator(".dz-picker")).toBeVisible();
  });
});
test("comparison dropdown stays open through playback and consumes navigation keys", async ({
  page,
}, info) => {
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await start(page, info.outputPath("picker.html"), "explore");
  await page.keyboard.press("2");
  await page.keyboard.press("Enter");
  const frame = page.locator("#screen .frame");
  const mode = page.locator("[data-live=compareViews]");
  const phase = page.locator("[data-live=phaseLabel]");
  const popup = page.locator(".dz-menu.dz-picker");
  await expect(mode).toBeVisible();
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(210);
  await expect(frame).toHaveAttribute("data-playback", "playing");
  await mode.click();
  await expect(mode).toHaveAttribute("aria-expanded", "true");
  await expect(
    popup.getByRole("menuitemradio", { checked: true }),
  ).toBeFocused();
  await page.clock.runFor(2000);
  await expect(frame).toHaveAttribute("data-playback", "idle");
  await expect(popup).toBeVisible();
  await popup.getByText("双列比较").click();
  await expect(page.locator("#screen .compare-cell:visible")).toHaveCount(2);
  await phase.focus();
  await page.keyboard.press("ArrowDown");
  await expect(popup).toBeVisible();
  await page.keyboard.press("End");
  await page.keyboard.press("Enter");
  await expect(phase).toHaveText("终点");
  await mode.click();
  await phase.click();
  await expect(popup).toHaveAccessibleName("阶段");
  await page.keyboard.press("Escape");
  await expect(phase).toBeFocused();
  await expect(popup).toHaveCount(0);
  await expect(page.locator("#screen .compare-cell:visible")).toHaveCount(2);
});

test("audience and presenter share themed controls and localize right-click on sliders and pickers", async ({
  page,
}, info) => {
  await start(page, info.outputPath("both.html"), "explore");
  await page.keyboard.press("2");
  await page.keyboard.press("Enter");
  const opened = page.waitForEvent("popup");
  await page.keyboard.press("s");
  const speaker = await opened;
  await speaker.setViewportSize({ width: 780, height: 540 });
  await expect(speaker.locator("#console")).toHaveCSS(
    "background-color",
    await page
      .locator("body")
      .evaluate((b) => getComputedStyle(b).backgroundColor),
  );
  for (const view of [page, speaker]) {
    const bar = view.locator(".live-controls");
    await expect(bar.locator("[data-live=phaseTrack]")).toBeVisible();
    await expect(bar.locator("select")).toHaveCount(0);
    expect(
      await bar.evaluate(
        (b) =>
          b.scrollHeight <= b.clientHeight && b.scrollWidth <= b.clientWidth,
      ),
    ).toBe(true);
    for (const key of ["compareViews", "phaseTrack"]) {
      await bar.locator('[data-live="' + key + '"]').click({ button: "right" });
      const menu = view.getByRole("menu", { name: "放映菜单" });
      await expect(menu.getByText("定位与总览")).toBeVisible();
      await view.keyboard.press("Escape");
      await expect(menu).toHaveCount(0);
    }
  }
  await speaker.close();
});

test("offline controls use the requested native palette without changing the slide", async ({
  page,
}, info) => {
  for (const [skin, accent, radius] of [
    ["scifi", "#44e5ff", "3px"],
    ["cove", "#64ded2", "16px"],
    ["folio", "#ffa086", "0px"],
  ]) {
    const pick = await start(page, info.outputPath(skin + ".html"), "route", [
      "--player-theme",
      skin,
      "--player-dark",
    ]);
    const vars = await page.locator("body").evaluate((el) => {
      const style = getComputedStyle(el);
      return ["--accent", "--tool-radius"].map((k) =>
        style.getPropertyValue(k).trim(),
      );
    });
    expect(vars).toEqual([accent, radius]);
    await pick("menuNavigate");
    await expect(
      page.locator('.playback-menu [data-op="menuJump"]'),
    ).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(page.locator("#screen .frame")).toHaveAttribute(
      "data-step-index",
      "0",
    );
  }
});

import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { Deck, type Plan } from "./reference/plan";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
test("floating and speaker notes use the slide unless the current step has a note", async ({
  page,
}, info) => {
  const data = JSON.parse(
    readFileSync("../examples/route.deziro.json", "utf8"),
  );
  data.slides[1].note = "Slide note ABC";
  data.scenes[1].steps[0].note = "Step note XYZ";
  data.scenes[1].steps[1].note = "";
  const json = info.outputPath("notes.json"),
    file = info.outputPath("notes.html");
  writeFileSync(json, JSON.stringify(data));
  execFileSync(cli, ["export", json, file, "--notes"], { windowsHide: true });
  await page.goto(pathToFileURL(file).href);
  const popup = page.waitForEvent("popup");
  await page.locator("[data-cmd=presenter]").click();
  const speaker = await popup;
  await expect(speaker.locator("#counter")).not.toBeEmpty();
  await page.keyboard.press("n");
  for (const [index, note] of [
    ["2", "Slide note ABC"],
    ["2.1", "Step note XYZ"],
    ["2.2", "Slide note ABC"],
  ]) {
    await page.keyboard.type(index);
    await page.keyboard.press("Enter");
    await expect(page.locator("#floatingText")).toHaveText(note);
    await expect(speaker.locator("#notes")).toHaveText(note);
  }
  await page.locator("#floating button").click();
  await expect(page.locator("#floating")).toBeHidden();
  await speaker.close();
});
test("route positions, page jumps, notes, projected morph and reverse", async ({
  page,
  context,
}, info) => {
  const data = JSON.parse(
    readFileSync("../examples/route.deziro.json", "utf8"),
  );
  data.slides[0].note = "SPEAKER_ONLY_PAGE";
  data.scenes[1].steps[0].note = "SPEAKER_ONLY_STEP";
  const json = info.outputPath("route.json"),
    html = info.outputPath("route.html");
  writeFileSync(json, JSON.stringify(data));
  execFileSync(cli, ["export", json, html], { windowsHide: true });
  expect(readFileSync(html, "utf8")).not.toContain("SPEAKER_ONLY");
  const errors: string[] = [];
  context.on("weberror", (e) => errors.push(e.error().message));
  context.on("request", (r) => {
    if (/^https?:/.test(r.url())) errors.push(r.url());
  });
  await page.clock.install({ time: new Date("2025-05-10T14:00:00Z") });
  await page.clock.pauseAt(new Date("2025-05-10T14:00:01Z"));
  await page.goto(pathToFileURL(html).href);
  const plan: Plan = await page.evaluate(
    () => JSON.parse(document.getElementById("deziro-data")!.textContent!).plan,
  );
  const deck = new Deck(plan);
  const reference = JSON.stringify(deck.states);
  expect(plan.stops!.map((s) => s.slideId + s.stepIndex)).toEqual([
    "A0",
    "B0",
    "B1",
    "B2",
    "C0",
  ]);
  for (let loop = 0; loop < 100; loop++) {
    for (const idx of [1, 2, 3, 4, 3, 2, 1, 0]) {
      if (!idx) continue;
      const step = plan.steps[idx - 1];
      if (step.durationMs)
        expect(deck.sample(idx, 0).state).toEqual(deck.states[idx - 1].S);
      deck.sample(idx, step.durationMs / 2);
      expect(deck.sample(idx, step.durationMs).state).toEqual(
        deck.states[idx].S,
      );
    }
  }
  expect(JSON.stringify(deck.states)).toBe(reference);
  const frame = page.locator("#screen .frame"),
    orb = frame.locator("[data-id=orb]");
  const press = async (k: string, ms = 40) => {
    await page.keyboard.press(k);
    await page.clock.runFor(ms);
  };
  await expect(orb).toHaveCount(1);
  // Compare positions in the playback viewport, after the launch bar closes.
  await page
    .locator("[data-cmd=startWindowed]")
    .evaluate((el: HTMLElement) => el.click());
  const start = await orb.boundingBox();
  await press("ArrowRight", 300);
  await expect(frame).toHaveAttribute("data-playback", "playing");
  expect(await frame.locator(".atom").count()).toBe(3);
  const mid = await orb.boundingBox();
  expect(mid!.x + mid!.width / 2).toBeGreaterThan(440);
  expect(mid!.x + mid!.width / 2).toBeLessThan(540);
  await press("ArrowLeft", 400);
  await expect(frame).toHaveAttribute("data-step-index", "0");
  expect(await orb.boundingBox()).toEqual(start);
  for (const key of ["2", ".", "1", "Enter"]) await press(key);
  await expect(frame).toHaveAttribute("data-step-index", "2");
  for (const key of ["2", ".", "8", "Enter"]) await press(key);
  await expect(frame).toHaveAttribute("data-step-index", "2");
  await expect(page.locator("#tip")).toBeVisible();
  for (const key of ["3", "Enter"]) await press(key);
  await expect(frame).toHaveAttribute("data-step-index", "4");
  await press("ArrowLeft");
  await expect(frame).toHaveAttribute("data-step-index", "3");
  await press("g");
  await expect(page.locator("#overview button")).toHaveCount(3);
  await expect(page.locator("#overview h3")).toHaveCount(2);
  expect(errors).toEqual([]);
});

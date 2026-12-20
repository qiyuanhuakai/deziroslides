import { test, expect } from "@playwright/test";
import { execFileSync, spawnSync } from "node:child_process";
import { readFileSync, existsSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
const run = (...args: string[]) =>
  execFileSync(cli, args, { windowsHide: true, encoding: "utf8" });

test("the report gallery delivers the same dataset, route and public labels offline", async ({
  page,
  context,
}, info) => {
  const input = resolve("../examples/geometry.deziro.json");
  const report = JSON.parse(readFileSync(input, "utf8"));
  const html = info.outputPath("short.html");
  const pdf = info.outputPath("full.pdf");
  const png = info.outputPath("short.png");
  expect(run("validate", input).trim()).toBe("");
  const complete = JSON.parse(run("export", input, pdf, "--preflight"));
  const short = JSON.parse(
    run(
      "export",
      input,
      png,
      "--preflight",
      "--route",
      "short",
      "--scale",
      "2",
    ),
  );
  expect(complete.pages).toBe(5);
  expect(complete.warnings ?? []).toEqual([]);
  expect([short.pages, short.width, short.height]).toEqual([3, 2560, 1440]);
  expect(short.files).toHaveLength(3);
  expect([pdf, png].some((file) => existsSync(file))).toBe(false);
  run("export", input, html, "--route", "short");
  const publicHTML = readFileSync(html, "utf8");
  for (const { note } of report.slides) expect(publicHTML).not.toContain(note);
  // A second invocation must not replace a speaker's chosen cut.
  expect(
    spawnSync(cli, ["export", input, html], { windowsHide: true }).status,
  ).not.toBe(0);
  expect(readFileSync(html, "utf8") === publicHTML).toBe(true);
  const errors: string[] = [];
  context.on("weberror", (err) => errors.push(err.error().message));
  context.on("request", (request) => {
    if (/^https?:/.test(request.url())) errors.push(request.url());
  });
  await page.goto(pathToFileURL(html).href);
  const frame = page.locator("#screen .frame");
  await expect(frame.locator("[data-id=title]")).toBeVisible();
  expect(
    await page.evaluate(() =>
      JSON.parse(
        document.getElementById("deziro-data")!.textContent!,
      ).plan.stops.map((s: { slideId: string }) => s.slideId),
    ),
  ).toEqual(["start", "density", "threshold"]);
  await page.keyboard.press("ArrowRight");
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await page.keyboard.press("ArrowRight");
  await expect(frame.locator("[data-id=figureCaption]")).toContainText(
    "线段数与最大误差的关系",
  );
  await expect(frame.locator("[data-id=tableCaption]")).toContainText(
    "半径 200 px 时的计算值",
  );
  for (const { id, values } of report.datasets[0].rows) {
    const actual = 200 * (1 - Math.cos(Math.PI / (2 * values.count)));
    expect(values.gap).toBe(actual.toFixed(2));
    const item = "[data-item=" + id + "]";
    await expect(frame.locator("[data-id=values] " + item + " td")).toHaveText([
      String(values.count),
      values.gap,
    ]);
    await expect(
      frame.locator("[data-id=trend] " + item + " title"),
    ).toContainText(String(Number(values.gap)));
  }
  await page.keyboard.press("ArrowLeft");
  await expect(frame).toHaveAttribute("data-step-index", "1");
  expect(errors).toEqual([]);
});

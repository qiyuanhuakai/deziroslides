import { test, expect } from "@playwright/test";
import { execFileSync, spawnSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { Deck, type Snapshot } from "./reference/plan";

type Case = {
  id: string;
  document: unknown;
  error?: string;
  failure?: { code: string };
  states: Snapshot[];
  expect: { durationMs: number }[];
};

test("every conformance project survives export, forward playback, seek and reverse", async ({
  page,
  context,
}, info) => {
  // Include cold Go compilation and one desktop CLI process per project.
  test.setTimeout(150000);
  const cli =
    process.env.SLIDES_BIN ??
    resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
  const cases: Case[] = JSON.parse(
    execFileSync("go", ["run", "../cmd/conformance"], {
      input: readFileSync("../schema/conformance-tests/steps.json"),
      encoding: "utf8",
    }),
  );
  expect(cases.length).toBeGreaterThan(0);
  const external: string[] = [],
    errors: string[] = [];
  context.on("request", (r) => {
    if (/^https?:/.test(r.url())) external.push(r.url());
  });
  context.on("weberror", (e) => errors.push(e.error().message));
  await page.clock.install();
  const frame = page.locator("#screen .frame");
  for (const [index, c] of cases.entries()) {
    await test.step(c.id, async () => {
      const project = info.outputPath(index + ".deziro.json"),
        html = info.outputPath(index + ".html");
      writeFileSync(project, JSON.stringify(c.document));
      const run = spawnSync(cli, ["export", project, html], {
        encoding: "utf8",
        windowsHide: true,
        timeout: 20000,
      });
      if (run.error) throw run.error;
      if (c.error) {
        expect(c.failure?.code).toBe(c.error);
        expect(run.status).toBe(1);
        return;
      }
      expect(run.status, run.stderr).toBe(0);
      await page.goto(pathToFileURL(html).href);
      await frame.waitFor();
      // Use the compact plan that actually shipped in the offline file.
      const plan = await page
        .locator("#deziro-data")
        .evaluate((el) => JSON.parse(el.textContent!).plan);
      expect(JSON.parse(JSON.stringify(new Deck(plan).states))).toEqual(
        c.states,
      );
      const check = async (step: number) => {
        const ids = Object.values(c.states[step].S.elements)
          .filter((e) => e.type !== "group")
          .map((e) => e.id)
          .sort();
        const actual = await frame.evaluate((el) => ({
          step: Number(el.getAttribute("data-step-index")),
          ids: [...el.querySelectorAll<HTMLElement>("[data-id]")]
            .map((node) => node.dataset.id)
            .sort(),
        }));
        expect(actual).toEqual({ step, ids });
      };
      await check(0);
      for (const [i, step] of c.expect.entries()) {
        await page.keyboard.press("ArrowRight");
        await page.clock.fastForward(step.durationMs + 100);
        await check(i + 1);
      }
      await page.keyboard.press("0");
      await page.keyboard.press("Enter");
      await check(0);
      for (let i = 1; i <= c.expect.length; i++) {
        for (const key of String(i)) await page.keyboard.press(key);
        await page.keyboard.press("Enter");
        await check(i);
        await page.keyboard.press("ArrowLeft");
        await page.clock.fastForward(c.expect[i - 1].durationMs + 100);
        await check(i - 1);
      }
    });
  }
  expect(errors).toEqual([]);
  expect(external).toEqual([]);
});

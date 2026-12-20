import { test, expect } from "@playwright/test";
import { writeFileSync, readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { execFileSync } from "node:child_process";
import { datasetFrom, parseCells } from "../engine/data";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
test("offline content, stable chart keys, shared data, sanitized SVG and code highlights", async ({
  page,
  context,
}, info) => {
  const svg = Buffer.from(
    '<svg xmlns="http://www.w3.org/2000/svg" width="160" height="120"><script>bad()</script><g><path d="M0 0H80V80Z" fill="teal"/></g><image href="https://example.org/x.png"/></svg>',
  );
  const dataset = datasetFrom(
    parseCells('Item,Value,Other\r\n"North, west",12,2\nB,-9,1\nC,4,5'),
    "source",
  );
  const el = (
    id: string,
    type: string,
    x: number,
    y: number,
    w: number,
    h: number,
    extra = {},
  ) => ({ id, type, x, y, w, h, ...extra });
  const media = [
    el("exact", "text", 640, 602, 228, 48, {
      content: "Readability is essential",
      style: { fontSize: 40 },
    }),
    el("fitted", "text", 920, 602, 228, 48, {
      content: "Readability is essential",
      autoFit: true,
      style: { fontSize: 40 },
    }),
    el("math", "equation", 32, 22, 450, 110, {
      source: "x^{2} + y^{2} = r^{2}",
    }),
    el("list", "markdown", 520, 22, 440, 142, {
      source: "**Input**\n\n- Red\n- Blue",
    }),
    el("logo", "svg", 1040, 18, 180, 140, {
      assetId: "vector",
      alt: "triangle",
    }),
    el("sheet", "table", 40, 200, 570, 260, {
      datasetId: "source",
      data: {
        threeLine: true,
        merges: [{ row: 1, column: 1, rows: 1, cols: 2 }],
      },
    }),
    el("code", "code", 41, 488, 526, 189, {
      language: "python",
      source: "print(1)\nprint(2)",
      codeLines: "1",
    }),
    el("plots", "chart", 620, 200, 600, 365, {
      datasetId: "source",
      data: {
        x: "c1",
        series: ["c2"],
        chartType: "bar",
        colors: { r3: "#ff6000" },
      },
    }),
  ];
  const doc = {
    schemaVersion: "2.0.0",
    meta: { viewport: { width: 1280, height: 720 } },
    sections: [{ id: "section", slideIds: ["s"] }],
    slides: [{ id: "s", sceneId: "demo", note: "NO_PAGE_NOTES_4726" }],
    scenes: [
      {
        id: "demo",
        base: { elements: media },
        steps: [
          {
            id: "change",
            note: "NO_STEP_NOTES_4726",
            ops: [
              {
                op_id: "1",
                action: "update",
                targetId: "code",
                set: { codeLines: "2" },
              },
              {
                op_id: "2",
                action: "update",
                targetId: "plots",
                set: { data: { chartType: "line", x: "c1", series: ["c2"] } },
              },
            ],
          },
        ],
      },
    ],
    datasets: [dataset],
    assets: [
      {
        id: "vector",
        mediaType: "image/svg+xml",
        digest: createHash("sha256").update(svg).digest("hex"),
        data: svg.toString("base64"),
        filename: "logo.svg",
      },
    ],
  };
  const src = info.outputPath("content.deziro.json"),
    html = info.outputPath("content.html");
  writeFileSync(src, JSON.stringify(doc));
  execFileSync(cli, ["export", src, html], { windowsHide: true });
  const output = readFileSync(html, "utf8");
  expect(output).not.toContain("NOTES_4726");
  expect(output).not.toContain(svg.toString("base64"));
  const errors: string[] = [];
  context.on("weberror", (e) => errors.push(e.error().message));
  context.on("request", (r) => {
    if (/^https?:/.test(r.url())) errors.push(r.url());
  });
  await page.goto(pathToFileURL(html).href);
  await expect(page.locator(".katex")).toHaveCount(1);
  await page.evaluate(() => document.fonts.ready);
  await expect(page.locator("[data-id=exact]")).toHaveCSS("font-size", "40px");
  const fitted = await page.locator("[data-id=fitted]").evaluate((e) => ({
    size: parseFloat(getComputedStyle(e).fontSize),
    height: e.firstElementChild!.scrollHeight,
    width: e.firstElementChild!.scrollWidth,
  }));
  expect(fitted.size).toBeLessThan(40);
  expect(fitted.height).toBeLessThanOrEqual(49);
  expect(fitted.width).toBeLessThanOrEqual(229);
  await expect(page.locator(".face li")).toHaveCount(2);
  await expect(page.locator(".three-line td[colspan='2']")).toHaveText("12");
  await expect(page.locator(".three-line td").first()).toHaveText(
    "North, west",
  );
  await expect(
    page.locator("[data-kind=chart] [data-item=r3] rect"),
  ).toHaveAttribute("fill", "#ff6000");
  await expect(page.locator(".emphasized")).toHaveAttribute("data-line", "1");
  await expect(page.locator(".photo img")).toHaveJSProperty(
    "naturalWidth",
    160,
  );
  await page.keyboard.press("1");
  await page.keyboard.press("Enter");
  await expect(page.locator(".emphasized")).toHaveAttribute("data-line", "2");
  await expect(page.locator("[data-kind=chart] circle")).toHaveCount(3);
  await page.keyboard.press("ArrowLeft");
  await expect(page.locator(".emphasized")).toHaveAttribute("data-line", "1");
  expect(errors).toEqual([]);
});

// The fixture is a 48 x 32 solid blue fade, generated entirely from a
// colour source. No user media or network resources are required.
test("embedded movie keeps its poster offline and follows the speaker's controls", async ({
  page,
  context,
  browserName,
}, info) => {
  const clip = readFileSync("tests/fixtures/fade.mp4"),
    poster = Buffer.from(
      '<svg xmlns="http://www.w3.org/2000/svg" width="48" height="32"><rect width="48" height="32" fill="navy"/></svg>',
    );
  const asset = (id: string, mediaType: string, b: Buffer) => ({
    id,
    mediaType,
    digest: createHash("sha256").update(b).digest("hex"),
    data: b.toString("base64"),
  });
  const doc = {
    schemaVersion: "2.0.0",
    meta: { viewport: { width: 1280, height: 720 } },
    sections: [{ id: "all", slideIds: ["a", "b"] }],
    slides: [
      { id: "a", sceneId: "x" },
      { id: "b", sceneId: "y" },
    ],
    scenes: [
      {
        id: "x",
        base: {
          elements: [
            {
              id: "box",
              type: "image",
              x: 160,
              y: 120,
              w: 540,
              h: 360,
              assetId: "poster",
              data: { videoAssetId: "clip" },
            },
          ],
        },
        steps: [],
      },
      { id: "y", base: { elements: [] }, steps: [] },
    ],
    assets: [
      asset("poster", "image/svg+xml", poster),
      asset("clip", "video/mp4", clip),
    ],
  };
  const src = info.outputPath("movie.deziro.json"),
    html = info.outputPath("movie.html");
  writeFileSync(src, JSON.stringify(doc));
  execFileSync(cli, ["export", src, html], { windowsHide: true });
  const output = readFileSync(html, "utf8");
  expect(output.split(clip.toString("base64")).length).toEqual(2);
  const errors: string[] = [];
  context.on("weberror", (e) => errors.push(e.error().message));
  context.on("request", (r) => {
    if (/^https?:/.test(r.url())) errors.push(r.url());
  });
  await page.goto(pathToFileURL(html).href);
  await expect(page.locator("video")).toHaveCount(0);
  const popup = page.waitForEvent("popup");
  await page.keyboard.press("s");
  const speaker = await popup;
  await expect(speaker.locator("#main .photo[data-movie]")).toBeVisible();
  await page.locator(".photo[data-movie]").click();
  const movie = page.locator("video"),
    other = speaker.locator("#main video");
  await expect(movie).toHaveCount(1);
  await expect(other).toHaveCount(1);
  const capable = await movie.evaluate(
    (v: HTMLVideoElement) => !!v.canPlayType('video/mp4;codecs="avc1.42E01E"'),
  );
  if (capable) {
    await expect
      .poll(() => movie.evaluate((v: HTMLVideoElement) => v.currentTime))
      .toBeGreaterThan(0.15);
    await speaker.keyboard.press("v");
    await expect(movie).toHaveJSProperty("paused", true);
    await expect(other).toHaveJSProperty("paused", true);
    await expect
      .poll(async () =>
        Math.abs(
          Number(await movie.evaluate((v: HTMLVideoElement) => v.currentTime)) -
            Number(
              await other.evaluate((v: HTMLVideoElement) => v.currentTime),
            ),
        ),
      )
      .toBeLessThan(0.1);
    await speaker.keyboard.press("Shift+v");
    await expect(movie).toHaveJSProperty("paused", false);
  } else {
    info.annotations.push({
      type: "fallback",
      description: browserName + " lacks H.264",
    });
    await expect(movie).toBeHidden();
    await expect(page.locator(".photo img")).toBeVisible();
  }
  await page.keyboard.press("ArrowRight");
  await expect(movie).toHaveCount(0);
  await expect(other).toHaveCount(0);
  await speaker.close();
  expect(errors).toEqual([]);
});

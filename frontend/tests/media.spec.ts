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
      style: { flipX: true },
    }),
    el("sheet", "table", 40, 200, 570, 260, {
      datasetId: "source",
      data: {
        threeLine: true,
        heights: [20, 30, 25, 25],
        columnStyles: { c2: { precision: 1, unit: " kg" } },
        rowStyles: { r3: { precision: 0 } },
        cellStyles: {
          '["r3","c2"]': { percent: true, unit: "", precision: 2 },
        },
        merges: [{ row: 1, column: 1, rows: 1, cols: 2 }],
      },
    }),
    el("code", "code", 41, 488, 526, 189, {
      language: "python",
      style: {
        codeTheme: "dark",
        noWrap: false,
        bg: "#101c2e",
        color: "#e9eff8",
      },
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
  await expect(page.locator(".dzs-math math")).toHaveCount(1);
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
  await expect(page.locator(".three-line td[colspan='2']")).toHaveText(
    "12.0 kg",
  );
  await expect(
    page.locator(".three-line tr[data-item=r3] [data-column=c2]"),
  ).toHaveText("400.00%");
  await expect(page.locator(".three-line td").first()).toHaveText(
    "North, west",
  );
  await expect(
    page.locator("[data-kind=chart] [data-item=r3] rect"),
  ).toHaveAttribute("fill", "#ff6000");
  await expect(page.locator(".emphasized")).toHaveAttribute("data-line", "1");
  await expect(page.locator(".source-block code").first()).toHaveCSS(
    "white-space",
    "pre-wrap",
  );
  await expect(page.locator(".source-block .hljs-number").first()).toHaveCSS(
    "color",
    "rgb(255, 188, 125)",
  );
  await expect(page.locator(".photo")).toHaveCSS("scale", "-1 1");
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
  // An inert ISO BMFF padding box exercises the large-clip path without
  // checking in a large binary or changing the decoder sample.
  const padding = Buffer.alloc(288 * 1024);
  padding.writeUInt32BE(padding.length);
  padding.write("free", 4);
  await context.addInitScript(() => {
    const created = new Set<string>();
    const make = URL.createObjectURL.bind(URL),
      revoke = URL.revokeObjectURL.bind(URL);
    URL.createObjectURL = (v) => {
      const url = make(v);
      if (v instanceof Blob && v.type === "video/mp4") created.add(url);
      return url;
    };
    URL.revokeObjectURL = (url) => {
      if (created.delete(url))
        document.documentElement.dataset.releasedClip = "true";
      revoke(url);
    };
  });
  const clip = Buffer.concat([
      readFileSync("tests/fixtures/fade.mp4"),
      padding,
    ]),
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
              data: {
                videoAssetId: "clip",
                playback: {
                  startMs: 480,
                  endMs: 3100,
                  loop: true,
                  volume: 0.25,
                },
              },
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
  await expect(movie).toHaveJSProperty("volume", 0.25);
  await expect(other).toHaveJSProperty("muted", true);
  // The fixture is AVC High profile, level 1.0. Capability reporting is
  // only a hint; verify real decoded frames in both windows as well.
  const capable = await movie.evaluate(
    (v: HTMLVideoElement) => !!v.canPlayType('video/mp4;codecs="avc1.64000A"'),
  );
  if (capable) {
    const decoder = (v: HTMLVideoElement) => ({
      decoded: v.readyState >= HTMLMediaElement.HAVE_CURRENT_DATA,
      readyState: v.readyState,
      seeking: v.seeking,
      error: v.error?.message ?? null,
      size: [v.videoWidth, v.videoHeight],
    });
    const ready = expect.objectContaining({
      decoded: true,
      error: null,
      size: [48, 32],
    });
    await expect
      .poll(
        () => Promise.all([movie.evaluate(decoder), other.evaluate(decoder)]),
        {
          timeout: 15000,
          message:
            "Decode the selected clip in both windows before checking trim and sync",
        },
      )
      .toEqual([ready, ready]);
    await expect
      .poll(() => movie.evaluate((v: HTMLVideoElement) => v.currentTime))
      .toBeGreaterThan(0.475);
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
  for (const view of [page, speaker])
    await expect(view.locator("html")).toHaveAttribute(
      "data-released-clip",
      "true",
    );
  await speaker.close();
  expect(errors).toEqual([]);
});

test("custom shapes, a free elbow and math annotations remain live offline", async ({
  page,
}, info) => {
  const doc = {
    schemaVersion: "2.0.0",
    meta: { viewport: { width: 960, height: 540 } },
    sections: [{ id: "section", slideIds: ["s"] }],
    slides: [{ id: "s", sceneId: "scene" }],
    scenes: [
      {
        id: "scene",
        base: {
          elements: [
            {
              id: "star",
              type: "shape",
              shape: "star",
              x: 80,
              y: 150,
              w: 220,
              h: 210,
              text: "A",
              appearance: { geometry: { adjust: 0.56 } },
              style: { border: "#2244ff", bg: "#ddeeff", borderDash: 6 },
            },
            {
              id: "b",
              type: "shape",
              shape: "storage",
              x: 630,
              y: 130,
              w: 190,
              h: 230,
              text: "B",
              appearance: { geometry: {} },
            },
            {
              id: "elbow",
              type: "edge",
              from: "star",
              to: "",
              anchor: {
                from: { port: 1, u: 1, v: 0.5 },
                to: { x: 565, y: 348 },
                arrowStart: true,
                router: "elbow",
              },
            },
            {
              id: "math",
              type: "equation",
              x: 30,
              y: 10,
              w: 730,
              h: 104,
              source: "\\frac{a}{b}=c",
              data: { number: "3a" },
            },
          ],
        },
        steps: [],
      },
    ],
  };
  const src = info.outputPath("paths.deziro.json"),
    html = info.outputPath("paths.html");
  writeFileSync(src, JSON.stringify(doc));
  execFileSync(cli, ["export", src, html], { windowsHide: true });
  await page.goto(pathToFileURL(html).href);
  await expect(page.locator(".shape-outline")).toHaveCount(2);
  const star = page.locator("[data-id=star] .shape-outline path");
  await expect(star).toBeVisible();
  await expect(star).toHaveAttribute("stroke-dasharray", "6");
  expect((await star.getAttribute("d"))?.split("L").length).toBe(10);
  expect(
    await page.locator("[data-id=b] .shape-outline path").getAttribute("d"),
  ).toContain("C");
  await expect(page.locator("[data-id=elbow] path")).toHaveCount(3);
  expect(
    (
      await page.locator("[data-id=elbow] path").first().getAttribute("d")
    )?.split("L").length,
  ).toBe(4);
  await expect(page.locator(".equation-number")).toHaveText("(3a)");
  await expect(page.locator(".dzs-math math")).toHaveCount(1);
});

test("Typst math, mixed inline math, retained source and invalid input offline", async ({
  page,
  context,
}, info) => {
  const elements = [
    {
      id: "sum",
      type: "equation",
      x: 64,
      y: 36,
      w: 810,
      h: 128,
      source: "sum_(i=1)^n i = (n(n+1))/2",
      data: { syntax: "typst", number: "7" },
    },
    {
      id: "text",
      type: "text",
      x: 64,
      y: 181,
      w: 810,
      h: 95,
      content: "结果 $typst: a / b$ 和 $x^2$。",
    },
    {
      id: "bad",
      type: "text",
      x: 64,
      y: 280,
      w: 810,
      h: 90,
      content: 'keep $typst: #read("file")$ and $typst: sqrt($',
    },
    {
      id: "boxdefault",
      type: "text",
      x: 40,
      y: 370,
      w: 390,
      h: 90,
      style: { mathSyntax: "typst" },
      content: "$a / b$ plus $latex: a / b$",
    },
    {
      id: "tex",
      type: "equation",
      x: 64,
      y: 390,
      w: 810,
      h: 95,
      source: "a / b",
    },
  ];
  const doc = {
    schemaVersion: "2.0.0",
    meta: { viewport: { width: 960, height: 540 } },
    sections: [{ id: "section", slideIds: ["s"] }],
    slides: [{ id: "s", sceneId: "scene" }],
    scenes: [{ id: "scene", base: { elements }, steps: [] }],
  };
  const src = info.outputPath("ty.deziro.json"),
    packed = info.outputPath("ty.dzs"),
    html = info.outputPath("ty.html"),
    back = info.outputPath("back.deziro.json");
  writeFileSync(src, JSON.stringify(doc));
  for (const [op, from, to] of [
    ["convert", src, packed],
    ["convert", packed, back],
    ["export", packed, html],
  ])
    execFileSync(cli, [op, from, to], { windowsHide: true });
  const out = JSON.parse(readFileSync(back, "utf8")).scenes[0].base.elements;
  expect(out[0].data.syntax).toBe("typst");
  expect(out[0].source).toBe(elements[0].source);
  expect(out[1].content).toBe(elements[1].content);
  await context.setOffline(true);
  const problems: string[] = [];
  page.on("pageerror", (err) => problems.push(err.message));
  await page.goto(pathToFileURL(html).href);
  await expect(page.locator("[data-id=sum] mfrac")).toHaveCount(1);
  const fonts = await page.evaluate(async () => {
    const loaded = await document.fonts.load('28px "STIX Two Math"', "∑");
    return loaded.map((f) => f.status);
  });
  expect(fonts).toContain("loaded");
  await expect(page.locator(".equation-number")).toHaveText("(7)");
  await expect(page.locator("[data-id=text] .dzs-math math")).toHaveCount(2);
  await expect(page.locator("[data-id=text] mfrac")).toHaveCount(1);
  await expect(page.locator("[data-id=boxdefault] mfrac")).toHaveCount(1);
  await expect(page.locator("[data-id=tex] mfrac")).toHaveCount(0);
  await expect(page.locator("[data-id=bad]")).toContainText("#read");
  await expect(page.locator("[data-id=bad]")).toContainText("sqrt(");
  expect(problems).toEqual([]);
});

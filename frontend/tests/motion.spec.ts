import { test, expect, type TestInfo, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
async function open(page: Page, info: TestInfo, durationMs: number) {
  const doc = JSON.parse(readFileSync("../examples/route.deziro.json", "utf8"));
  const scene = doc.scenes[0];
  scene.base.elements[1].appearance = {
    gradient: "#8aeefd",
    shadow: 12,
    radius: 28,
  };
  scene.steps = [
    {
      id: "in",
      ops: [],
      motion: [
        {
          id: "enter",
          version: 1,
          kind: "float",
          durationMs: 640,
          targets: ["title"],
        },
      ],
    },
    {
      id: "fx",
      ops: [],
      motion: [
        {
          id: "spark",
          version: 1,
          kind: "particles",
          targets: ["orb"],
          path: [
            { x: 30, y: 491 },
            { x: 510, y: 205 },
            { x: 910, y: 620 },
          ],
          color: "#0CEABB",
          durationMs,
          seed: 25,
          count: 160,
          trail: 0.03,
        },
        {
          id: "box",
          version: 1,
          kind: "surround",
          targets: ["orb"],
          durationMs,
          trigger: "with",
        },
      ],
    },
  ];
  const file = info.outputPath("motion.deziro.json"),
    html = info.outputPath("motion.html");
  writeFileSync(file, JSON.stringify(doc));
  execFileSync(cli, ["export", file, html], { windowsHide: true });
  await page.goto(pathToFileURL(html).href);
  const screen = page.locator("#screen .frame");
  await expect(screen).toHaveAttribute("data-step-index", "0");
  return screen;
}
test("native and editable motion leaves no decorations after a stop and survives reversing", async ({
  page,
}, info) => {
  // A cold graphics context can delay the keypress response longer than
  // the entire 650 ms effect. Sample it before advancing to the stop.
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  const screen = await open(page, info, 650),
    title = screen.locator(".atom[data-id=title]"),
    orb = screen.locator(".atom[data-id=orb]");
  await expect(title).toBeHidden();
  await expect(orb).toHaveCSS("background-image", /linear-gradient/);
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(700);
  await expect(screen).toHaveAttribute("data-position-ms", "640");
  await expect(title).toBeVisible();
  const start = await title.boundingBox();
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(320);
  await expect(screen).toHaveAttribute("data-playback", "playing");
  await expect(screen.locator(".motion-outline")).toBeVisible();
  await page.clock.runFor(380);
  await expect(screen).toHaveAttribute("data-position-ms", "650");
  await expect(screen.locator(".motion-outline")).toHaveCount(0);
  await expect(screen.locator(".motion-effects:visible")).toHaveCount(0);
  expect(await title.boundingBox()).toEqual(start);
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(700);
  await expect(screen).toHaveAttribute("data-step-index", "1");
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(700);
  await expect(screen).toHaveAttribute("data-step-index", "0");
  await expect(title).toBeHidden();
});
test("renderer fallback keeps the clock, live geometry and hit targets, including restoration", async ({
  page,
}, info) => {
  const screen = await open(page, info, 24000),
    stage = screen.locator(".stage").first();
  await page.keyboard.press("ArrowRight");
  await expect(screen).toHaveAttribute("data-position-ms", "640");
  await page.keyboard.press("ArrowRight");
  await expect(stage).toHaveAttribute("data-backend", /^(WebGL2|Canvas)$/);
  const hardware = await stage.getAttribute("data-backend");
  const time = async () =>
    Number(await screen.getAttribute("data-position-ms"));
  await expect.poll(time).toBeGreaterThan(100);
  const start = await time();
  const visible = screen.locator(".motion-effects:visible");
  await expect(visible).toHaveCSS("pointer-events", "none");
  if (hardware === "WebGL2") {
    const ext = await visible.evaluate((el) => {
      const gl = (el as HTMLCanvasElement).getContext("webgl2")!;
      const ext = gl.getExtension("WEBGL_lose_context");
      if (!ext) return false;
      (window as any).lossTest = ext;
      ext.loseContext();
      return true;
    });
    if (ext) {
      await expect(stage).toHaveAttribute("data-backend", "Canvas");
      await expect(stage).toHaveAttribute("data-fallback", "GL_LOST");
      await page.evaluate(() => (window as any).lossTest.restoreContext());
      await expect(stage).toHaveAttribute("data-backend", "WebGL2");
    }
  } else await expect(stage).toHaveAttribute("data-fallback", "GL_UNAVAILABLE");
  await page.mouse.move(630, 718);
  await page.locator("[data-playback-command=more]").click();
  await page.locator(".playback-menu [data-op=menuDisplay]").click();
  await page.locator(".playback-menu [data-op=wheelSettings]").click();
  const mode = page.locator("[data-setting=backend]");
  await mode.click({ button: "right" });
  await page
    .locator('.wheel-settings .dz-picker [data-op="compatGPU"]')
    .click();
  await expect(stage).toHaveAttribute("data-backend", "Canvas");
  expect(
    await visible.evaluate((el) => {
      const c = el as HTMLCanvasElement;
      return c
        .getContext("2d")!
        .getImageData(0, 0, c.width, c.height)
        .data.some((a) => a > 0);
    }),
  ).toBe(true);
  await mode.click();
  await page.locator('.wheel-settings .dz-picker [data-op="forceGPU"]').click();
  await expect(stage).toHaveAttribute("data-backend", hardware!);
  expect(await time()).toBeGreaterThanOrEqual(start);
  await expect(screen).toHaveAttribute("data-step-index", "2");
  await expect(screen.locator(".atom[data-id=orb]")).toBeVisible();
});

test("native table cells return unchanged after bars, radial and signed summary", async ({
  page,
}, info) => {
  const doc = JSON.parse(readFileSync("../examples/route.deziro.json", "utf8"));
  const scene = doc.scenes[0];
  doc.datasets = [
    {
      id: "stats",
      title: "Change",
      columns: [
        { id: "key", title: "Name" },
        { id: "v", title: "Delta" },
        { id: "year", title: "Year" },
      ],
      rows: [
        { id: "s", values: { key: "South", v: "-1.25", year: "2024" } },
        { id: "n", values: { key: "North", v: "3.50", year: "2025" } },
      ],
    },
  ];
  scene.base.elements.push({
    id: "signed",
    type: "table",
    x: 180,
    y: 230,
    w: 900,
    h: 375,
    datasetId: "stats",
    data: { x: "key", series: ["v"] },
  });
  const forms = ["table", "cards", "bars", "radial", "summary", "table"];
  scene.steps = forms.slice(1).map((form, i) => ({
    id: "frame" + i,
    ops: [],
    motion: [
      {
        id: "form" + i,
        version: 1,
        kind: "dataMorph",
        targets: ["signed"],
        fromForm: forms[i],
        form,
        durationMs: 380,
        columnId: "v",
        unit: "%",
      },
    ],
  }));
  const file = info.outputPath("forms.deziro.json"),
    html = info.outputPath("forms.html");
  writeFileSync(file, JSON.stringify(doc));
  execFileSync(cli, ["export", file, html], { windowsHide: true });
  await page.goto(pathToFileURL(html).href);
  const screen = page.locator("#screen .frame"),
    item = screen.locator(".atom[data-id=signed]"),
    native = item.locator(".data-table"),
    chart = item.locator(".motion-chart");
  await expect(native).toBeVisible();
  const content = await native.textContent();
  expect(content).toContain("2024");
  for (const [id, key] of [
    [1, "ArrowRight"],
    [2, "ArrowRight"],
    [3, "ArrowRight"],
    [4, "ArrowRight"],
    [5, "ArrowRight"],
    [4, "ArrowLeft"],
    [3, "ArrowLeft"],
    [2, "ArrowLeft"],
    [1, "ArrowLeft"],
    [0, "ArrowLeft"],
  ] as const) {
    await page.keyboard.press(key);
    await expect(screen).toHaveAttribute("data-step-index", String(id));
    if (id) await expect(screen).toHaveAttribute("data-position-ms", "380");
    if (id === 5 || id === 0) {
      await expect(chart).toHaveCount(0);
      await expect(native).toBeVisible();
      expect(await native.textContent()).toEqual(content);
      await expect(
        native.locator("[data-item=s] [data-column=v]"),
      ).not.toHaveCSS("color", "rgba(0, 0, 0, 0)");
    } else {
      await expect(native).toBeHidden();
      await expect(chart.locator("text[data-key=s]")).toHaveText("South");
      await expect(chart.locator("text[data-value=n]")).toHaveText("3.50%");
      await expect(chart.locator("text[data-value=s]")).toHaveText("-1.25%");
    }
  }
});

test("effects survive platforms with no graphics contexts", async ({
  page,
}, info) => {
  const screen = await open(page, info, 12000);
  await page.keyboard.press("ArrowRight");
  await expect(screen).toHaveAttribute("data-position-ms", "640");
  await page.evaluate(() => {
    HTMLCanvasElement.prototype.getContext = () => null;
  });
  await page.keyboard.press("ArrowRight");
  const stage = screen.locator(".stage").first();
  await expect(stage).toHaveAttribute("data-fallback", "CANVAS_UNAVAILABLE");
  await expect(stage).toHaveAttribute("data-backend", "SVG");
  await expect(stage.locator("svg.motion-effects line").first()).toBeAttached();
  await expect(screen).toHaveAttribute("data-step-index", "2");
});

test("entry selection survives DZS conversion, offline export, exit and reverse", async ({
  page,
}, info) => {
  const doc = JSON.parse(readFileSync("../examples/route.deziro.json", "utf8"));
  doc.scenes[0].steps = [
    {
      id: "arrive",
      autoMotion: true,
      ops: [],
      motion: [
        {
          version: 1,
          id: "intro",
          kind: "fade",
          durationMs: 600,
          staggerMs: 120,
          targets: ["title", "orb"],
          "x-entryVisible": ["title"],
        },
      ],
    },
    {
      id: "exit",
      autoMotion: true,
      ops: [],
      motion: [
        {
          version: 1,
          id: "leave",
          kind: "fadeOut",
          durationMs: 300,
          targets: ["title"],
        },
      ],
    },
  ];
  const src = info.outputPath("entry.deziro.json"),
    packed = info.outputPath("entry.dzs"),
    html = info.outputPath("entry.html");
  writeFileSync(src, JSON.stringify(doc));
  execFileSync(cli, ["convert", src, packed], { windowsHide: true });
  execFileSync(cli, ["export", packed, html], { windowsHide: true });
  await page.context().setOffline(true);
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(pathToFileURL(html).href);
  const screen = page.locator("#screen .frame"),
    title = screen.locator(".atom[data-id=title]"),
    orb = screen.locator(".atom[data-id=orb]");
  await expect(screen).toHaveAttribute("data-step-index", "0");
  await expect(title).toBeVisible();
  await expect(orb).toBeHidden();
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(75);
  await expect(title).toBeVisible();
  await expect(orb).toBeHidden();
  await page.clock.runFor(600);
  await expect(orb).toBeVisible();
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(405);
  await expect(title).toBeHidden();
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(405);
  await expect(title).toBeVisible();
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(690);
  await expect(screen).toHaveAttribute("data-step-index", "0");
  await expect(orb).toBeHidden();
  await expect(title).toBeVisible();
});

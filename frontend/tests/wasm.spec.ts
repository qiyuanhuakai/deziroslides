import { expect, test, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync, writeFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";

const cli =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");
const standalone = pathToFileURL(
  resolve("../build/player/DeziroSlides.html"),
).href;
const particle = resolve("../internal/engine/testdata/particle.deziro.json");
const ready = (page: Page) =>
  expect(page.locator("html")).toHaveAttribute("data-player", "go-wasm");
function guard(page: Page) {
  const errors: string[] = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.context().on("request", (r) => {
    if (/^https?:/.test(r.url())) errors.push(r.url());
  });
  return errors;
}
async function click(page: Page, cmd: string) {
  await page
    .locator("[data-cmd=" + cmd + "]")
    .first()
    .evaluate((el: HTMLElement) => el.click());
}
test("standalone WASM player recovers from a malformed file and shares a local DZS with the speaker", async ({
  page,
  context,
}) => {
  const errors = guard(page);
  await page.goto(standalone);
  const picker = page.locator(".local-open input");
  await picker.setInputFiles({
    name: "broken.dzs",
    mimeType: "application/zip",
    buffer: Buffer.from("PK?"),
  });
  await expect(page.locator(".local-open output")).not.toHaveText("");
  await expect(page.locator(".local-open button")).toBeEnabled();
  await picker.setInputFiles("../examples/dzs/explore.dzs");
  await ready(page);
  const frame = page.locator("#screen .frame").first();
  await expect(frame).toHaveAttribute("data-step-index", "0");
  const child = context.waitForEvent("page");
  await click(page, "presenter");
  const peer = await child;
  peer.on("pageerror", (e) => errors.push(e.message));
  await ready(peer);
  const mirror = peer.locator("#main .frame").first();
  await expect(mirror).toHaveAttribute("data-step-index", "0");
  await page.keyboard.press("ArrowRight");
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await expect(mirror).toHaveAttribute("data-step-index", "1");
  await peer.keyboard.press("ArrowLeft");
  await expect(frame).toHaveAttribute("data-step-index", "0");
  await expect(mirror).toHaveAttribute("data-step-index", "0");
  await peer.close();
  expect(errors).toEqual([]);
});

test.describe("local document drop", () => {
  test.use({ locale: "zh-CN" });
  test("reads the archive bytes offline and localizes the picker", async ({
    page,
  }) => {
    const errors = guard(page);
    await page.goto(standalone);
    await expect(page.locator(".local-open button")).toHaveText(
      /[\u4e00-\u9fff]/,
    );
    await page.evaluate((data) => {
      const transfer = new DataTransfer();
      transfer.items.add(
        new File(
          [Uint8Array.from(atob(data), (c) => c.charCodeAt(0))],
          "minimal.dzss",
        ),
      );
      window.dispatchEvent(
        new DragEvent("drop", { dataTransfer: transfer, cancelable: true }),
      );
    }, readFileSync("../examples/dzs/minimal.dzss").toString("base64"));
    await ready(page);
    await expect(page.locator("#screen .frame").first()).toBeVisible();
    await expect(page.locator("html")).toHaveAttribute("lang", "zh");
    expect(errors).toEqual([]);
  });
});

for (const value of ["2000", "1000"]) {
  test(
    "exported HTML preserves the full earlier trajectory after an input of " +
      value,
    async ({ page }, info) => {
      const file = info.outputPath("particle.html");
      execFileSync(cli, ["export", particle, file, "--language", "en"], {
        windowsHide: true,
      });
      expect(readFileSync(file, "utf8").includes("private-replay-note")).toBe(
        false,
      );
      const errors = guard(page);
      await page.clock.install({ time: new Date("2026-05-01T09:00:00Z") });
      await page.clock.pauseAt(new Date("2026-05-01T09:00:01Z"));
      await page.goto(pathToFileURL(file).href);
      await ready(page);
      await click(page, "startWindowed");
      await page.clock.runFor(96);
      const frame = page.locator("#screen .frame").first();
      const slider = page.locator('input[data-control="acceleration"]');
      const read = () =>
        frame.evaluate((node) => {
          const el = (id: string) =>
            node.querySelector<HTMLElement>('[data-id="' + id + '"]')!;
          return {
            mass: new DOMMatrixReadOnly(getComputedStyle(el("mass")).transform)
              .m41,
            meter: el("meter").textContent,
            trail: el("trail").querySelector("path")?.getAttribute("d"),
            plot: el("plot").querySelector("path")?.getAttribute("d"),
          };
        });
      async function play(key: string, ms: number, target: number) {
        await page.keyboard.press(key);
        await page.clock.runFor(ms);
        await page.keyboard.press("k");
        await page.clock.runFor(32);
        await expect(frame).toHaveAttribute("data-playback", "paused");
        expect(Number(await frame.getAttribute("data-position-ms"))).toBe(
          target,
        );
      }
      await play("ArrowRight", 400, 400);
      const before = await read();
      expect(before.mass).toBeCloseTo(80, 5);
      expect(before.meter).toContain("80.0 px");
      expect(before.plot).toBeTruthy();
      expect(before.trail).toBeTruthy();
      await play("k", 600, 1000);
      await slider.evaluate((el: HTMLInputElement, v) => {
        el.value = v;
        for (const name of ["input", "change"])
          el.dispatchEvent(new Event(name, { bubbles: true }));
      }, value);
      await page.clock.runFor(48);
      await expect(slider).toHaveValue(value);
      await play("k", 400, 1400);
      const later = await read();
      expect(later.mass).toBeCloseTo(value === "2000" ? 1060 : 980, 5);
      expect(later.trail).not.toEqual(before.trail);
      expect(later.plot).not.toEqual(before.plot);
      await play("ArrowLeft", 1000, 400);
      expect(await read()).toEqual(before);
      await expect(slider).toHaveValue("1000");
      expect(errors).toEqual([]);
    },
  );
}

test("a moving rich label keeps the same UTF-16 substring origin on forward and reverse seek", async ({
  page,
}, info) => {
  const file = info.outputPath("glyphs.html");
  execFileSync(
    cli,
    [
      "export",
      resolve("../internal/engine/testdata/glyphs.deziro.json"),
      file,
      "--language",
      "en",
    ],
    { windowsHide: true },
  );
  const errors = guard(page);
  await page.clock.install({ time: new Date("2026-05-01T09:00:00Z") });
  await page.clock.pauseAt(new Date("2026-05-01T09:00:01Z"));
  await page.goto(pathToFileURL(file).href);
  await ready(page);
  await click(page, "startWindowed");
  await page.clock.runFor(96);
  const frame = page.locator("#screen .frame").first();
  const source = await frame.evaluate(async (node) => {
    await document.fonts.ready;
    const label = node.querySelector<HTMLElement>('[data-id="label"]')!;
    const stage = label.closest(".stage")!.getBoundingClientRect();
    const range = document.createRange();
    range.setStart(label.querySelector(".face span")!.firstChild!, 2);
    range.setEnd(label.querySelector(".face b")!.firstChild!, 1);
    const r = range.getBoundingClientRect();
    return {
      letters: range.toString(),
      x: ((r.x + r.width / 2 - stage.x) * 1280) / stage.width,
      y: ((r.y + r.height / 2 - stage.y) * 720) / stage.height,
    };
  });
  expect(source.letters).toBe("ATG");
  expect(source.x).toBeLessThan(280);
  async function step(key: string) {
    await page.keyboard.press(key);
    await page.clock.runFor(400);
    await page.keyboard.press("k");
    await page.clock.runFor(32);
    await expect(frame).toHaveAttribute("data-position-ms", "400");
    const pose = await frame.evaluate((node) => {
      const at = (id: string) =>
        new DOMMatrixReadOnly(
          getComputedStyle(node.querySelector('[data-id="' + id + '"]')!)
            .transform,
        );
      return [at("label").m41, at("token").m41 + 50, at("token").m42 + 30];
    });
    expect(pose[0]).toBeCloseTo(200, 1);
    expect(pose[1]).toBeCloseTo((source.x + 700) / 2, 1);
    expect(pose[2]).toBeCloseTo((source.y + 450) / 2, 1);
    return pose;
  }
  const pos = await step("ArrowRight");
  await page.keyboard.press("k");
  await page.clock.runFor(500);
  expect(await step("ArrowLeft")).toEqual(pos);
  expect(errors).toEqual([]);
});

test("a blocked WASM module reports an actionable error without a script fallback", async ({
  page,
}) => {
  const errors = guard(page);
  await page.addInitScript(() => {
    WebAssembly.instantiateStreaming = () =>
      Promise.reject(new Error("blocked by host"));
  });
  await page.goto(standalone);
  await expect(page.getByRole("alert")).toContainText("WebAssembly");
  await expect(page.locator("html")).not.toHaveAttribute(
    "data-player",
    "go-wasm",
  );
  await expect(page.locator(".local-open")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("navigation pressed during cold start reaches the first step exactly once", async ({
  page,
}, info) => {
  const file = info.outputPath("cold.html");
  execFileSync(cli, ["export", particle, file], { windowsHide: true });
  const errors = guard(page);
  await page.addInitScript(() => {
    const original = WebAssembly.instantiateStreaming;
    const blocked = new Promise<void>((resolve) =>
      window.addEventListener("resume-wasm", () => resolve(), { once: true }),
    );
    WebAssembly.instantiateStreaming = async (...args) => {
      document.documentElement.dataset.compiling = "true";
      await blocked;
      return original(...args);
    };
  });
  await page.goto(pathToFileURL(file).href);
  await expect(page.locator("html")).toHaveAttribute("data-compiling", "true");
  await page.keyboard.press("ArrowRight");
  await page.evaluate(() => window.dispatchEvent(new Event("resume-wasm")));
  await ready(page);
  const frame = page.locator("#screen .frame").first();
  await expect(frame).toHaveAttribute("data-step-index", "1");
  await expect(frame).toHaveAttribute("data-playback", "playing");
  expect(errors).toEqual([]);
});

test("the standalone DZS viewer decodes an embedded SVG after opening its session", async ({
  page,
}, info) => {
  const source = JSON.parse(readFileSync(particle, "utf8"));
  const image = Buffer.from(
    '<svg xmlns="http://www.w3.org/2000/svg" width="72" height="35"><path d="M0 0L72 35" stroke="blue"/></svg>',
  );
  source.assets = [
    {
      id: "logo",
      filename: "sample.svg",
      digest: createHash("sha256").update(image).digest("hex"),
      mediaType: "image/svg+xml",
      data: image.toString("base64"),
    },
  ];
  source.scenes[0].base.elements.push({
    id: "figure",
    type: "svg",
    assetId: "logo",
    x: 4,
    y: 5,
    w: 144,
    h: 70,
  });
  const file = info.outputPath("picture.deziro.json");
  const archive = info.outputPath("picture.dzs");
  writeFileSync(file, JSON.stringify(source));
  execFileSync(cli, ["convert", file, archive], { windowsHide: true });
  const errors = guard(page);
  await page.goto(standalone);
  await page.locator(".local-open input").setInputFiles(archive);
  await ready(page);
  const img = page.locator('#screen [data-id="figure"] img').first();
  await expect(img).toBeVisible();
  expect(
    await img.evaluate(async (el: HTMLImageElement) => {
      await el.decode();
      return [el.naturalWidth, el.naturalHeight];
    }),
  ).toEqual([72, 35]);
  await expect(page.locator("body")).not.toContainText("private-replay-note");
  expect(errors).toEqual([]);
});

test("SVG morph preserves holes and whole-image fallbacks when seeking in offline HTML", async ({
  page,
}, info) => {
  const source = JSON.parse(readFileSync(particle, "utf8"));
  const shapes: Record<string, string> = {
    ring: '<path fill-rule="evenodd" d="M0 0H10V10H0Z M2 2H8V8H2Z" fill="#ff0000"/><circle r="0.5" cx="5" cy="5"/>',
    reverse:
      '<path fill-rule="evenodd" d="M10 10V0H0V10Z M8 8V2H2V8Z" fill="#0000ff"/><path d="M3 5 H7" stroke="red"/>',
    label:
      '<rect width="10" height="10" fill="teal"/><text x="1" y="5" font-size="3">SVG</text>',
  };
  source.assets = Object.entries(shapes).map(([id, paths]) => {
    const bytes = Buffer.from(
      '<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10" viewBox="0 0 10 10">' +
        paths +
        "</svg>",
    );
    return {
      id,
      filename: id + ".svg",
      digest: createHash("sha256").update(bytes).digest("hex"),
      mediaType: "image/svg+xml",
      data: bytes.toString("base64"),
    };
  });
  function artwork(id: string, assetId: string, x: number) {
    return { id, type: "svg", assetId, x, y: 140, w: 300, h: 300 };
  }
  function motion(from: string, to?: string) {
    return {
      id: from + "Move",
      version: 1,
      kind: to ? "transform" : "trace",
      to,
      targets: [from],
      durationMs: 800,
      ease: "linear",
      trigger: "with",
    };
  }
  source.scenes = [
    {
      id: "lab",
      base: {
        elements: [
          artwork("a", "ring", 80),
          artwork("b", "reverse", 80),
          artwork("c", "ring", 490),
          artwork("d", "label", 490),
          artwork("e", "ring", 900),
        ],
      },
      steps: [
        {
          id: "turn",
          ops: [],
          motion: [
            { ...motion("a", "b"), trigger: "click" },
            motion("c", "d"),
            motion("e"),
          ],
        },
      ],
    },
  ];
  const doc = info.outputPath("paths.deziro.json"),
    html = info.outputPath("paths.html");
  writeFileSync(doc, JSON.stringify(source));
  execFileSync(cli, ["export", doc, html, "--language", "en"], {
    windowsHide: true,
  });
  const errors = guard(page);
  await page.clock.install({ time: new Date("2026-05-01T09:00:00Z") });
  await page.clock.pauseAt(new Date("2026-05-01T09:00:01Z"));
  await page.goto(pathToFileURL(html).href);
  await ready(page);
  await click(page, "startWindowed");
  await page.clock.runFor(96);
  const frame = page.locator("#screen .frame").first();
  await page.keyboard.press("ArrowRight");
  const pauseAtMiddle = async () => {
    await page.clock.runFor(400);
    await page.keyboard.press("k");
    await page.clock.runFor(32);
    await expect(frame).toHaveAttribute("data-position-ms", "400");
  };
  await pauseAtMiddle();
  const ring = frame.locator(
    '[data-id="a"] > svg[data-fallback="contour"] path',
  );
  await expect(ring).toHaveCount(3);
  const shape = await ring.first().evaluate((p: SVGPathElement) => {
    const fill = getComputedStyle(p).fill;
    return [
      p.getAttribute("fill-rule"),
      p.isPointInFill(new DOMPoint(150, 150)),
      p.isPointInFill(new DOMPoint(18, 18)),
      fill,
      p.getAttribute("d"),
    ];
  });
  expect(shape.slice(0, 3)).toEqual(["evenodd", false, true]);
  expect(shape[3]).toMatch(/(?:srgb 0\.5 0 0\.5|128, 0, 128)/);
  const alt = frame.locator('[data-id="c"] > .face');
  await expect(alt).toHaveCount(2);
  expect(
    await alt.evaluateAll((xs) =>
      xs.map((x) => Number(getComputedStyle(x).opacity)),
    ),
  ).toEqual([0.5, 0.5]);
  await alt
    .last()
    .locator("img")
    .evaluate((el: HTMLImageElement) => el.decode());
  await expect(
    frame.locator('[data-id="e"] > svg path').first(),
  ).toHaveAttribute("stroke-dasharray", "0.5 1");
  await page.keyboard.press("k");
  await page.clock.runFor(480);
  await expect(frame.locator('[data-id="d"] img')).toBeVisible();
  await page.keyboard.press("ArrowLeft");
  await pauseAtMiddle();
  expect(await ring.first().getAttribute("d")).toBe(shape[4]);
  expect(errors).toEqual([]);
});

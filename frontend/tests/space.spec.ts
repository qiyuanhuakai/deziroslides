import { test, expect } from "@playwright/test";
import { writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { execFileSync } from "node:child_process";
const binary =
  process.env.SLIDES_BIN ??
  resolve("../.tmp", process.platform === "win32" ? "dev.exe" : "dev");

test("plane anchors follow the projected face, labels stay upright and only the front object receives a hit", async ({
  page,
  context,
}, info) => {
  const camera = {
    x: 640,
    y: 360,
    zoom: 1.12,
    tiltX: 13,
    tiltY: -10,
    roll: 1,
    perspective: 1300,
  };
  const shape = {
    type: "shape",
    shape: "rect",
    w: 160,
    h: 105,
    style: { bg: "#146850" },
  };
  const doc = {
    schemaVersion: "2.0.0",
    meta: { viewport: { width: 1280, height: 720 } },
    sections: [{ id: "sec", slideIds: ["a"] }],
    slides: [{ id: "a", sceneId: "s" }],
    scenes: [
      {
        id: "s",
        spatial: { parallax: true },
        planes: [
          {
            id: "near",
            z: 30,
            x: 18,
            y: 32,
            rotateY: 21,
            pivotX: 210,
            pivotY: 330,
          },
          { id: "far", z: -80, rotateZ: -8, pivotX: 900, pivotY: 300 },
        ],
        layers: [{ id: "quiet", visible: false }],
        events: [
          {
            id: "onlySwing",
            on: { type: "activate", stepId: "swing", elementId: "legend" },
            actions: [{ type: "openScene", sceneId: "closer" }],
          },
        ],
        base: {
          camera,
          elements: [
            {
              ...shape,
              id: "one",
              planeId: "near",
              x: 200,
              y: 265,
              rotateX: 18,
              semanticZoom: {
                labelAt: 85,
                detailAt: 290,
                overview: "O",
                label: "L",
                detail: "D",
              },
            },
            { ...shape, id: "two", planeId: "far", x: 868, y: 250 },
            { ...shape, id: "back", x: 561, y: 505, z: 0, text: "REAR" },
            { ...shape, id: "front", x: 561, y: 505, z: 35, text: "FRONT" },
            {
              id: "title",
              type: "text",
              x: 0,
              y: 0,
              w: 140,
              h: 36,
              content: "Marker",
              anchor: {
                targetId: "one",
                u: 0.25,
                v: 0,
                dx: 11,
                dy: -50,
                fixed: true,
                hidden: "hide",
              },
              billboard: true,
            },
            {
              id: "wire",
              type: "edge",
              from: "one",
              to: "two",
              anchor: {
                from: { u: 1, v: 0.2 },
                to: { u: 0, v: 0.78 },
                arrow: false,
                behind: true,
              },
            },
            {
              ...shape,
              id: "legend",
              text: "Legend",
              x: 40,
              y: 16,
              screenFixed: true,
            },
            { ...shape, id: "hide", x: 560, y: 500, z: 50, layerId: "quiet" },
          ],
        },
        steps: [
          {
            id: "swing",
            ops: [
              {
                op_id: "zoom",
                action: "camera",
                to: { tiltY: 14, zoom: 1.05 },
                anim: { type: "camera3d", duration: 600 },
                at: 0,
              },
              {
                op_id: "move",
                action: "update",
                targetId: "near",
                set: { rotateY: 8, z: 98 },
                anim: { type: "morph", duration: 600 },
                at: 0,
              },
            ],
          },
          {
            id: "hideA",
            ops: [{ op_id: "hideA", action: "hide", targetId: "one" }],
          },
        ],
      },
      { id: "closer", title: "More", base: { elements: [] }, steps: [] },
    ],
  };
  const input = info.outputPath("poses.json"),
    html = info.outputPath("poses.html");
  writeFileSync(input, JSON.stringify(doc));
  execFileSync(binary, ["export", input, html], { windowsHide: true });
  const errors: string[] = [];
  context.on("weberror", (e) => errors.push(e.error().message));
  context.on("request", (r) => {
    if (/^https?:/.test(r.url())) errors.push(r.url());
  });
  await page.setViewportSize({ width: 1280, height: 720 });
  await page.clock.install({ time: new Date("2026-01-01T00:00:00Z") });
  await page.clock.pauseAt(new Date("2026-01-01T00:00:01Z"));
  await page.goto(pathToFileURL(html).href);
  const screen = page.locator("#screen");
  const legend = screen.locator('[data-id="legend"]');
  await page
    .locator("[data-cmd=startWindowed]")
    .evaluate((el: HTMLElement) => el.click());
  const fixed = await legend.boundingBox();
  expect(fixed?.width).toBeGreaterThan(0);
  await expect(legend).not.toHaveAttribute("role", "button");
  await expect(screen.locator('[data-id="wire"] path').nth(1)).toBeHidden();
  await expect(screen.locator('[data-id="one"]')).toHaveText("L");
  await expect(screen.locator('[data-id="hide"]')).toBeHidden();
  const check = async () => {
    const { dist, hit } = await page.evaluate(() => {
      const root = document.querySelector("#screen")!;
      const node = (id: string) =>
        root.querySelector<HTMLElement>('[data-id="' + id + '"]')!;
      function probe(id: string, u: number, v: number) {
        const n = node(id),
          mark = document.createElement("div");
        Object.assign(mark.style, {
          position: "absolute",
          left: u * 100 + "%",
          top: v * 100 + "%",
          width: "0",
          height: "0",
          padding: 0,
        });
        n.append(mark);
        const rect = mark.getBoundingClientRect();
        mark.remove();
        return [rect.x, rect.y];
      }
      const path = node("wire").querySelector("path")!;
      const pixel = (n: number) =>
        path.getPointAtLength(n).matrixTransform(path.getScreenCTM()!);
      const err = (p: number[], pt: { x: number; y: number }) =>
        Math.hypot(p[0] - pt.x, p[1] - pt.y);
      const m = probe("one", 0.25, 0);
      // Anchor offsets are in slide units. The control strip may reserve
      // space below the slide, so convert them to CSS pixels independently.
      const scale =
        root.querySelector(".frame")!.getBoundingClientRect().width / 1280;
      const dist = [
        err(probe("one", 1, 0.2), pixel(0)),
        err(probe("two", 0, 0.78), pixel(path.getTotalLength())),
        err(probe("title", 0.5, 0.5), {
          x: m[0] + 11 * scale,
          y: m[1] - 50 * scale,
        }),
        Math.abs(probe("title", 0, 0)[1] - probe("title", 1, 0)[1]),
      ];
      const [x, y] = probe("front", 0.45, 0.47);
      const hit = document.elementFromPoint(x, y)?.closest<HTMLElement>(".atom")
        ?.dataset.id;
      return { dist, hit };
    });
    expect(hit).toBe("front");
    expect(await legend.boundingBox()).toEqual(fixed);
    expect(Math.max(...dist)).toBeLessThanOrEqual(1);
  };
  await check();
  await page.keyboard.press("ArrowRight");
  for (const ms of [145, 148, 144, 221]) {
    await page.clock.runFor(ms);
    await check();
  }
  await expect(legend).toHaveAttribute("role", "button");
  await page.keyboard.press("ArrowRight");
  await page.clock.runFor(60);
  await expect(screen.locator('[data-id="title"]')).toBeHidden();
  await expect(legend).not.toHaveAttribute("role", "button");
  await expect(screen.locator('[data-id="wire"] path').first()).toBeHidden();
  await page.keyboard.press("ArrowLeft");
  await page.clock.runFor(60);
  await check();
  const pending = context.waitForEvent("page");
  await page
    .locator("[data-cmd=presenter]")
    .evaluate((n: HTMLElement) => n.click());
  const speaker = await pending;
  await expect(speaker.locator("[data-branch=closer]")).toBeVisible();
  await speaker.locator("[data-branch=closer]").click();
  await expect(screen.locator(".frame")).toHaveAttribute(
    "data-scene",
    "closer",
  );
  await page.keyboard.press("Escape");
  await page.keyboard.press("0");
  await page.keyboard.press("Enter");
  await expect(speaker.locator("[data-branch=closer]")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("foreground labels cover pinned wires while automatic ends meet the outline", async ({
  page,
}, info) => {
  const shape = {
    type: "shape",
    shape: "rect",
    w: 140,
    h: 56,
    y: 192,
    style: { bg: "#ffce69", color: "#12172b", fontSize: 20 },
  };
  const doc = {
    schemaVersion: "2.0.0",
    meta: { viewport: { width: 1280, height: 720 } },
    sections: [{ id: "main", slideIds: ["p"] }],
    slides: [{ id: "p", sceneId: "s" }],
    scenes: [
      {
        id: "s",
        base: {
          elements: [
            { ...shape, id: "origin", x: 80 },
            {
              id: "pinned",
              type: "edge",
              from: "origin",
              to: "label",
              anchor: { from: { u: 1, v: 0.5 }, to: { u: 0.5, v: 0.5 } },
            },
            { ...shape, id: "label", x: 460, text: "Front" },
            {
              id: "auto",
              type: "edge",
              from: "origin",
              to: "label",
              anchor: { behind: false },
              curve: 8,
            },
            {
              id: "rear",
              type: "edge",
              from: "origin",
              to: "label",
              anchor: { behind: true },
            },
          ],
        },
        steps: [],
      },
    ],
  };
  const input = info.outputPath("stack.json"),
    html = info.outputPath("stack.html");
  writeFileSync(input, JSON.stringify(doc));
  execFileSync(binary, ["export", input, html], { windowsHide: true });
  await page.setViewportSize({ width: 1280, height: 720 });
  await page.goto(pathToFileURL(html).href);
  await page
    .locator("[data-cmd=startWindowed]")
    .first()
    .evaluate((el: HTMLElement) => el.click());
  const label = page.locator('#screen [data-id="label"]');
  await expect(label).toHaveText("Front");
  const result = await label.evaluate((el) => {
    const stage = el.closest(".stage")!;
    const wire = (id: string) =>
      stage.querySelector<SVGPathElement>(`[data-id="${id}"] path`)!;
    const z = (id: string) =>
      Number(getComputedStyle(wire(id).ownerSVGElement!).zIndex);
    const level = Number(getComputedStyle(el).zIndex);
    const front = el.getBoundingClientRect();
    const endpoint = wire("auto").getPointAtLength(
      wire("auto").getTotalLength(),
    );
    const p = endpoint.matrixTransform(wire("auto").getScreenCTM()!);
    const x = front.left + front.width / 2,
      y = front.top + front.height / 2;
    return {
      ordered:
        z("rear") < z("pinned") && z("pinned") < level && level < z("auto"),
      outside:
        p.x < front.left ||
        p.x > front.right ||
        p.y < front.top ||
        p.y > front.bottom,
      hit: document
        .elementFromPoint(x, y)
        ?.closest("[data-id]")
        ?.getAttribute("data-id"),
    };
  });
  expect(result).toEqual({ ordered: true, outside: true, hit: "label" });
});

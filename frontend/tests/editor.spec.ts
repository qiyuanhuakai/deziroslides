import { test, expect } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve, extname } from "node:path";
import { Obj } from "../engine/plan";
const d = JSON.parse(readFileSync("../examples/traversal.deziro.json", "utf8"));
const plan = JSON.parse(
  execFileSync("go", ["run", "../cmd/conformance"], {
    input: JSON.stringify([{ document: d }]),
    encoding: "utf8",
  }),
)[0].plan;
// Firefox rejects HTTP before Playwright can fulfil a route in offline mode.
// Intercept every URL in this embedded-editor fixture. File exports stay offline.
test.use({ offline: false });

test("drag gestures are single transactions and text is edited in-place", async ({
  page,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (e) => {
    console.log(e.message);
    errors.push(e.message);
  });
  await page.route("**/*", (route) => {
    const { pathname, origin } = new URL(route.request().url());
    if (origin !== "http://editor.test") return route.abort();
    const path = resolve("dist", "." + pathname);
    if (!path.startsWith(resolve("dist"))) return route.abort();
    return route.fulfill({
      body: readFileSync(path),
      contentType: (
        {
          ".js": "text/javascript",
          ".css": "text/css",
          ".html": "text/html",
        } as Obj
      )[extname(path)],
    });
  });
  await page.addInitScript((plan) => {
    const view = {
      plan,
      index: 0,
      prefs: { language: "en", material: "flat" },
      theme: {
        background: "#e5f3ec",
        surface: "#ffffffe0",
        text: "#121212",
        muted: "#454545",
        border: "#11223330",
        accent: "#143ab8",
        selected: "#e1e7fc",
        radius: 11,
        blur: 1,
      },
      scope: "global",
      revision: 1,
      selection: [],
      ortho: true,
    };
    const win = window as any;
    win.inputs = [];
    const events: any = {};
    win.mygo = {
      on: (key: string, fn: any) => (events[key] = fn),
      call: async () => view,
      callWith: async (method: string, args: any[]) => {
        if (method === "Bridge.Action") {
          const [k, val] = args;
          if (k === "patch") {
            const payload = JSON.parse(val);
            win.inputs.push(payload);
            for (const [id, update] of Object.entries(payload.patches))
              Object.assign(plan.base.elements[id], update);
            view.revision++;
            events.view(structuredClone(view));
          } else if (k === "selection") view.selection = JSON.parse(val);
        }
      },
    };
  }, plan);
  await page.goto("http://editor.test/index.html");
  const a = page.locator(".atom[data-id=A]");
  await expect(a).toBeVisible();
  await expect(page.locator(".workspace")).toHaveCSS(
    "background-color",
    "rgb(229, 243, 236)",
  );
  await expect(page.locator(".workspace")).toHaveCSS("--radius", "11px");
  const first = (await a.boundingBox())!;
  await a.hover();
  await page.mouse.down();
  await page.waitForTimeout(100);
  await page.mouse.move(
    first.x + first.width / 2 + 45,
    first.y + first.height / 2 + 20,
    { steps: 12 },
  );
  await page.mouse.up();
  await expect
    .poll(() => page.evaluate(() => (window as any).inputs.length))
    .toBe(1);
  const patch = await page.evaluate(() => (window as any).inputs[0]);
  expect(patch.lock).toBeTruthy();
  expect(patch.patches.A.x).toBeGreaterThan(169);
  await page.locator(".atom[data-id=title]").dblclick();
  await expect(page.locator(".tiptap")).toBeVisible();
  await page.keyboard.press("Control+a");
  await page.keyboard.type("Edited title");
  await page.keyboard.press("Control+Enter");
  await expect(page.locator(".atom[data-id=title]")).toHaveText("Edited title");
  expect(await page.evaluate(() => (window as any).inputs.length)).toBe(2);
  expect(errors).toEqual([]);
});

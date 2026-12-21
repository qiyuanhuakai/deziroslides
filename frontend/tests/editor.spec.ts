import { test, expect, type Page } from "@playwright/test";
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

async function openEditor(page: Page, setup?: (p: Obj) => void) {
  const initial = structuredClone(plan);
  setup?.(initial);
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
        tools: {
          "--tool-size": "32px",
          "--tool-radius": "9px",
          "--tool-stroke": "2px",
          "--tool-fill": "#ffffffb3",
          "--tool-ink": "#1d1d1fff",
          "--tool-border": "#3b3b433d",
          "--tool-hover-fill": "#0d80ff14",
          "--tool-selected-fill": "#0a84ffff",
        },
      },
      scope: "global",
      revision: 1,
      selection: [],
      ortho: true,
    };
    const win = window as any;
    win.inputs = [];
    win.actions = [];
    win.setView = (data: any) => {
      Object.assign(view, data);
      events.view(structuredClone(view));
    };
    const events: any = {};
    win.mygo = {
      on: (key: string, fn: any) => (events[key] = fn),
      call: async () => view,
      callWith: async (method: string, args: any[]) => {
        if (method === "Bridge.Action") {
          const [k, val] = args;
          win.actions.push(k);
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
  }, initial);
  await page.goto("http://editor.test/index.html");
  const a = page.locator(".atom[data-id=A]");
  await expect(a).toBeVisible();
  await expect(page.locator(".workspace")).toHaveCSS(
    "background-color",
    "rgb(229, 243, 236)",
  );
  await expect(page.locator(".workspace")).toHaveCSS("--radius", "11px");
  return { a, errors };
}

test("dark slides keep their visible background and formatted paragraphs while editing", async ({
  page,
}) => {
  const { errors } = await openEditor(page, (p) => {
    p.document.meta["x-background"] = "#101620";
    const title = p.base.elements.title;
    Object.assign(title.style, {
      color: "#ffffff",
      lineHeight: 1.35,
      verticalAlign: "top",
      fontSize: 24,
    });
    title.content =
      '<p style="text-wrap:balance;line-height:1.45;color:#edeff1;font-size:22px;font-weight:700;margin-bottom:12px">One</p><p>二</p>';
  });
  const title = page.locator(".atom[data-id=title]");
  await title.dblclick();
  await expect(title.locator(".face")).toBeHidden();
  await expect(page.locator(".inline")).toHaveCSS(
    "background-color",
    "rgba(0, 0, 0, 0)",
  );
  await expect(page.locator(".tiptap p").first()).toHaveCSS(
    "margin-bottom",
    "12px",
  );
  await page.keyboard.press("Control+End");
  await page.keyboard.insertText("三");
  await page.keyboard.press("Control+Enter");
  await expect(title.locator(".face")).toBeVisible();
  await expect(title.locator("p").last()).toHaveText("二三");
  await expect(title.locator("p").first()).toHaveCSS("font-weight", "700");
  await expect(title.locator("p").first()).toHaveCSS("margin-bottom", "12px");
  await expect(title.locator("p").first()).toHaveCSS(
    "text-wrap-style",
    "balance",
  );
  await expect(title.locator("p").first()).toHaveCSS(
    "color",
    "rgb(237, 239, 241)",
  );
  expect(errors).toEqual([]);
});

test("drag gestures are single transactions and text is edited in-place", async ({
  page,
}) => {
  const { a, errors } = await openEditor(page);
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

test("recipe buttons, keyboard editing, IME and save", async ({ page }) => {
  const { a, errors } = await openEditor(page);
  await a.click();
  const duplicate = page.getByRole("button", { name: "Duplicate" });
  await expect(duplicate).toHaveCSS("width", "32px");
  await expect(duplicate).toHaveCSS("border-top-width", "2px");
  await expect(duplicate).toHaveCSS("border-radius", "9px");
  await expect(duplicate).toHaveCSS(
    "background-color",
    "rgba(255, 255, 255, 0.7)",
  );
  await expect(duplicate.locator("svg")).toHaveCSS("width", "16px");
  await page.keyboard.press("F2");
  const text = page.locator(".tiptap");
  await expect(text).toBeFocused();
  await page.keyboard.press("Control+a");
  await page.keyboard.type("Draft");
  await text.dispatchEvent("keydown", {
    key: "Enter",
    ctrlKey: true,
    isComposing: true,
    bubbles: true,
  });
  await expect(text).toBeVisible();
  const bold = page.getByRole("button", { name: "Bold" });
  await page.keyboard.press("Control+a");
  await bold.click();
  await expect(bold).toHaveAttribute("aria-pressed", "true");
  await page.getByRole("button", { name: "Cancel editing" }).click();
  await expect(a).toHaveText("A");
  expect(await page.evaluate(() => (window as any).inputs)).toEqual([]);
  await page.keyboard.press("Enter");
  await expect(text).toBeFocused();
  await page.keyboard.press("Control+a");
  await page.keyboard.insertText("手动编辑");
  await page.keyboard.press("Control+s");
  await expect(page.locator(".atom[data-id=A]")).toHaveText("手动编辑");
  expect(await page.evaluate(() => (window as any).actions.slice(-2))).toEqual([
    "patch",
    "save",
  ]);
  expect(errors).toEqual([]);
});

test("one undoable move per key hold, multiple selection and cancellation", async ({
  page,
}) => {
  const { a, errors } = await openEditor(page);
  await a.click();
  await page.keyboard.down("ArrowRight");
  await page.keyboard.down("ArrowRight");
  await page.keyboard.down("ArrowRight");
  const inputs = () => page.evaluate(() => (window as any).inputs);
  expect(await inputs()).toEqual([]);
  await page.keyboard.up("ArrowRight");
  await expect.poll(async () => (await inputs()).length).toBe(1);
  const [patch] = await inputs();
  expect(patch.patches.A.x).toBe(plan.base.elements.A.x + 3);
  expect(patch.lock).toBe(true);
  await page.keyboard.down("ArrowDown");
  await page.keyboard.press("Escape");
  await page.keyboard.up("ArrowDown");
  expect((await inputs()).length).toBe(1);
  await page.locator(".atom[data-id=B]").click({ modifiers: ["Shift"] });
  await expect(
    page.getByRole("button", { name: "Group", exact: true }),
  ).toBeVisible();
  await page.keyboard.press("Shift+ArrowUp");
  await expect.poll(async () => (await inputs()).length).toBe(2);
  const [, batch] = await inputs();
  for (const id of ["A", "B"])
    expect(batch.patches[id].y).toBe(plan.base.elements[id].y - 10);
  await page.keyboard.press("Escape");
  await expect(page.locator(".selection-tools")).toHaveCount(0);
  expect(errors).toEqual([]);
});

test("actual size and fit work independently and read-only mode keeps navigation", async ({
  page,
}) => {
  const { a, errors } = await openEditor(page);
  const actual = page.getByRole("button", { name: "Actual size" });
  const fit = await actual.textContent();
  await actual.click();
  await expect(actual).toHaveText("100%");
  await page.keyboard.press("Control+0");
  await expect(actual).toHaveText(fit!);
  await page.evaluate(() => (window as any).setView({ readOnly: true }));
  await expect(page.locator(".readonly")).toBeVisible();
  await a.dblclick();
  await page.keyboard.press("F2");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Delete");
  await page.keyboard.press("Control+d");
  await expect(
    page.locator(".selection-tools,.tiptap,.moveable-control"),
  ).toHaveCount(0);
  await page.getByRole("button", { name: "Zoom in" }).click();
  expect(await actual.textContent()).not.toBe(fit);
  expect(
    await page.evaluate(() =>
      (window as any).actions.filter((x: string) => x !== "selection"),
    ),
  ).toEqual([]);
  expect(errors).toEqual([]);
});

test("rulers place and remove guides without a document change", async ({
  page,
}) => {
  const { errors } = await openEditor(page);
  const across = page.locator(".ruler.across"),
    b = (await across.boundingBox())!;
  await page.mouse.move(b.x + 165, b.y + 4);
  await page.mouse.down();
  await page.mouse.move(b.x + 165, b.y + 105, { steps: 6 });
  await page.mouse.up();
  const line = page.locator(".guide.y");
  await expect(line).toHaveCount(1);
  await line.dblclick({ position: { x: 40, y: 3 } });
  await expect(line).toHaveCount(0);
  expect(await page.evaluate(() => (window as any).inputs.length)).toBe(0);
  expect(errors).toEqual([]);
});

test("group selection, breadcrumbs and keyboard editing respect the current parent", async ({
  page,
}) => {
  const { a, errors } = await openEditor(page);
  await page.evaluate(() => {
    const w = window as any;
    return w.mygo.call().then((view: any) => {
      const base = view.plan.base;
      base.order.unshift("group");
      base.elements.group = { id: "group", type: "group", x: 0, y: 0 };
      base.elements.A.parentId = "group";
      base.elements.B.parentId = "group";
      w.setView({ plan: view.plan, revision: view.revision + 1 });
    });
  });
  await a.click();
  await expect(page.locator("[data-target=group]")).toHaveCount(1);
  await page.keyboard.press("Enter");
  await expect(page.locator(".crumbs")).toBeVisible();
  await a.click();
  await expect(page.locator("[data-target=A]")).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(page.locator(".crumbs")).toHaveCount(0);
  await expect(page.locator("[data-target=group]")).toHaveCount(1);
  expect(errors).toEqual([]);
});

for (const image of [false, true]) {
  test(
    "resize " +
      (image ? "image" : "text box") +
      " from every grip, keep opposite edges and commit once",
    async ({ page }) => {
      const { errors } = await openEditor(page, (p) => {
        const o = p.base.elements.title;
        Object.assign(o, {
          x: 388,
          y: 116,
          w: 304,
          h: 170,
          content: "Resize me",
        });
        if (image) {
          Object.assign(o, {
            "x-kind": "image",
            "x-assetId": "sample",
            "x-fit": "stretch",
            content: "",
          });
          p.document.meta["x-assets"] = {
            sample: {
              id: "sample",
              mediaType: "image/svg+xml",
              data: Buffer.from(
                '<svg xmlns="http://www.w3.org/2000/svg" width="60" height="40"><rect width="60" height="40" fill="red"/></svg>',
              ).toString("base64"),
            },
          };
        }
      });
      const node = page.locator(".atom[data-id=title]");
      if (image) await expect(node.locator("img")).toBeVisible();
      if (image) await page.setViewportSize({ width: 1056, height: 680 });
      await node.click({ position: { x: 26, y: 28 } });
      let count = 0;
      for (const dir of ["se", "nw", "e", "s", "w", "n", "ne", "sw"]) {
        const knob = page
          .locator(".moveable-control[data-direction=" + dir + "]")
          .first();
        await expect(knob).toBeVisible();
        const a = (await knob.boundingBox())!,
          before = (await node.boundingBox())!;
        const x = a.x + a.width / 2,
          y = a.y + a.height / 2;
        const dx = dir.includes("e") ? 31 : dir.includes("w") ? -18 : 0;
        const dy = dir.includes("s") ? 17 : dir.includes("n") ? -12 : 0;
        await page.keyboard.down("Alt");
        await page.mouse.move(x, y);
        await page.mouse.down();
        await page.mouse.move(x + dx, y + dy, { steps: 7 });
        const mid = (await node.boundingBox())!;
        await page.mouse.up();
        await page.keyboard.up("Alt");
        count++;
        await expect
          .poll(() => page.evaluate(() => (window as any).inputs.length))
          .toBe(count);
        const after = (await node.boundingBox())!;
        for (const cur of [mid, after]) {
          expect(
            Math.abs(cur.width - before.width - Math.abs(dx)),
            dir + " width",
          ).toBeLessThan(2);
          expect(
            Math.abs(cur.height - before.height - Math.abs(dy)),
            dir + " height",
          ).toBeLessThan(2);
          expect(
            Math.abs(cur.x - before.x - Math.min(dx, 0)),
            dir + " left",
          ).toBeLessThan(2);
          expect(
            Math.abs(cur.y - before.y - Math.min(dy, 0)),
            dir + " top",
          ).toBeLessThan(2);
        }
        await expect(page.locator(".hit[data-target=title]")).toHaveCount(1);
      }
      expect(errors).toEqual([]);
    },
  );
}

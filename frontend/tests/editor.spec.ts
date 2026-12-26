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
    win.fileActions = [];
    win.actions = [];
    win.setView = (data: any) => {
      Object.assign(view, data);
      events.view(structuredClone(view));
    };
    const events: any = {};
    win.emitFileEvent = (k: string, data: any) => events[k](data);
    win.mygo = {
      on: (key: string, fn: any) => (events[key] = fn),
      call: async (method: string, request: string) =>
        method === "Bridge.FileReview"
          ? win.fileReview(JSON.parse(request), plan)
          : view,
      callWith: async (method: string, args: any[]) => {
        if (method === "Bridge.Action") {
          const [k, val] = args;
          win.actions.push(k);
          if (k === "files.command") win.fileActions.push(JSON.parse(val));
          if (k === "fontUnit") {
            Object.assign(view.prefs, { fontUnit: val });
            events.view(structuredClone(view));
          }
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
  // Manual changes record origin without creating a layout protection.
  expect(patch).not.toHaveProperty("lock");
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
  expect(patch).not.toHaveProperty("lock");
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
      await expect(
        page.locator(".selection-tools input[type=color]"),
      ).toHaveCount(image ? 0 : 1);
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
      // The everyday gesture, with snapping enabled and no modifier,
      // must also shrink both axes while the far corner stays put.
      const knob = page.locator(".moveable-control[data-direction=se]").first();
      const grip = (await knob.boundingBox())!,
        before = (await node.boundingBox())!;
      const x = grip.x + grip.width / 2,
        y = grip.y + grip.height / 2;
      await page.mouse.move(x, y);
      await page.mouse.down();
      await page.mouse.move(x - 60, y - 42, { steps: 9 });
      await page.mouse.up();
      await expect
        .poll(() => page.evaluate(() => (window as any).inputs.length))
        .toBe(count + 1);
      const after = (await node.boundingBox())!;
      expect(Math.abs(before.x - after.x)).toBeLessThan(2);
      expect(Math.abs(before.y - after.y)).toBeLessThan(2);
      expect(Math.abs(before.width - after.width - 60)).toBeLessThan(9);
      expect(Math.abs(before.height - after.height - 42)).toBeLessThan(9);
      expect(errors).toEqual([]);
    },
  );
}

test("finishes inline editing before a native save request", async ({
  page,
}) => {
  const { errors } = await openEditor(page);
  await page.locator(".atom[data-id=title]").dblclick();
  await page.locator(".tiptap").press("Control+End");
  await page.keyboard.insertText("保留这句");
  await page.evaluate(() =>
    (window as any).emitFileEvent("commitInput", "save-1"),
  );
  await expect
    .poll(() => page.evaluate(() => (window as any).actions.slice(-2)))
    .toEqual(["patch", "files.ready"]);
  expect(
    await page.evaluate(
      () => (window as any).inputs.at(-1).patches.title.content,
    ),
  ).toContain("保留这句");
  expect(errors).toEqual([]);
});

test("package dialogs keep the canvas intact, explain dependencies and respect a narrow viewport", async ({
  page,
}, info) => {
  const { errors } = await openEditor(page);
  await page.evaluate(() => {
    const w = window as any;
    w.fileReview = (q: any, plan: any) => ({
      review: {
        kind: "scene",
        entryPoint: { mode: "scene" },
        requiresTimeline: true,
        counts: { slides: 1, scenes: 2, assets: 4, variables: 1, datasets: 2 },
        text: ["Two samples"],
        files: ["example.svg"],
        scale: 0.75,
        conflicts: ["themes/custom"],
      },
      plan,
    });
    w.setView({
      files: {
        mode: "insert",
        token: "one",
        name: "多步骤演示.dzss",
        data: {},
      },
    });
  });
  const dialog = page.locator("dialog[open]");
  await expect(dialog).toBeVisible();
  await expect(dialog.locator("option")).toHaveCount(2);
  await expect(dialog.locator(".package-screen .stage")).toBeVisible();
  await dialog.locator("select").selectOption("child");
  await expect(dialog.getByRole("textbox")).toBeVisible();
  await dialog.getByRole("textbox").fill("Compare");
  await dialog.getByRole("checkbox").check();
  await expect(dialog.getByText(/75%/)).toBeVisible();
  await expect(
    dialog.getByRole("button", { name: "Insert scene", exact: true }),
  ).toBeEnabled();
  if (process.env.DZS_SCREENSHOTS && info.project.name === "chromium")
    await dialog.screenshot({ path: "../.tmp/dzs/insert-en.png" });
  await dialog
    .getByRole("button", { name: "Insert scene", exact: true })
    .click();
  expect(
    await page.evaluate(() => (window as any).fileActions.at(-1)),
  ).toMatchObject({
    token: "one",
    mode: "child",
    targetTheme: true,
    action: "insert",
    label: "Compare",
  });
  await page.setViewportSize({ width: 615, height: 500 });
  await page.evaluate(() => {
    (window as any).setView({
      prefs: { language: "zh", material: "flat" },
      files: {
        mode: "share",
        token: "two",
        data: {
          kind: "presentation",
          tab: "template",
          selection: 0,
          scene: "s1",
          scenes: [{ id: "s1", title: "本页" }],
        },
      },
    });
  });
  await expect(dialog.getByRole("checkbox")).toBeVisible();
  await expect(
    dialog.getByRole("button", { name: /另存为模板/ }),
  ).toBeEnabled();
  expect(
    await dialog.evaluate((el) => el.scrollWidth <= el.clientWidth + 1),
  ).toBe(true);
  if (process.env.DZS_SCREENSHOTS && info.project.name === "chromium")
    await dialog.screenshot({ path: "../.tmp/dzs/template-zh.png" });
  await dialog.getByRole("button", { name: "可编辑 JSON" }).click();
  await expect(dialog.getByText(/请保留 x-deziro-package 字段/)).toBeVisible();
  await dialog.getByRole("button", { name: "取消" }).click();
  expect(
    await page.evaluate(() => (window as any).fileActions.at(-1).action),
  ).toBe("close");
  expect(await page.evaluate(() => (window as any).inputs)).toHaveLength(0);
  expect(errors).toEqual([]);
});

test("editor wheel pans zoomed pages first, continues at the opposite edge and respects local controls", async ({
  page,
}) => {
  const { errors } = await openEditor(page);
  await page.evaluate(() => {
    const w = window as any;
    const nav = {
      workspace: "wheel",
      current: "p1",
      scene: "s1",
      scenes: ["s1", "s2", "s3"],
      sections: [1, 2, 3].map((number) => ({
        id: "sec" + number,
        title: "Section " + number,
        collapsed: number === 2,
        pages: [
          {
            id: "p" + number,
            title: "Page " + number,
            number,
            hidden: number === 3,
            steps: 3,
          },
        ],
      })),
    };
    const base = w.mygo.call;
    w.mygo.call = async (method: string) => {
      const view = await base(method);
      return method === "Bridge.Thumbnail" ? view.plan : view;
    };
    const action = w.mygo.callWith;
    w.mygo.callWith = async (method: string, args: string[]) => {
      await action(method, args);
      if (method === "Bridge.Action" && args[0] === "page.select") {
        Object.assign(nav, {
          current: args[1],
          scene: args[1].replace("p", "s"),
        });
        w.setView({ navigator: nav, selection: [] });
      }
    };
    w.setView({ navigator: nav });
  });
  const active = page.locator(".page.active");
  const workspace = page.locator(".workspace");
  const paper = workspace.locator(".paper");
  const box = () =>
    paper.evaluate((n) => {
      const rect = n.getBoundingClientRect(),
        r = n.parentElement!.getBoundingClientRect();
      return {
        top: rect.top - r.top,
        bottom: r.bottom - rect.bottom,
        height: rect.height,
      };
    });
  const scroll = (
    deltaY: number,
    opts: Pick<
      WheelEventInit,
      "buttons" | "deltaMode" | "ctrlKey" | "shiftKey"
    > = {},
  ) =>
    workspace.evaluate(
      (el, { deltaY, opts }) => {
        const rect = el.getBoundingClientRect();
        el.dispatchEvent(
          new WheelEvent("wheel", {
            bubbles: true,
            cancelable: true,
            clientX: rect.left + rect.width / 2,
            clientY: rect.top + rect.height / 2,
            deltaY,
            ...opts,
          }),
        );
      },
      { deltaY, opts },
    );
  await expect(active).toHaveAttribute("aria-label", "1 Page 1");
  const original = await box();
  await scroll(-120);
  await scroll(120, { buttons: 1 });
  await scroll(120, { shiftKey: true });
  await workspace
    .locator(".percent")
    .dispatchEvent("wheel", { deltaY: 120, bubbles: true });
  await expect(active).toHaveAttribute("aria-label", "1 Page 1");
  expect(await box()).toEqual(original);
  await page.keyboard.press("Control+0");
  await scroll(120);
  await expect(active).toHaveAttribute("aria-label", "3 Page 3");
  await scroll(120);
  await scroll(-120);
  await expect(active).toHaveAttribute("aria-label", "1 Page 1");
  await scroll(-650, { ctrlKey: true });
  await expect.poll(async () => (await box()).height).toBeGreaterThan(800);
  const zoomed = await box();
  await scroll(1, { deltaMode: 2 });
  await expect.poll(async () => (await box()).bottom).toBeCloseTo(56, 0);
  await expect(active).toHaveAttribute("aria-label", "1 Page 1");
  await scroll(100);
  await expect(active).toHaveAttribute("aria-label", "3 Page 3");
  await expect.poll(async () => (await box()).top).toBeCloseTo(56, 0);
  expect((await box()).height).toBeCloseTo(zoomed.height, 0);
  await scroll(-120);
  await expect(active).toHaveAttribute("aria-label", "1 Page 1");
  await expect.poll(async () => (await box()).bottom).toBeCloseTo(56, 0);
  const actions: string[] = await page.evaluate(() => (window as any).actions);
  expect(actions.filter((k) => k === "page.select")).toHaveLength(4);
  expect(actions).not.toContain("seek");
  expect(actions).not.toContain("patch");
  expect(errors).toEqual([]);
});

test("view dock keeps save cancellation reachable and switches slide views", async ({
  page,
}) => {
  const { errors } = await openEditor(page);
  await page.evaluate(() => {
    const w = window as any;
    const nav = {
      workspace: "dock",
      current: "p1",
      scene: "s1",
      scenes: ["s1", "s2", "s3", "s4", "s5", "s6"],
      sections: [
        {
          id: "sec",
          title: "Section",
          pages: Array.from({ length: 6 }, (_, i) => ({
            id: "p" + (i + 1),
            number: i + 1,
            title: "Page " + (i + 1),
            steps: 3,
          })),
        },
      ],
    };
    const base = w.mygo.call;
    w.mygo.call = async (method: string) => {
      const view = await base(method);
      return method === "Bridge.Thumbnail"
        ? view.plan
        : method === "Bridge.StoredPreview"
          ? ""
          : view;
    };
    const action = w.mygo.callWith;
    w.mygo.callWith = async (method: string, args: string[]) => {
      await action(method, args);
      if (method === "Bridge.Action" && args[0] === "page.select") {
        Object.assign(nav, {
          current: args[1],
          scene: args[1].replace("p", "s"),
        });
        w.setView({ navigator: nav, selection: [] });
      }
    };
    w.setView({ navigator: nav, files: { progress: "savingFile" } });
  });
  const dock = page.locator(".canvas-dock");
  const button = (name: string) =>
    dock.getByRole("button", { name, exact: true });
  const cancel = dock.locator(".saving-file button");
  for (const width of [1000, 570, 450]) {
    await page.setViewportSize({ width, height: 610 });
    await cancel.click({ trial: true });
    const save = await dock.locator(".saving-file").boundingBox();
    const bar = await dock.locator(".zoom").boundingBox();
    expect(save!.y + save!.height).toBeLessThan(bar!.y);
    expect(bar!.x + bar!.width).toBeLessThanOrEqual(width);
  }
  await cancel.click();
  await page.evaluate(() => (window as any).setView({ files: null }));
  await page.setViewportSize({ width: 1050, height: 630 });
  await button("Slide sorter").click();
  const tiles = page.locator(".slide-list.sorter .page");
  await expect(tiles).toHaveCount(6);
  await expect(page.locator(".workspace .paper")).toBeHidden();
  const first = await tiles.first().boundingBox();
  expect((await tiles.nth(1).boundingBox())!.x).toBeGreaterThan(first!.x);
  await button("Zoom in").click();
  await expect
    .poll(async () => (await tiles.first().boundingBox())!.width)
    .toBeGreaterThan(first!.width);
  await tiles.nth(1).dblclick();
  await expect(page.locator(".page.active")).toContainText("Page 2");
  await expect(page.locator(".workspace .paper")).toBeVisible();
  await button("Slide sorter").click();
  await page.keyboard.press("ArrowRight");
  await expect(page.locator(".page.active")).toContainText("Page 3");
  await page.keyboard.press("Enter");
  await expect(tiles).toHaveCount(0);
  await button("Reading view").click();
  await button("Present from here").click();
  await button("Presentation options").click();
  await page.locator(".playback-menu [data-op=playStart]").click();
  await expect
    .poll(() => page.evaluate(() => (window as any).actions))
    .toEqual(
      expect.arrayContaining(["files.cancel", "reading", "current", "play"]),
    );
  expect(errors).toEqual([]);
});

test("canvas context menu uses the editor theme and opens insert on hover", async ({
  page,
}) => {
  const { a, errors } = await openEditor(page);
  await page
    .locator(".workspace")
    .click({ button: "right", position: { x: 12, y: 180 } });
  const root = page.getByRole("menu", { name: "Canvas menu" });
  const insert = root.locator("[data-op=insertMenu]");
  await insert.hover();
  await expect(insert).toHaveAttribute("aria-expanded", "true");
  const shape = page.locator(".submenu [data-op=shape]");
  await expect(shape).toBeVisible();
  await expect(insert).toBeVisible();
  await expect(shape).toHaveCSS("color", "rgb(18, 18, 18)");
  await shape.click();
  await expect(root).toBeHidden();
  expect(await page.evaluate(() => (window as any).actions)).toContain("shape");
  await a.click({ button: "right" });
  await root.locator("[data-op=copy]").click();
  expect(await page.evaluate(() => (window as any).actions)).toContain("copy");
  expect(errors).toEqual([]);
});

test("slide and section menus keep themed ink for pointer and keyboard", async ({
  page,
}) => {
  const { errors } = await openEditor(page);
  await page.evaluate(() => {
    const w = window as any;
    const call = w.mygo.call;
    w.mygo.call = async (method: string) => {
      const v = await call(method);
      return method === "Bridge.Thumbnail" ? v.plan : v;
    };
    w.setView({
      navigator: {
        workspace: "menu",
        current: "p1",
        scene: "s",
        trail: [],
        sections: [
          {
            id: "sec",
            title: "A",
            pages: [{ id: "p1", number: 1, title: "Title", steps: 1 }],
          },
        ],
      },
    });
  });
  for (const [node, id] of [
    [".page.active", "rename"],
    [".section-heading", "newSectionPage"],
  ]) {
    await page.locator(node).first().click({ button: "right" });
    const row = page.locator(".page-menu button[data-op=" + id + "]");
    await row.hover();
    await expect(row).toHaveCSS("color", "rgb(18, 18, 18)");
    await expect(row).toHaveCSS("background-color", "rgb(225, 231, 252)");
    await page.mouse.move(650, 560);
    await page.keyboard.press("ArrowDown");
    await expect(row).toBeFocused();
    await expect(row).toHaveCSS("color", "rgb(18, 18, 18)");
    await page.keyboard.press("Escape");
  }
  await page.getByRole("button", { name: "Collapse slides" }).click();
  await expect(
    page.locator(".collapsed .page.active .thumbnail .stage"),
  ).toBeVisible();
  await expect(page.locator(".collapsed .mini-number")).toHaveText("1");
  await page.locator(".page.active").click({ button: "right" });
  await page.locator(".page-menu button[data-op=current]").click();
  expect(await page.evaluate(() => (window as any).actions.at(-1))).toBe(
    "current",
  );
  expect(errors).toEqual([]);
});

test("font unit changes preserve mixed ranges and edit only the selected text", async ({
  page,
}) => {
  const { errors } = await openEditor(page, (p) => {
    p.base.elements.title.content =
      '<p style="font-size:18pt">ab<span style="font-size:36px">cd</span></p>';
  });
  await page.locator(".atom[data-id=title]").dblclick();
  const edit = page.locator(".tiptap"),
    size = page.locator(".font-size"),
    unit = page.locator(".font-unit");
  await edit.press("Control+a");
  await expect(size).toHaveValue("");
  const before = await edit.innerHTML();
  await unit.click();
  await expect(unit).toHaveText("pt");
  await expect(size).toHaveValue("");
  expect(await edit.innerHTML()).toEqual(before);
  await edit.press("Control+Home");
  await edit.press("Shift+ArrowRight");
  await expect(size).toHaveValue("18");
  await size.fill("15.75");
  await size.press("Enter");
  await expect(edit.locator("span").first()).toHaveCSS("font-size", "21px");
  await unit.click();
  await expect(size).toHaveValue("21");
  await edit.press("Control+End");
  await expect(size).toHaveValue("36");
  expect(errors).toEqual([]);
});

test("section disclosure stays square when expanded or collapsed", async ({
  page,
}) => {
  const { errors } = await openEditor(page);
  for (const collapsed of [false, true]) {
    await page.evaluate(
      (collapsed) =>
        (window as any).setView({
          navigator: {
            workspace: "nav",
            current: "",
            scene: "",
            trail: [],
            sections: [
              { id: "section", title: "Standard · 标准", collapsed, pages: [] },
            ],
          },
        }),
      collapsed,
    );
    await page.setViewportSize({ width: collapsed ? 920 : 1280, height: 720 });
    const actions = await page
      .locator(".nav-actions button")
      .evaluateAll((nodes) =>
        nodes.map((node) => node.getBoundingClientRect()),
      );
    expect(actions.length).toBeGreaterThan(0);
    for (const box of actions)
      expect(Math.abs(box.width - box.height)).toBeLessThan(1);
    const btn = page.locator(".section-heading .disclosure button");
    await expect(btn).toHaveAttribute("aria-expanded", String(!collapsed));
    await expect(btn).toHaveCSS("width", "26px");
    await expect(btn).toHaveCSS("height", "26px");
    await expect(btn).toHaveCSS("border-top-width", "2px");
    await btn.click();
    expect(await page.evaluate(() => (window as any).actions.at(-1))).toBe(
      "page.sectionEdit",
    );
  }
  expect(errors).toEqual([]);
});

test("mixed text shows each property independently and preserves other runs", async ({
  page,
}) => {
  const { errors } = await openEditor(page, (p) => {
    const title = p.base.elements.title;
    Object.assign(title.style, { fontSize: 24, color: "#132435" });
    title.content =
      '<p style="font-size: 18pt;color: #123456">甲乙<span style="font-size:36px;color:#b32837"><strong>AB</strong></span><span style="color:rgb(18,52,86)">42</span></p>';
  });
  const title = page.locator(".atom[data-id=title]");
  await title.click();
  await expect(page.locator(".selection-tools .mixed-color")).toBeVisible();
  await title.dblclick();
  const edit = page.locator(".tiptap"),
    size = page.locator(".format .font-size"),
    color = page.locator(".format input[type=color]");
  await expect(edit).toBeFocused();
  await edit.press("Control+a");
  await expect(size).toHaveValue("");
  await expect(size).toHaveAttribute("placeholder", "Mixed");
  await expect(color).toHaveClass(/mixed-color/);
  await edit.press("ArrowLeft");
  await expect(size).toHaveValue("24");
  await expect(color).toHaveValue("#123456");
  for (let i = 0; i < 3; i++) await edit.press("ArrowRight");
  await expect(size).toHaveValue("36");
  await expect(color).toHaveValue("#b32837");
  await edit.press("Control+Home");
  for (let i = 0; i < 4; i++) await edit.press("Shift+ArrowRight");
  await expect
    .poll(() => page.evaluate(() => window.getSelection()?.toString()))
    .toBe("甲乙AB");
  await expect(size).toHaveValue("");
  await size.fill("19.5");
  await size.press("Enter");
  await expect(edit).toBeFocused();
  await expect(size).toHaveValue("19.5");
  await expect(color).toHaveClass(/mixed-color/);
  await expect(edit.locator("strong")).toHaveText("AB");
  const styles = () =>
    edit.evaluate((el) => {
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      const result = [];
      while (walker.nextNode()) {
        const text = walker.currentNode.textContent;
        const style = getComputedStyle(walker.currentNode.parentElement!);
        result.push([text, style.fontSize, style.color]);
      }
      return result;
    });
  expect(await styles()).toEqual([
    ["甲乙", "19.5px", "rgb(18, 52, 86)"],
    ["AB", "19.5px", "rgb(179, 40, 55)"],
    ["42", "24px", "rgb(18, 52, 86)"],
  ]);
  await color.fill("#088467");
  await expect(edit).toBeFocused();
  await expect(color).toHaveValue("#088467");
  expect(await styles()).toEqual([
    ["甲乙", "19.5px", "rgb(8, 132, 103)"],
    ["AB", "19.5px", "rgb(8, 132, 103)"],
    ["42", "24px", "rgb(18, 52, 86)"],
  ]);
  await edit.press("Control+a");
  await expect(size).toHaveValue("");
  await color.fill("#09416e");
  await expect(edit).toBeFocused();
  await expect(size).toHaveValue("");
  await expect(color).toHaveValue("#09416e");
  await edit.press("Control+Enter");
  await expect(title).toHaveText("甲乙AB42");
  await expect(title.locator("strong")).toHaveText("AB");
  await expect(page.locator(".selection-tools input[type=color]")).toHaveValue(
    "#09416e",
  );
  expect(errors).toEqual([]);
});

test("mixed sizes, equal colors, caret entry and native save preserve pending size", async ({
  page,
}) => {
  const { errors } = await openEditor(page, (p) => {
    const title = p.base.elements.title;
    Object.assign(title.style, { fontSize: 24, color: "#aabbcc" });
    title.content =
      '<p>第<span style="font-size:32px;color:rgb(170,187,204)">1</span>页</p><p style="color:#abc">A</p>';
  });
  const title = page.locator(".atom[data-id=title]");
  await title.dblclick();
  const edit = page.locator(".tiptap"),
    size = page.locator(".format .font-size"),
    color = page.locator(".format input[type=color]");
  await expect(edit).toBeFocused();
  await edit.press("Control+a");
  await expect(color).toHaveValue("#aabbcc");
  await expect(size).toHaveValue("");
  await edit.press("Control+End");
  await expect(size).toHaveValue("24");
  await size.fill("52");
  await size.press("Escape");
  await expect(edit).toBeFocused();
  await expect(size).toHaveValue("24");
  await size.fill("28.5");
  await size.press("Enter");
  await expect(edit).toBeFocused();
  await page.keyboard.insertText("盐");
  await expect(edit.getByText("盐", { exact: true })).toHaveCSS(
    "font-size",
    "28.5px",
  );
  await edit.press("Control+a");
  await size.fill("38");
  await page.evaluate(() =>
    (window as any).emitFileEvent("commitInput", "native-save"),
  );
  await expect
    .poll(() => page.evaluate(() => (window as any).actions.slice(-2)))
    .toEqual(["patch", "files.ready"]);
  await expect(title.locator("p").nth(0)).toHaveText("第1页");
  await expect(title.locator("p").nth(1)).toHaveText("A盐");
  const sizes = await title
    .locator("span")
    .evaluateAll((nodes) => nodes.map((n) => getComputedStyle(n).fontSize));
  expect(new Set(sizes)).toEqual(new Set(["38px"]));
  expect(errors).toEqual([]);
});

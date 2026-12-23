import {test,expect,type TestInfo,type Page} from "@playwright/test";
import {execFileSync} from "node:child_process";
import {readFileSync,writeFileSync} from "node:fs";
import {resolve} from "node:path";
import {pathToFileURL} from "node:url";

async function board(page:Page,info:TestInfo){
 const cli=process.env.SLIDES_BIN??resolve("../.tmp",process.platform==="win32"?"dev.exe":"dev");
 const doc=JSON.parse(readFileSync("../examples/explore.deziro.json","utf8"));
 const scene=doc.scenes.find((s:any)=>s.id==="matrix");
 scene.viewLayout={layout:"grid",durationMs:155};
 scene.arrangement="grid";
 scene.views[0].title="Reference track";
 scene.stages[0].title="Initial position before the first rotation of the two aligned points";
 scene.views.forEach((v:any,i:number)=>{v.summary="Track "+i});
 scene.steps[0].motion=[{id:"focus",kind:"layout",targets:[],version:1,fromLayout:"grid",layout:"focus",viewIds:["view3"],durationMs:1300}];
 scene.steps[1].motion=[{id:"unfocus",kind:"layout",targets:[],version:1,layout:"grid",durationMs:410}];
 const file=info.outputPath("views.deziro.json"),html=info.outputPath("views.html");
 writeFileSync(file,JSON.stringify(doc));
 execFileSync(cli,["export",file,html],{windowsHide:true});
 await page.goto(pathToFileURL(html).href);
 await page.keyboard.press("2");await page.keyboard.press("Enter");
 const screen=page.locator("#screen");
 await expect(screen.locator(".compare-cell:visible")).toHaveCount(4);
 return screen;
}
test("six pairs return to one mounted grid and restore individual zoom",async({page},info)=>{
 const screen=await board(page,info), cells=screen.locator(".compare-cell:visible");
 const stage=screen.locator("[data-view=view1] .stage");
 const token=await stage.elementHandle();
 const view=()=>stage.evaluate((el:HTMLElement)=>el.style.transform);
 const before=await view();
 await stage.evaluate(el=>{
   const r=el.getBoundingClientRect();
   el.dispatchEvent(new WheelEvent("wheel",{bubbles:true,cancelable:true,ctrlKey:true,deltaY:-100,clientX:r.left+r.width/2,clientY:r.top+r.height/2}));
 });
 await expect.poll(view).not.toEqual(before);
 const zoomed=await view();
 for(let i=1;i<=4;i++)for(let j=i+1;j<=4;j++){
   await page.keyboard.press("Alt+Shift+"+i);await page.keyboard.press("Alt+Shift+"+j);
   await expect(cells).toHaveCount(2);
   expect(await cells.evaluateAll(els=>els.map(el=>el.getAttribute("data-view")))).toEqual(["view"+(i-1),"view"+(j-1)]);
   await page.keyboard.press("Escape");
   await expect(cells).toHaveCount(4);
   await expect.poll(view).toEqual(zoomed);
   expect(await token?.evaluate(el=>el.isConnected)).toBeTruthy();
 }
 await page.mouse.move(640,718);
 await page.locator("[data-live=compareViews]").click();
 await page.locator(".dz-picker [data-op=summary]").click();
 await expect(screen.locator(".summary-line:visible")).toHaveCount(4);
 await page.keyboard.press("Escape");
 await expect(screen.locator(".summary-line:visible")).toHaveCount(0);
});
test("phase scrubbing preserves mappings, missing states, focus transitions and rapid interruption",async({page},info)=>{
 const screen=await board(page,info);
 const slider=page.locator("[data-live=phaseTrack]");
 const set=async (v:number)=>slider.evaluate((n:HTMLInputElement,t)=>{
   n.value=String(t); n.dispatchEvent(new Event("input",{bubbles:true}));
 },v);
 await set(600);
 await expect(screen.locator(".compare-gap:visible")).toHaveCount(1);
 const target=screen.locator("[data-view=view3]");
 const ratio=async()=> (await target.boundingBox())!.width;
 const middle=await ratio();
 await set(1000);
 await expect.poll(ratio).toBeGreaterThan(middle);
 await set(600);
 await expect.poll(ratio).toBeCloseTo(middle,2);
 await set(2000);
 await expect(screen.locator(".compare-gap:visible")).toHaveCount(0);
 const mode=page.locator("[data-live=compareViews]");
 for (const k of ["focus","summary","pair","single","row","pair"]){
   await mode.click();
   await page.locator(`.dz-picker [data-op=${k}]`).click();
 }
 await expect(screen.locator(".compare-cell:visible")).toHaveCount(2);
 await page.keyboard.press("Escape");
 await expect(screen.locator(".compare-cell:visible")).toHaveCount(4);
 await expect(slider).toHaveValue("2000");
});
test("an incomplete comparison stays in the controls and never follows navigation", async ({
  page,
}, info) => {
  const screen = await board(page, info),
    cells = screen.locator(".compare-cell:visible");
  const title = screen.locator("[data-view=view0] .compare-name");
  await expect(title).toHaveText("Reference track");
  expect(await title.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(
    true,
  );
  const pick = (i: number) =>
    screen
      .locator("[data-view=view" + i + "] .compare-name")
      .click({ modifiers: ["Shift"] });
  const hint = page.locator('.live-controls [data-live="secondOfPair"]');
  const selected = screen.locator('.compare-name[aria-pressed="true"]');
  await pick(0);
  await expect(page.locator("#tip")).toBeHidden({ timeout: 600 });
  await expect(hint).toBeVisible();
  await expect(selected).toHaveCount(1);
  await pick(2);
  await expect(hint).toHaveCount(0);
  await expect(selected).toHaveCount(0);
  await expect(cells).toHaveCount(2);
  await page.keyboard.press("Escape");
  await expect(cells).toHaveCount(4);
  await page.keyboard.press("Alt+Shift+1");
  await expect(hint).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(hint).toHaveCount(0);
  await expect(selected).toHaveCount(0);
  const button = page.locator("[data-focus-view=view1]");
  const next = page.locator("[data-focus-view=view2]");
  const before = await next.boundingBox();
  await button.click({ modifiers: ["Shift"] });
  await expect(button).toHaveAttribute("aria-pressed", "true");
  expect(await next.boundingBox()).toEqual(before);
  await expect(hint).toHaveAttribute("role", "status");
  await button.click({ modifiers: ["Shift"] });
  await expect(hint).toHaveCount(0);
  await expect(cells).toHaveCount(4);
  await pick(1);
  await page.keyboard.press("1");
  await page.keyboard.press("Enter");
  await expect(cells).toHaveCount(0);
  await expect(hint).toHaveCount(0);
  await page.keyboard.press("2");
  await page.keyboard.press("Enter");
  await expect(cells).toHaveCount(4);
  await pick(2);
  await expect(hint).toBeVisible();
  await expect(cells).toHaveCount(4);
  await pick(3);
  await expect(cells).toHaveCount(2);
  expect(
    await cells.evaluateAll((els) =>
      els.map((el) => el.getAttribute("data-view")),
    ),
  ).toEqual(["view2", "view3"]);
});

import { prepareMovie } from "../engine/movie";
import { officeSheet } from "../engine/office";
import type { FrameIR } from "../engine/frameIR";
import { observeFrame } from "../engine/measure";
import { Deck, type Plan, type Obj } from "../engine/plan";
import { Scene } from "../engine/scene";
import { Display, subdeck } from "../engine/display";
import {
  diagnostics,
  visibleTextOverlaps,
  smallText,
} from "../engine/diagnostics";
import { ensureFonts } from "../engine/media";

type Stop = {
  index: number;
  page: number;
  route: number;
  step: number;
  scene?: string;
  subplan?: boolean;
  variant?: string;
  view_ids?: string[];
  position_ms?: number;
  snapshot?: Obj;
};
type Job = {
  format: "pdf" | "png" | "pptx" | "movie";
  width: number;
  height: number;
  states: Stop[];
  options: Obj;
  plan: Plan;
  diagnose?: boolean;
  minFont?: number;
};
const notify = (id: string, report: Obj) =>
  window.mygo!.call("Printer.Ready", id, JSON.stringify(report));
const wait = (ms: number) =>
  new Promise<void>((done) => window.setTimeout(done, ms));
async function settle(root: HTMLElement) {
  void root.offsetWidth;
  await Promise.all([
    document.fonts.ready,
    ...Array.from(root.querySelectorAll("img"), (i) =>
      i.decode().catch(() => {}),
    ),
  ]);
  void root.offsetHeight;
  // Hidden WebView2 windows can withhold requestAnimationFrame.
  await Promise.race([
    new Promise<void>((done) =>
      requestAnimationFrame(() => requestAnimationFrame(() => done())),
    ),
    wait(85),
  ]);
}
function vectorTransform(scene: Scene) {
  for (const [id, node] of scene.nodes) {
    const p = scene.geo.get(id);
    if (!p || !p.alpha) continue;
    const [a, b, c, d] = p.corners;
    if (
      Math.abs(a[0] + c[0] - b[0] - d[0]) +
        Math.abs(a[1] + c[1] - b[1] - d[1]) >
      1e-7
    )
      continue;
    const w = parseFloat(node.style.width),
      h = parseFloat(node.style.height);
    const m = [
      (b[0] - a[0]) / w,
      (b[1] - a[1]) / w,
      (d[0] - a[0]) / h,
      (d[1] - a[1]) / h,
      a[0] + p.offset[0],
      a[1] + p.offset[1],
    ];
    if (m.every(Number.isFinite))
      node.style.transform = "matrix(" + m.join(",") + ")";
  }
}
async function prepare(job: Job, minFont?: number) {
  const app = document.getElementById("app")!;

  const deck = new Deck(job.plan),
    { options } = job;
  await ensureFonts(job.plan.document.meta);
  const print = job.format === "pdf";
  document.body.className = "delivery";
  const style = document.createElement("style");
  style.textContent =
    "@page{size:" +
    deck.width +
    "px " +
    deck.height +
    "px;margin:0}" +
    "html:has(.delivery),.delivery,.delivery #app{background:#fff;width:100%;height:" +
    (print ? "auto" : "100vh") +
    ";margin:0;padding:0;overflow:" +
    (print ? "visible" : "hidden") +
    ";print-color-adjust:exact;-webkit-print-color-adjust:exact}" +
    ".sheet{position:relative;overflow:hidden;margin:0;padding:0;break-inside:avoid;page-break-inside:avoid;transform-origin:0 0;background:#fff}" +
    ".sheet+.sheet{break-before:page;page-break-before:always}.sheet .motion-divider,.sheet .motion-guides,.sheet [data-playback-command]{display:none!important}";
  document.head.append(style);
  let live: Display[] = [];
  const render = async (first: number) => {
    document.documentElement.removeAttribute("data-dzs-isolate");
    const editable =
      job.format === "pptx" &&
      ["editable", "motion"].includes(options.pptx_mode);
    const frames = new Map<Scene, FrameIR>();
    let office: Obj | undefined;
    for (const d of live) d.destroy();
    live = [];
    app.replaceChildren();
    const scenes = job.states
      .slice(first, print ? undefined : first + 1)
      .map((still) => {
        const local = still.subplan ? subdeck(deck, still.scene!) : deck;
        const holder = document.createElement("div");
        holder.className = "sheet";
        app.append(holder);
        holder.style.width = local.width + "px";
        holder.style.height = local.height + "px";
        const scene = new Scene(local, holder);
        const display = new Display(scene, options.language ?? "en");
        live.push(display);
        if (!print) {
          // Letterbox against the requested pixels, then compensate for
          // fractional DPI rounding of the hidden WebView. The native
          // encoder resamples its backing surface to the requested size.
          const k = Math.min(
            job.width / local.width,
            job.height / local.height,
          );
          const viewport = app.getBoundingClientRect();
          const sx = viewport.width / job.width,
            sy = viewport.height / job.height;
          const dx = ((job.width - local.width * k) * sx) / 2,
            dy = ((job.height - local.height * k) * sy) / 2;
          holder.style.transform = `translate(${dx}px,${dy}px) scale(${k * sx},${k * sy})`;
        }
        function draw() {
          const j = still.index;
          const panes = still.snapshot
            ? display.draw(j, still.position_ms ?? 0, still.snapshot.explore)
            : display.still(j, {
                ...options,
                ...(still.variant
                  ? { mode: still.variant, view_ids: still.view_ids }
                  : {}),
                position_ms: still.position_ms ?? options.position_ms,
              });
          if (print) panes.forEach(({ scene }) => vectorTransform(scene));
          else {
            holder.style.backgroundColor = scene.stage.style.backgroundColor;
            app.style.backgroundColor = scene.stage.style.backgroundColor;
          }
          return panes;
        }
        const panes = draw();
        if (editable || options.visual)
          for (const { scene } of panes)
            scene.capture = (frame) => frames.set(scene, frame);
        return { display, still, draw, holder };
      });
    await settle(app);
    const issues: Obj[] = [];
    const observations: Obj[] = [];
    for (const { display, draw, still, holder } of scenes) {
      for (const { scene, state, sid, id: view, events } of draw()) {
        if (options.visual)
          observations.push(
            observeFrame(
              scene,
              state,
              sid || still.scene || "",
              view,
              events,
              frames.get(scene),
            ),
          );
        const { fonts, layout } = diagnostics(scene, state);
        if (minFont !== undefined)
          layout.push(
            ...visibleTextOverlaps(scene, state),
            ...smallText(scene, minFont),
          );
        for (const problem of [...fonts, ...layout])
          issues.push({
            ...problem,
            ...(view ? { view_id: view } : {}),
            page: still.page,
            scene: sid || still.scene,
            step: still.step,
          });
      }
      if (editable)
        office = officeSheet(
          holder,
          display.painted,
          frames,
          options.pptx_text === "layout",
        );
      for (const issue of display.issues)
        issues.push({
          code: issue.split(" ")[0],
          page: still.page,
          scene: still.scene,
          step: still.step,
        });
    }
    await settle(app);
    if (!print && minFont === undefined) await wait(45);
    return {
      index: first,
      office,
      width: innerWidth,
      height: innerHeight,
      count: scenes.length,
      observations,
      issues,
    };
  };
  return render;
}

// The browser process holds just this detached snapshot. Advance one frame
// at a time so a long presentation never needs every DOM tree in memory.
export async function headless(job: Job) {
  if (job.format === "movie") return prepareMovie(job);
  const frame = await prepare(job, job.diagnose ? job.minFont : undefined);
  Object.assign(window, { dzsFrame: frame });
  return frame(0);
}

export async function staticRender(id: string) {
  try {
    const job = (await window.mygo!.call("Printer.Job", id)) as Job;
    const frame = await prepare(job);
    const render = async (n: number) => {
      await notify(id, await frame(n));
    };
    const fail = () => notify(id, { error: "RENDER_FAILED" });
    Object.assign(window, {
      renderStill: (n: number) => void render(n).catch(fail),
    });
    await render(0);
  } catch {
    await notify(id, { error: "RENDER_FAILED" });
  }
}

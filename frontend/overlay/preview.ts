import { Deck, Plan, Obj } from "../engine/plan";
import { settle } from "../engine/content";
import { diagnostics, visibleTextOverlaps } from "../engine/diagnostics";
import { Surface } from "./show";
import { replay, cameraOverride } from "../engine/display";
import { call } from "../bridge";

type PreviewJob = { plan: Plan; index: number; options?: Obj };

export async function preview(id: string) {
  try {
    const job = await call<PreviewJob>("Preview", id);
    await call("Settled", id, JSON.stringify(await previewFrame(job)));
  } catch {
    await call("Settled", id, JSON.stringify({ error: "PREVIEW_FAILED" }));
  }
}
export async function previewFrame({ plan, index, options = {} }: PreviewJob) {
  try {
    const app = document.getElementById("app")!;
    const deck = new Deck(plan);
    const surface = new Surface(app, deck, options.language);
    const ms = options.position_ms ?? plan.steps[index - 1]?.durationMs ?? 0;
    const snapshot = replay(deck, index, ms, options);
    const draw = () => {
      if (options.camera) {
        const camera = { ...deck.plan.base.camera };
        for (const [k, v] of Object.entries(options.camera)) {
          if (
            !Object.hasOwn(camera, k) ||
            typeof v !== "number" ||
            !Number.isFinite(v)
          )
            throw Error("INVALID_CAMERA");
          camera[k] = v;
        }
        if (camera.zoom <= 0 || camera.perspective < 100)
          throw Error("INVALID_CAMERA");
      }
      return surface.display.draw(
        snapshot?.explore.index ?? index,
        snapshot?.positionMs ?? ms,
        snapshot?.explore,
        {
          camera: cameraOverride(
            deck,
            index,
            options,
            snapshot?.explore.local.sceneId,
          ),
        },
      );
    };
    draw();
    // An unmapped WebView2 may throttle animation frames indefinitely.
    await document.fonts.ready;
    await Promise.all(
      [...app.querySelectorAll("img")].map((img) =>
        img.decode().catch(() => {}),
      ),
    );
    surface.fit();
    const painted = draw();
    void app.offsetHeight;
    await Promise.race([
      settle(app),
      new Promise((done) => setTimeout(done, 180)),
    ]);
    const report: { bounds: Obj; layout: Obj[]; fonts: Obj[]; views: Obj } = {
      bounds: {},
      layout: [],
      fonts: [],
      views: {},
    };
    const layers: Obj[] = [],
      matches: Obj[] = [];
    for (const {
      scene,
      state,
      sid,
      id: viewId,
      left,
      top,
      scale,
      step,
      clip,
    } of painted) {
      const g = diagnostics(scene, state);
      for (const [k, v] of Object.entries(g.bounds)) {
        const [x, y, w, h] = v as number[];
        if (
          clip &&
          (x + w <= clip.x ||
            y + h <= clip.y ||
            x >= clip.x + clip.w ||
            y >= clip.y + clip.h)
        )
          continue;
        const a = clip ? Math.max(x, clip.x) : x,
          b = clip ? Math.max(y, clip.y) : y;
        const right = clip ? Math.min(x + w, clip.x + clip.w) : x + w,
          bottom = clip ? Math.min(y + h, clip.y + clip.h) : y + h;
        report.bounds[viewId ? viewId + "/" + k : k] = [
          left + a * scale,
          top + b * scale,
          (right - a) * scale,
          (bottom - b) * scale,
        ];
      }
      const tag = (v: Obj) =>
        viewId ? { ...v, view_id: viewId, scene_id: sid } : v;
      report.layout.push(
        ...g.layout.map(tag),
        ...visibleTextOverlaps(scene, state).map(tag),
      );
      for (const [order, id] of state.order.entries()) {
        const o = state.elements[id];
        if (!o || !g.bounds[id]) continue;
        layers.push(
          tag({
            id,
            order,
            depth: o.z ?? 0,
            layer: o["x-layerId"],
            plane: o["x-planeId"],
            screen_fixed: !!o["x-screenFixed"],
            continuity_id: o["x-continuityId"],
          }),
        );
      }
      const trans = scene.deck.plan.steps[step - 1]?.transition;
      if (trans?.type === "morph" && step > 0) {
        const { pairKeys } = scene.deck.boundary(step, trans);
        for (const [to, from] of pairKeys)
          matches.push(tag({ from, to, kind: "morph" }));
      }
      for (const track of scene.deck.plan.steps[step - 1]?.motion ?? []) {
        const { id, kind, targets, to, match, pairs } = track.spec;
        if (to)
          matches.push(
            tag({
              id,
              kind,
              targets,
              to,
              match,
              pairs,
              start: track.start,
              end: track.end,
            }),
          );
      }
      report.fonts.push(...g.fonts.map(tag));
      if (viewId)
        report.views[viewId] = {
          camera: state.camera,
          scene_id: sid,
          step_index: step,
        };
    }
    const local = snapshot?.explore.local;
    return {
      ...report,
      layers,
      matches,
      renderers: painted.map((p) => ({
        view_id: p.id,
        backend: p.scene.stage.dataset.backend,
        fallback: p.scene.stage.dataset.fallback,
      })),
      issues: surface.display.issues,
      state: {
        camera: painted[0]?.state.camera ?? deck.states[index].S.camera,
        step_index: local?.step ?? index,
        position_ms: snapshot?.positionMs ?? ms,
        scene_id: local?.sceneId,
        stage: local?.stageId,
        progress: local?.progress,
        mode: local?.mode,
        columns: local?.columns,
        selected: local?.selected,
        highlights: local?.highlights,
        tracking: local?.tracking,
        stack: snapshot?.explore.stack.map((f) => f.local.sceneId),
        interaction_sequence: snapshot?.explore.serial,
      },
    };
  } catch (e) {
    const code =
      e instanceof Error && /^[A-Z_]+$/.test(e.message)
        ? e.message
        : "PREVIEW_FAILED";
    return { error: code };
  }
}

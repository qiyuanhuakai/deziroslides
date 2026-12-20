import { Deck, Plan, Obj } from "../engine/plan";
import { settle } from "../engine/content";
import { diagnostics } from "../engine/diagnostics";
import { Surface } from "./show";
import { call } from "../bridge";

export async function preview(id: string) {
  try {
    const {
      plan,
      index,
      options = {},
    } = await call<{ plan: Plan; index: number; options?: Obj }>("Preview", id);
    const app = document.getElementById("app")!;
    const deck = new Deck(plan);
    const surface = new Surface(app, deck);
    const ms = options.position_ms ?? plan.steps[index - 1]?.durationMs ?? 0;
    const draw = () => {
      const frame = deck.sample(index, ms);
      if (options.camera) {
        const camera = { ...frame.state.camera };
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
        frame.state = { ...frame.state, camera };
      }
      surface.scene.draw(frame, index);
      return frame.state;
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
    const state = draw();
    void app.offsetHeight;
    await Promise.race([
      settle(app),
      new Promise((done) => setTimeout(done, 180)),
    ]);
    const report = diagnostics(surface.scene, state);
    await call(
      "Settled",
      id,
      JSON.stringify({
        ...report,
        state: { camera: state.camera, step_index: index, position_ms: ms },
      }),
    );
  } catch (e) {
    const code =
      e instanceof Error && /^[A-Z_]+$/.test(e.message)
        ? e.message
        : "PREVIEW_FAILED";
    await call("Settled", id, JSON.stringify({ error: code }));
  }
}

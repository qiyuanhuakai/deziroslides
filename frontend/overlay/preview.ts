import { Deck, Plan } from "../engine/plan";
import { settle } from "../engine/content";
import { Surface } from "./show";
import { call } from "../bridge";
export async function preview(id: string) {
  const { plan, index } = await call<{ plan: Plan; index: number }>(
    "Preview",
    id,
  );
  const app = document.getElementById("app")!;
  const surface = new Surface(app, new Deck(plan));
  surface.scene.show(index);
  // A hidden WebView2 may throttle animation frames indefinitely. Force
  // layout after fonts/images resolve and allow a compositor turn as well.
  await document.fonts.ready;
  await Promise.all(
    [...app.querySelectorAll("img")].map((img) => img.decode().catch(() => {})),
  );
  surface.fit();
  surface.scene.show(index);
  void app.offsetHeight;
  await Promise.race([
    settle(app),
    new Promise((done) => setTimeout(done, 180)),
  ]);
  await call("Settled", id);
}

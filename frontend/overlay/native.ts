import { Bridge, events } from "../generated";
import { Deck } from "../engine/plan";
import { Show } from "./show";
import type { Session } from "./protocol";
export async function native(speaker: boolean) {
  const init = (await Bridge.sync()) as unknown as Session;
  const show = new Show(new Deck(init.plan), init.prefs, speaker, (a) =>
    Bridge.input(init.state.sessionId, a as any),
  );
  let best = Infinity;
  async function probe() {
    const start = performance.now(),
      at = await Bridge.clock(),
      end = performance.now();
    if (end - start < best + 1) {
      show.offset = at - (start + end) / 2;
      best = end - start;
    }
  }
  events.playback.on((s) => {
    if (
      s.revision !== init.state.revision ||
      s.sessionId !== init.state.sessionId
    ) {
      location.reload();
      return;
    }
    show.accept(s);
  });
  await probe();
  show.accept(init.state);
  for (let i = 0; i < 3; i++) await probe();
  setInterval(probe, 3000);
}

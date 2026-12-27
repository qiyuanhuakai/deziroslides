import assert from "node:assert/strict";
import test from "node:test";
import { Movie } from "../overlay/movie";
import type { State } from "../overlay/protocol";

// No wall clock or host codec. Setting currentTime starts a seek that
// completes only when the test decoder supplies a frame.
function movieFixture(t: test.TestContext, start: string) {
  const seeks: number[] = [];
  const photo = {
    offsetWidth: 10,
    dataset: {
      movie: "clip",
      clipStart: start,
      clipEnd: "3.1",
      clipLoop: "true",
    },
    closest: () => null,
    querySelector: () => ({ style: {}, src: "" }),
    append: () => {},
  };
  const video = {
    duration: 4,
    readyState: 0,
    paused: true,
    seeking: false,
    ended: false,
    parentNode: photo,
    parentElement: photo,
    style: {},
    onloadedmetadata: () => {},
    clock: 0,
    get currentTime() {
      return this.clock;
    },
    set currentTime(v: number) {
      seeks.push(v);
      this.seeking = true;
    },
    play() {
      this.paused = false;
      return Promise.resolve();
    },
    pause() {
      this.paused = true;
    },
    load() {},
  };
  Object.defineProperty(globalThis, "document", {
    configurable: true,
    value: { createElement: () => video },
  });
  t.after(() => {
    Reflect.deleteProperty(globalThis, "document");
  });
  const movie = new Movie(
    { querySelectorAll: () => [photo] } as unknown as HTMLElement,
    { clip: { mediaType: "video/mp4", data: "" } },
    false,
    assert.fail,
    "",
  );
  const sync = (clipMs: number, clipPlaying = true) =>
    movie.apply(
      {
        clipId: "clip",
        clipMs,
        clipPlaying,
        sentAt: performance.now() + 100000,
      } as State,
      0,
    );
  sync(0);
  video.readyState = 1;
  video.onloadedmetadata();
  return { video, seeks, sync };
}
test("a slow decoder can finish the first trim seek between clock updates", (t) => {
  const { video, seeks, sync } = movieFixture(t, "0.48");
  assert.deepEqual(seeks, [0.48]);
  for (let ms = 200; ms <= 1200; ms += 200) sync(ms);
  assert.deepEqual(seeks, [0.48]);
  video.seeking = false;
  video.readyState = 2;
  video.clock = 0.48;
  sync(1200);
  assert.deepEqual(seeks, [0.48, 1.68]);
  sync(1400, false);
  sync(1400, false);
  assert.equal(seeks.length, 3);
  assert.equal(video.paused, true);
  assert.equal(seeks.at(-1), 1.88);
});
test("a short initial trim is not lost inside the playback drift tolerance", (t) => {
  const { seeks } = movieFixture(t, "0.075");
  assert.deepEqual(seeks, [0.075]);
});

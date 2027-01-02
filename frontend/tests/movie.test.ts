import assert from "node:assert/strict";
import test from "node:test";
import { Movie } from "../overlay/movie";
import type { State } from "../overlay/protocol";

// No wall clock or host codec. Setting currentTime starts a seek that
// completes only when the test decoder supplies a frame.
function movieFixture(
  t: test.TestContext,
  start: string,
  waitForMetadata = false,
) {
  const warnings: string[] = [];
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
    removeAttribute() {},
  };
  const video = {
    created: 0,
    hidden: false,
    src: "",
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
    removeAttribute(key: string) {
      if (key === "src") this.src = "";
    },
    remove() {},
  };
  Object.defineProperty(globalThis, "document", {
    configurable: true,
    value: {
      createElement: () => {
        video.created++;
        video.hidden = false;
        return video;
      },
    },
  });
  t.after(() => {
    Reflect.deleteProperty(globalThis, "document");
  });
  const movie = new Movie(
    { querySelectorAll: () => [photo] } as unknown as HTMLElement,
    { clip: { mediaType: "video/mp4", data: "" } },
    false,
    waitForMetadata ? (key) => warnings.push(key) : assert.fail,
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
  if (!waitForMetadata) {
    video.readyState = 1;
    video.onloadedmetadata();
  }
  return { video, seeks, sync, movie, warnings };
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

test("a silent decoder releases its source and permits a fresh request", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { movie, warnings, video, sync } = movieFixture(t, "0.48", true);
  t.mock.timers.tick(11000);
  assert.equal(movie.poll(true), false);
  sync(11000);
  t.mock.timers.tick(1001);
  assert.equal(movie.poll(true), true);
  assert.equal(video.hidden, true);
  assert.equal(video.src, "");
  assert.deepEqual(warnings, ["clipUnsupported"]);
  sync(12000, false);
  sync(0);
  assert.equal(video.created, 2);
  assert.equal(video.hidden, false);
  video.readyState = 1;
  video.onloadedmetadata();
  t.mock.timers.tick(15000);
  assert.deepEqual(warnings, ["clipUnsupported"]);
});
test("navigating away cancels a pending metadata deadline", (t) => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const { movie, video, warnings } = movieFixture(t, "0.1", true);
  movie.apply({ clipPlaying: false } as State, 0);
  t.mock.timers.tick(20000);
  assert.equal(movie.poll(true), false);
  assert.equal(video.src, "");
  assert.deepEqual(warnings, []);
});

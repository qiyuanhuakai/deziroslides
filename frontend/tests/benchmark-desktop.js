// Executed only by the native e2e build. Each measurement includes selecting
// a real thumbnail, the Go round trip and a paint after both render surfaces agree.
void (async () => {
  const frame = () => new Promise((resolve) => requestAnimationFrame(resolve));
  const ready = (index) => {
    const label = "Page " + (index + 1);
    const canvas = document.querySelector(".paper [data-id=marker]");
    const thumb = document.querySelector(
      ".page.active .thumbnail [data-id=marker]",
    );
    return (
      canvas?.textContent === label &&
      thumb?.textContent === label &&
      canvas.getBoundingClientRect().width > 0 &&
      thumb.getBoundingClientRect().height > 0 &&
      document.querySelectorAll(".paper .atom").length === 21 &&
      document.querySelectorAll(".page.active .thumbnail .atom").length === 21
    );
  };
  const wait = async (i) => {
    const limit = performance.now() + 6500;
    while (!ready(i)) {
      if (performance.now() > limit)
        throw Error(
          "could not confirm the canvas and thumbnail of page " + (i + 1),
        );
      await frame();
    }
    await frame();
    await frame();
    if (!ready(i)) throw Error("unstable page " + (i + 1));
  };
  await document.fonts.ready;
  await wait(0);
  const coldStartEpochMs = Date.now();
  const gl = document.createElement("canvas").getContext("webgl");
  const dbg = gl?.getExtension("WEBGL_debug_renderer_info");
  const env = {
    ratio: devicePixelRatio,
    viewport: [innerWidth, innerHeight],
    display: [screen.width, screen.height],
    agent: navigator.userAgent,
    renderer: dbg ? gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) : "unknown",
    fonts: getComputedStyle(document.querySelector(".paper [data-id=marker]"))
      .fontFamily,
    visibility: document.visibilityState,
    coldStartEpochMs,
  };
  let peakUsedJSHeapBytes = 0,
    peakThumbnailCount = 0;
  const visit = async (index) => {
    const item = document.querySelectorAll(".slide-list .page")[index];
    const start = performance.now();
    item.click();
    await wait(index);
    const ms = performance.now() - start;
    peakUsedJSHeapBytes = Math.max(
      peakUsedJSHeapBytes,
      performance.memory?.usedJSHeapSize ?? 0,
    );
    peakThumbnailCount = Math.max(
      peakThumbnailCount,
      document.querySelectorAll(".thumbnail .stage").length,
    );
    return ms;
  };
  const rounds = [];
  for (let round = 0; round < 2; round++) {
    const timings = [];
    // A full permutation ending on page 1. No selection is a no-op.
    for (let i = 1; i <= 100; i++) timings.push(await visit((i * 37) % 100));
    const sorted = [...timings].sort((a, b) => a - b);
    rounds.push({
      warmup: round === 0,
      p50Ms: sorted[49],
      p95Ms: sorted[94],
      maxMs: sorted[99],
      timings,
    });
  }
  return {
    env,
    rounds,
    peakUsedJSHeapBytes: peakUsedJSHeapBytes || null,
    peakThumbnailCount,
  };
})().then(
  (report) => (window.desktopBenchResult = JSON.stringify(report)),
  (error) =>
    (window.desktopBenchResult = JSON.stringify({ error: String(error) })),
);

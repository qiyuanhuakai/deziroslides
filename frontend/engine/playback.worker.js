// This is appended to the compiler's wasm_exec.js as a separate, inert
// asset. The only messages accepted are the official module once, then a
// ticketed, bounded JSON job. A document never supplies a module or URL.
(() => {
  let booted = false;
  let evaluate;
  const fail = (code) => self.postMessage({ failure: code });
  self.onmessage = async ({ data }) => {
    if (!booted && typeof data?.init === "string") {
      booted = true;
      try {
        const go = new self.Go();
        const raw = data.init;
        const bytes =
          typeof Uint8Array.fromBase64 === "function"
            ? Uint8Array.fromBase64(raw)
            : (() => {
                const s = atob(raw);
                const b = new Uint8Array(s.length);
                for (let i = 0; i < s.length; i++) b[i] = s.charCodeAt(i);
                return b;
              })();
        // A Blob stream in a WebKit file worker can require a second
        // opaque URL fetch. Keep the bytes local to this realm instead.
        const wasm = new ReadableStream({
          start(controller) {
            controller.enqueue(bytes);
            controller.close();
          },
        }).pipeThrough(new DecompressionStream("gzip"));
        const { instance } = await WebAssembly.instantiateStreaming(
          new Response(wasm, {
            headers: { "Content-Type": "application/wasm" },
          }),
          go.importObject,
        );
        void go.run(instance).then(
          () => fail("worker_stopped"),
          () => fail("worker_stopped"),
        );
        evaluate = self.__dzsWorker;
        delete self.__dzsWorker;
        if (typeof evaluate !== "function") throw new Error("worker_init");
        self.postMessage({ ready: true });
      } catch {
        fail("worker_init");
      }
      return;
    }
    if (
      typeof evaluate !== "function" ||
      typeof data?.job !== "string" ||
      data.job.length > 3 * 1024 * 1024 ||
      !Number.isSafeInteger(data.id)
    ) {
      fail("invalid_input");
      return;
    }
    try {
      const result = evaluate(data.job);
      self.postMessage({ id: data.id, result });
    } catch {
      fail("worker_failed");
    }
  };
})();

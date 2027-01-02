import type { Obj } from "../engine/plan";

export type Job = {
  ticket: Obj;
  definition: Obj;
  state: Obj;
  event: { name: string; value: unknown };
};
type Work = {
  key: string;
  job: Job;
  id: number;
};
type Slot = {
  worker: Worker;
  active?: Work;
  pending?: Work;
  ready: boolean;
  timeout?: number;
  obsolete?: boolean;
};

// The source is a compiler-built asset and never comes from the user's
// plan or events. The browser's own worker and WASM policies still apply.
function decodeBundle() {
  const blob = document.getElementById("dzs-lua")?.textContent;
  const split = blob?.indexOf(".") ?? -1;
  if (!blob || split <= 0) throw Error("worker_unavailable");
  const binary = atob(blob.slice(0, split));
  const source = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) source[i] = binary.charCodeAt(i);
  return {
    url: URL.createObjectURL(new Blob([source], { type: "text/javascript" })),
    module: blob.slice(split + 1),
  };
}

// At most two active jobs per presentation. Go serializes relative events
// and grants only one ticket per instance. An absolute drag can replace
// its own queued input while an obsolete job finishes under the watchdog.
export class Executor {
  private slots = new Set<Slot>();
  private next = 0;
  private queue = new Map<string, Work>();
  private idle?: number;
  private bundle?: ReturnType<typeof decodeBundle>;
  constructor(private complete: (key: string, answer: Obj) => void) {}
  submit(key: string, job: Job) {
    clearTimeout(this.idle);
    const work = { key, job, id: ++this.next };
    for (const slot of this.slots) {
      if (slot.pending?.key === key) {
        slot.pending = work;
        return;
      }
      if (slot.active?.key === key) {
        slot.obsolete = true;
        slot.pending = work;
        return;
      }
    }
    this.queue.set(key, work);
    this.pump();
  }
  cancel(key: string) {
    this.queue.delete(key);
    for (const slot of this.slots)
      if (slot.active?.key === key || slot.pending?.key === key)
        this.drop(slot);
    this.pump();
  }
  stop() {
    clearTimeout(this.idle);
    this.queue.clear();
    for (const slot of this.slots) this.drop(slot);
    if (this.bundle) URL.revokeObjectURL(this.bundle.url);
    this.bundle = undefined;
  }
  private drop(slot: Slot) {
    if (!this.slots.delete(slot)) return;
    clearTimeout(slot.timeout);
    slot.worker.onmessage =
      slot.worker.onmessageerror =
      slot.worker.onerror =
        null;
    slot.worker.terminate();
  }
  private fail(slot: Slot, failure: string) {
    if (!this.slots.has(slot)) return;
    const work = slot.pending ?? slot.active;
    this.drop(slot);
    // An obsolete worker may time out while holding a newer input. The
    // pending input hasn't run, so start it independently on a clean VM.
    if (slot.obsolete && slot.pending)
      this.queue.set(slot.pending.key, slot.pending);
    else if (work)
      this.complete(work.key, { ticket: work.job.ticket, failure });
    this.pump();
  }
  private create(work: Work) {
    const bundle = (this.bundle ??= decodeBundle());
    const worker = new Worker(bundle.url, { name: "DeziroSlides playback" });
    const slot: Slot = { worker, ready: false, pending: work };
    this.slots.add(slot);
    slot.timeout = window.setTimeout(
      () => this.fail(slot, "worker_init_timeout"),
      8000,
    );
    worker.onerror = (event) => {
      event.preventDefault();
      this.fail(slot, "worker_unavailable");
    };
    worker.onmessageerror = () => this.fail(slot, "invalid_output");
    worker.onmessage = ({ data: v }) => {
      if (!this.slots.has(slot)) return;
      if (v?.failure) {
        this.fail(slot, v.failure);
        return;
      }
      if (v?.ready === true && !slot.ready) {
        clearTimeout(slot.timeout);
        slot.ready = true;
        this.pump();
        return;
      }
      const active = slot.active;
      if (!active || v?.id !== active.id) return;
      if (typeof v.result !== "string" || v.result.length > 1024 * 1024) {
        this.fail(slot, "invalid_output");
        return;
      }
      let a: Obj;
      try {
        a = JSON.parse(v.result);
      } catch {
        this.fail(slot, "invalid_output");
        return;
      }
      // Convert malformed replies into an error on the actual pending job,
      // never a successful write to a different instance or ticket.
      if (
        !a ||
        !a.ticket ||
        Object.keys(active.job.ticket).some(
          (k) => a.ticket[k] !== active.job.ticket[k],
        )
      ) {
        this.fail(slot, "invalid_output");
        return;
      }
      const obsolete = slot.obsolete;
      clearTimeout(slot.timeout);
      slot.active = undefined;
      slot.obsolete = false;
      if (!obsolete)
        this.complete(active.key, {
          ticket: a.ticket,
          result: a.result,
          failure: a.failure,
        });
      this.pump();
    };
    try {
      worker.postMessage({ init: bundle.module });
    } catch {
      this.fail(slot, "worker_unavailable");
    }
  }
  private pump() {
    clearTimeout(this.idle);
    for (const slot of this.slots) {
      if (!slot.ready || slot.active) continue;
      const work =
        slot.pending ?? (this.queue.values().next().value as Work | undefined);
      if (!work) continue;
      this.queue.delete(work.key);
      slot.pending = undefined;
      slot.active = work;
      slot.timeout = window.setTimeout(
        () => this.fail(slot, "worker_timeout"),
        1500,
      );
      try {
        slot.worker.postMessage({ id: work.id, job: JSON.stringify(work.job) });
      } catch {
        this.fail(slot, "worker_unavailable");
      }
    }
    while (this.queue.size && this.slots.size < 2) {
      const work = this.queue.values().next().value as Work;
      this.queue.delete(work.key);
      try {
        this.create(work);
      } catch {
        queueMicrotask(() =>
          this.complete(work.key, {
            ticket: work.job.ticket,
            failure: "worker_unavailable",
          }),
        );
      }
    }
    if (
      !this.queue.size &&
      ![...this.slots].some((s) => s.active || s.pending)
    ) {
      this.idle = window.setTimeout(() => this.stop(), 30000);
    }
  }
}

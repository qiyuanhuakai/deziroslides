import type { FrameIR } from "./frameIR";
import type { Obj } from "./plan";

// One IPC in flight at a time. Dropped intermediate samples never become
// delta bases. A backwards seek or a scene change sends a full snapshot.
export class FrameStream {
  private current?: { frame: FrameIR; view: Obj };
  private sent = 0;
  private base = 0;
  private last?: FrameIR;
  private lastOrder = "";
  private published = new Map<string, string>();
  private sending = false;
  closed = false;
  constructor(
    readonly write: (text: string) => Promise<string>,
    readonly fallback: () => void,
  ) {}
  submit(frame: FrameIR, view: Obj) {
    if (this.closed) return;
    this.current = { frame, view };
    if (!this.sending) void this.drain();
  }
  private async drain() {
    this.sending = true;
    try {
      while (!this.closed && this.current) {
        const { frame, view } = this.current;
        this.current = undefined;
        const full =
          !this.last ||
          this.last.scene !== frame.scene ||
          this.last.step > frame.step;
        const hashes = new Map<string, string>(),
          order: string[] = [];
        const nodes = frame.nodes.filter((n) => {
          const raw = JSON.stringify(n);
          order.push(n.id);
          hashes.set(n.id, raw);
          return full || raw !== this.published.get(n.id);
        });
        const key = JSON.stringify(order);
        const payload = JSON.stringify({
          ...frame,
          nodes,
          view,
          order: full || key !== this.lastOrder ? order : undefined,
          base: full ? 0 : this.base,
          sequence: ++this.sent,
        });
        if ((await this.write(payload)) !== "ok") throw Error("FRAME_FALLBACK");
        this.base = this.sent;
        this.published = hashes;
        this.lastOrder = key;
        this.last = frame;
      }
    } catch {
      if (!this.closed) {
        this.closed = true;
        this.fallback();
      }
    } finally {
      this.sending = false;
    }
  }
}

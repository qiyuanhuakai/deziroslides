import type { Obj, Plan } from "./plan";
// The ABI is intentionally small. Loading, control actions and a whole
// display tick each take one call. No per-node JS callbacks enter the VM.
type Runtime = {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
};
type BinaryResponse = { json: string; bytes: Uint8Array };
type FileResponse = {
  json: string;
  media: Uint8Array<ArrayBuffer>[];
  series?: Uint8Array;
};
type Bridge = (
  command: string,
  handle: number,
  data: string | Uint8Array,
) => string | BinaryResponse | FileResponse;

// Avoid sending video and numeric columns through a second, very large
// JSON string. Keep the same data URL and structured clone representation
// for local playback, exported documents and the presenter window.
function encode(bytes: Uint8Array) {
  const native = (bytes as Uint8Array & { toBase64?: () => string }).toBase64;
  if (native) return native.call(bytes);
  // Encode whole base64 triples. Keep each spread under JS argument limits.
  const step = 3 * 8192,
    blocks: string[] = [];
  for (let i = 0; i < bytes.length; i += step)
    blocks.push(btoa(String.fromCharCode(...bytes.subarray(i, i + step))));
  return blocks.join("");
}
type OpenOptions = { binaryClips?: boolean };
function attachFile(
  plan: Plan & { series?: string },
  reply: FileResponse,
  opts?: OpenOptions,
) {
  const encoded: string[] = [];
  const clips: Blob[] = [];
  for (const a of Object.values(
    plan.document.meta["x-assets"] ?? {},
  ) as Obj[]) {
    if (typeof a.data !== "number") continue;
    const index = a.data,
      bytes = reply.media[index];
    if (!bytes?.length) throw Error("RESOURCE_MISSING");
    // A structured-cloneable Blob can be shared with the speaker. The
    // ordinary programmatic API keeps its JSON-compatible representation.
    a.data =
      opts?.binaryClips && a.mediaType === "video/mp4"
        ? (clips[index] ??= new Blob([bytes], { type: "video/mp4" }))
        : (encoded[index] ??= encode(bytes));
  }
  if (reply.series) plan.series = encode(reply.series);
}

function attachEffects(packet: import("./browser").Packet, bytes: Uint8Array) {
  if (packet.sheet) {
    const t = packet.sheet;
    const count = t.rgbaCount ?? 0;
    const end = bytes.byteLength - count * 4;
    t.data = new Float32Array(bytes.buffer, bytes.byteOffset, end / 4);
    if (count) {
      const rgba = new DataView(
        bytes.buffer,
        bytes.byteOffset + end,
        count * 4,
      );
      const colors: string[] = [];
      for (let i = 0; i < count; i++)
        colors.push(
          "#" +
            rgba
              .getUint32(i * 4)
              .toString(16)
              .padStart(8, "0"),
        );
      t.colors = colors;
      delete t.rgbaCount;
    }
  }
  if (packet.patch?.buffer) {
    const { offset, count } = packet.patch.buffer;
    packet.patch.values = new Float64Array(
      bytes.buffer,
      bytes.byteOffset + offset,
      count,
    );
  }
  if (packet.particles) {
    const { offset, count } = packet.particles;
    packet.particles.data = new Float32Array(
      bytes.buffer,
      bytes.byteOffset + offset,
      count * 9,
    );
  }
  for (const view of packet.panes ?? [])
    if (view.packet) attachEffects(view.packet, bytes);
}
const host = globalThis as typeof globalThis & {
  Go: new () => Runtime;
  __dzsGo?: Bridge;
};
let call: Bridge | undefined;
export async function initialize(source: WebAssembly.Module | Response) {
  if (call) return;
  const go = new host.Go();
  const instance =
    source instanceof WebAssembly.Module
      ? await WebAssembly.instantiate(source, go.importObject)
      : (await WebAssembly.instantiateStreaming(source, go.importObject))
          .instance;
  void go.run(instance).finally(() => {
    call = undefined;
  });
  call = host.__dzsGo;
  delete host.__dzsGo;
  if (!call) throw new Error("PLAYER_INIT_FAILED");
}
export function invoke<T>(
  cmd: string,
  handle = 0,
  input: unknown = {},
  file?: OpenOptions,
): T {
  if (!call) throw new Error("PLAYER_NOT_READY");
  const data = input instanceof Uint8Array ? input : JSON.stringify(input);
  const reply = call(cmd, handle, data);
  const out = JSON.parse(typeof reply === "string" ? reply : reply.json);
  if (out.error) throw Object.assign(new Error(out.error), out.problem);
  if (typeof reply !== "string") {
    if ("media" in reply) {
      try {
        attachFile(out.value.plan, reply, file);
      } catch (e) {
        call("release", out.value.handle, "{}");
        throw e;
      }
    } else attachEffects(out.value, reply.bytes);
  }
  return out.value as T;
}
const sessions = new WeakMap<Plan, number>();
const released = new FinalizationRegistry<number>((id) =>
  call?.("release", id, "{}"),
);
export function mount(p: Plan, prepared?: Uint8Array) {
  const active = sessions.get(p);
  if (active !== undefined) return active;
  // Media and fonts are owned by the browser, never duplicated into Go.
  const { meta } = p.document;
  const id = invoke<number>(
    "mount",
    0,
    prepared ?? {
      ...p,
      document: { ...p.document, meta: { ...meta, "x-assets": undefined } },
    },
  );
  if (prepared && prepared.byteLength > 4 << 20) invoke("loaded", id);
  sessions.set(p, id);
  released.register(p, id, p);
  return id;
}
export function forget(p: Plan, track: number) {
  const id = sessions.get(p);
  if (id !== undefined) invoke("forget", id, { track });
}
export function release(p: Plan) {
  const id = sessions.get(p);
  if (id !== undefined) {
    sessions.delete(p);
    released.unregister(p);
    invoke("release", id);
  }
}

// Go can retain small JS views until it next runs finalizers. Only the
// browser's one-shot file and transport buffers belong to us. Drop their
// backing stores as soon as the synchronous import has copied public data.
// Programmatic callers of openDocument and mount keep their original bytes.
export function releasePlaybackInput(bytes: ArrayBuffer) {
  const b = bytes as ArrayBuffer & { transfer?(size: number): ArrayBuffer };
  if (b.transfer) b.transfer(0);
  else if (typeof structuredClone === "function")
    structuredClone(null, { transfer: [b] });
}

// A locally opened document already has a validated, compiled Go session.
export function openDocument(bytes: Uint8Array, options?: OpenOptions): Plan {
  const { plan, handle } = invoke<{ plan: Plan; handle: number }>(
    "open",
    0,
    bytes,
    options,
  );
  if (bytes.byteLength > 4 << 20) invoke("loaded", handle);
  sessions.set(plan, handle);
  released.register(plan, handle, plan);
  return plan;
}

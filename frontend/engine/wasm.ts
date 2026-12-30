import type { Plan } from "./plan";
// The ABI is intentionally small. Loading, control actions and a whole
// display tick each take one call. No per-node JS callbacks enter the VM.
type Runtime = {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
};
type BinaryResponse = { json: string; bytes: Uint8Array };
type Bridge = (
  command: string,
  handle: number,
  data: string | Uint8Array,
) => string | BinaryResponse;
function attachEffects(packet: import("./browser").Packet, bytes: Uint8Array) {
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
export function invoke<T>(cmd: string, handle = 0, input: unknown = {}): T {
  if (!call) throw new Error("PLAYER_NOT_READY");
  const data = input instanceof Uint8Array ? input : JSON.stringify(input);
  const reply = call(cmd, handle, data);
  const out = JSON.parse(typeof reply === "string" ? reply : reply.json);
  if (typeof reply !== "string") attachEffects(out.value, reply.bytes);
  if (out.error) throw Object.assign(new Error(out.error), out.problem);
  return out.value as T;
}
const sessions = new WeakMap<Plan, number>();
const released = new FinalizationRegistry<number>((id) =>
  call?.("release", id, "{}"),
);
export function mount(p: Plan) {
  const active = sessions.get(p);
  if (active !== undefined) return active;
  // Media and fonts are owned by the browser, never duplicated into Go.
  const { meta } = p.document;
  const id = invoke<number>("mount", 0, {
    ...p,
    document: { ...p.document, meta: { ...meta, "x-assets": undefined } },
  });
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

// A locally opened document already has a validated, compiled Go session.
export function openDocument(bytes: Uint8Array): Plan {
  const { plan, handle } = invoke<{ plan: Plan; handle: number }>(
    "open",
    0,
    bytes,
  );
  sessions.set(plan, handle);
  released.register(plan, handle, plan);
  return plan;
}

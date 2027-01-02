import "./generated/wasm_exec.js";
import { decodeBytes } from "./engine/base64";
import { initialize, mount, releasePlaybackInput } from "./engine/wasm";
import type { Presentation } from "./overlay/local";
import type { Obj, Plan } from "./engine/plan";

// Keep the compressed module out of executable JS. The self-contained page
// can load over file:// with no fetch, server, file API or internet access.
export async function boot() {
  const data = document.getElementById("dzs-wasm");
  if (!data) throw Error("MISSING_DZS_MODULE");
  const encoded = data.textContent!.trim();
  data.remove();
  const stream = inflate(encoded);
  await initialize(
    new Response(stream, { headers: { "Content-Type": "application/wasm" } }),
  );
}

function inflate(encoded: string) {
  const bytes = decodeBytes(encoded);
  return new Blob([bytes])
    .stream()
    .pipeThrough(new DecompressionStream("gzip"));
}

// Keep a single typed input for the Go bridge. The browser only parses
// the small UI projection, never millions of trajectory coordinates.
export async function embeddedPresentation(
  slot: HTMLElement,
  ready: Promise<void>,
): Promise<Presentation> {
  const data = JSON.parse(slot.textContent!) as Presentation & {
    packedPlan?: string;
    planBytes?: number;
    assets?: Obj;
  };
  if (data.packedPlan === undefined) {
    await ready;
    return data;
  }
  const size = data.planBytes!;
  if (
    !Number.isSafeInteger(size) ||
    size < 8 ||
    size > 256 * 1024 * 1024 ||
    typeof data.packedPlan !== "string"
  )
    throw Error("INVALID_PACKED_PLAN");
  const reader = inflate(data.packedPlan).getReader();
  delete data.packedPlan;
  slot.textContent = "";
  const bytes = new Uint8Array(size);
  let used = 0;
  try {
    while (true) {
      const { done, value } = await reader.read();
      if (done) break;
      if (value.length > size - used) throw Error("INVALID_PACKED_PLAN");
      bytes.set(value, used);
      used += value.length;
    }
  } finally {
    await reader.cancel().catch(() => {});
  }
  const view = new DataView(bytes.buffer);
  const end = 8 + view.getUint32(4, true);
  if (
    used !== size ||
    view.getUint32(0) !== 0x445a5031 ||
    end > size ||
    end === 8
  )
    throw Error("INVALID_PACKED_PLAN");
  const plan = JSON.parse(
    new TextDecoder("utf-8", { fatal: true }).decode(bytes.subarray(8, end)),
  ) as Plan;
  if (data.assets) plan.document.meta["x-assets"] = data.assets;
  delete data.assets;
  await ready;
  try {
    mount(plan, bytes);
  } finally {
    releasePlaybackInput(bytes.buffer);
  }
  data.plan = plan;
  return data;
}

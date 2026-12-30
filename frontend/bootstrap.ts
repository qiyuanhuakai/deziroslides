import "./generated/wasm_exec.js";
import { initialize } from "./engine/wasm";

// Keep the compressed module out of executable JS. The self-contained page
// can load over file:// with no fetch, server, file API or internet access.
export async function boot() {
  const data = document.getElementById("dzs-wasm");
  if (!data) throw Error("MISSING_DZS_MODULE");
  const encoded = data.textContent!.trim();
  data.remove();
  const decode = (
    Uint8Array as unknown as {
      fromBase64?(text: string): Uint8Array<ArrayBuffer>;
    }
  ).fromBase64;
  const bytes = decode ? decode.call(Uint8Array, encoded) : unpack(encoded);
  const stream = new Blob([bytes])
    .stream()
    .pipeThrough(new DecompressionStream("gzip"));
  await initialize(
    new Response(stream, { headers: { "Content-Type": "application/wasm" } }),
  );
}
function unpack(encoded: string) {
  const binary = atob(encoded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

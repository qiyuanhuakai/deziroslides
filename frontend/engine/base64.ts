// Browser-only binary input for compressed plans, WASM and media.
export function decodeBytes(encoded: string) {
  const decode = (
    Uint8Array as unknown as {
      fromBase64?(text: string): Uint8Array<ArrayBuffer>;
    }
  ).fromBase64;
  return decode ? decode.call(Uint8Array, encoded) : unpack(encoded);
}
function unpack(encoded: string) {
  const binary = atob(encoded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
}

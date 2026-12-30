// Exercise the exact same WASM artifact as the offline player in Node.
import "../generated/wasm_exec.js";
import { readFileSync } from "node:fs";
import { initialize } from "../engine/wasm";
await initialize(
  new WebAssembly.Module(
    Uint8Array.from(
      readFileSync(new URL("../generated/dzs-player.wasm", import.meta.url)),
    ),
  ),
);

// The general-purpose player accepts archive bytes. Only it needs to carry
// the document validator, migration, decompression and compiler packages.
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";
const src = new URL("../internal/exporter/player.html", import.meta.url);
const out = new URL("../build/player/", import.meta.url);
const module = readFileSync(
  new URL("../frontend/generated/dzs-player.gz.txt", import.meta.url),
  "ascii",
);
const worker = readFileSync(
  new URL("../internal/exporter/worker.bundle", import.meta.url),
  "ascii",
);
// Libraries can contain markup as JS string literals. Only the actual
// document footer (after every script) can receive an inert asset.
const source = readFileSync(src, "utf8").replace(
  "object-src 'none'",
  "worker-src blob:; object-src 'none'",
);
const tail = source.lastIndexOf("</body>");
if (
  tail < source.lastIndexOf("</script>") ||
  !/^<\/body>\s*<\/html>\s*$/.test(source.slice(tail)) ||
  !source.includes("worker-src blob:;") ||
  !worker.startsWith('<script type="application/octet-stream" id="dzs-lua">')
)
  throw Error("Missing player worker or invalid footer");
const html = source.slice(0, tail) + worker + source.slice(tail);
const marker = "DEZIRO_DATA_GOES_HERE";
const start = '<script type="application/octet-stream" id="dzs-wasm">';
const pos = html.indexOf(start) + start.length;
const end = html.indexOf("</script>", pos);
if (pos < start.length || end < pos || html.split(marker).length !== 2)
  throw Error("Invalid player template");
mkdirSync(out, { recursive: true });
writeFileSync(
  new URL("DeziroSlides.html", out),
  (html.slice(0, pos) + module + html.slice(end)).replace(marker, "null"),
);

// The general-purpose player accepts archive bytes. Only it needs to carry
// the document validator, migration, decompression and compiler packages.
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";
const src = new URL("../internal/exporter/player.html", import.meta.url);
const out = new URL("../build/player/", import.meta.url);
const module = readFileSync(
  new URL("../frontend/generated/dzs-player.gz.txt", import.meta.url),
  "ascii",
);
const html = readFileSync(src, "utf8");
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

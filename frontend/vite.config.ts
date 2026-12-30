import { readFileSync } from "node:fs";
import { defineConfig, type Plugin } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";

// The exported player travels without its desktop distribution. Keep these
// notices inert and separate from the presentation's own authored content.
function playerLicenses(): Plugin {
  return {
    name: "deziroslides-player-notices",
    transformIndexHtml: {
      order: "post",
      handler(html) {
        const text = ["LICENSE", "THIRD_PARTY_NOTICES.txt"]
          .map((name) =>
            readFileSync(new URL("../" + name, import.meta.url), "utf8"),
          )
          .join("\n\n")
          .replaceAll("&", "&amp;")
          .replaceAll("<", "&lt;");
        const end = html.lastIndexOf("</body>");
        if (end < 0) throw new Error("Missing HTML player body");
        return (
          html.slice(0, end) +
          '<template id="deziroslides-player-licenses">' +
          text +
          "</template>" +
          html.slice(end)
        );
      },
    },
  };
}
// Inject inert data after Vite finishes inlining. The desktop verifier
// borrows these same bytes from the exported template at serve time.
function moduleData(name: string): Plugin {
  return {
    name: "deziroslides-wasm",
    transformIndexHtml: {
      order: "post",
      handler(html) {
        const code = readFileSync(
          new URL("./generated/" + name + ".gz.txt", import.meta.url),
          "ascii",
        );
        if (!code.startsWith("H4sI")) throw Error("Invalid compressed player");
        return html.replace(
          "<body>",
          '<body><script type="application/octet-stream" id="dzs-wasm">' +
            code +
            "</script>",
        );
      },
    },
  };
}

// Keep the retired evaluator as a conformance reference only. A type-only
// dependency is fine, but code from it must never ship in either target.
function guardRuntime(): Plugin {
  return {
    name: "deziroslides-compiled-player",
    apply: "build",
    renderChunk(_, chunk) {
      for (const [file, v] of Object.entries(chunk.modules)) {
        if (!v.renderedLength) continue;
        const id = file.replaceAll("\\", "/");
        if (
          /\/(?:tests\/|engine\/(?:native\w+|plan|frameIR|journey|live|dynamics|expressions?|chart|layout|constraints?|project|matrix|formula|motion\/(?:evaluate|data))\.ts$|node_modules\/(?:@dagrejs|d3-force|animejs|katex|perfect-arrows|tex2typst)\/)/.test(
            id,
          )
        )
          this.error("Unexpected legacy playback dependency: " + id);
      }
    },
  };
}

export default defineConfig(({ mode, command }) => {
  const player = mode === "player";
  return {
    base: "./",
    plugins: [
      guardRuntime(),
      ...(player
        ? [viteSingleFile(), playerLicenses(), moduleData("dzs-compiled")]
        : command === "serve"
          ? [moduleData("dzs-player")]
          : []),
    ],
    build: {
      target: "es2022",
      outDir: player ? "../internal/exporter" : "dist",
      emptyOutDir: !player,
      assetsInlineLimit: player ? 1e8 : 4096,
      rollupOptions: { input: player ? "player.html" : "index.html" },
    },
  };
});

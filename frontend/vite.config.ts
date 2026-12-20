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
export default defineConfig(({ mode }) => {
  const player = mode === "player";
  return {
    base: "./",
    plugins: player ? [viteSingleFile(), playerLicenses()] : [],
    build: {
      target: "es2022",
      outDir: player ? "../internal/exporter" : "dist",
      emptyOutDir: !player,
      assetsInlineLimit: player ? 1e8 : 4096,
      rollupOptions: { input: player ? "player.html" : "index.html" },
    },
  };
});

import { defineConfig } from "vite";
import { viteSingleFile } from "vite-plugin-singlefile";
export default defineConfig(({ mode }) => {
  const player = mode === "player";
  return {
    base: "./",
    plugins: player ? [viteSingleFile()] : [],
    build: {
      target: "es2022",
      outDir: player ? "../internal/exporter" : "dist",
      emptyOutDir: !player,
      assetsInlineLimit: player ? 1e8 : 4096,
      rollupOptions: { input: player ? "player.html" : "index.html" },
    },
  };
});

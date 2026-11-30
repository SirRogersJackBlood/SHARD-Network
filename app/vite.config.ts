import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Served from /SHARD-Network/app/ on GitHub Pages, so every asset path is relative.
export default defineConfig({
  base: "./",
  plugins: [react()],
  build: { outDir: "dist", emptyOutDir: true, sourcemap: false },
});

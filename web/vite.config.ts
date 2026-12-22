import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  base: "./",
  // Dashboard artwork is stored at the repository root and referenced by CSS.
  // Allow the repository root during Vite development/E2E runs.
  server: { fs: { allow: [".."] } },
  build: {
    outDir: "../internal/webui/dist",
    emptyOutDir: true,
    sourcemap: false,
  },
});

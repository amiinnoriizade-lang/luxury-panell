import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  base: "./",
  // Allow the repository root during Vite development/E2E runs.
  server: { fs: { allow: [".."] } },
  build: {
    outDir: "../internal/webui/dist",
    emptyOutDir: true,
    sourcemap: false,
    // Build the isolated visual preview as a second HTML entry.
    rollupOptions: {
      input: ["index.html", "demo.html"],
    },
  },
});

import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The frontend is served by the Go server from the same origin, so the
// development server proxies the API to it. Everything is bundled from
// node_modules, no external CDN is used.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8080",
        changeOrigin: false,
      },
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    target: "es2022",
    // Three.js and the renderer are split into their own chunks so that
    // the pages without a 3D scene do not have to load them.
    rollupOptions: {
      output: {
        manualChunks: {
          three: ["three"],
          r3f: ["@react-three/fiber"],
        },
      },
    },
  },
});

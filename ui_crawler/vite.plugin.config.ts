import { resolve } from "node:path";
import { defineConfig } from "vite";

// Separate entry and build config: no standalone proxy, .env or public files.
export default defineConfig({
  envDir: false,
  publicDir: false,
  resolve: { alias: { "@": resolve(__dirname, "src") } },
  define: { "process.env.NODE_ENV": JSON.stringify("production") },
  build: {
    outDir: resolve(__dirname, "../deploy/0001_platform/dist"),
    emptyOutDir: false,
    lib: {
      entry: resolve(__dirname, "src/plugin.tsx"),
      name: "MediaCrawler",
      fileName: () => "media-crawler.js",
      formats: ["iife"],
    },
    rollupOptions: {
      external: ["react", "react-dom", "react/jsx-runtime"],
      output: {
        inlineDynamicImports: true,
        globals: {
          react: "window.tos.React",
          "react-dom": "window.tos.ReactDOM",
          "react/jsx-runtime": "window.tos.ReactJSXRuntime",
        },
      },
    },
  },
});

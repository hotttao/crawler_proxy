import { resolve } from "node:path";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv, type ProxyOptions } from "vite";

// These variables are read by the local Node process, never exposed with VITE_.
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), "");
  const identity = new URL(
    env.MEDIA_AGENT_URL || "http://mini-001.local:18080",
  );
  const token = env.MEDIA_AGENT_API_TOKEN || "";
  const crawler = env.CRAWLER_PROXY_URL || "http://127.0.0.1:8021";
  const identityTarget = env.MEDIA_AGENT_DIAL_ADDRESS
    ? `${identity.protocol}//${env.MEDIA_AGENT_DIAL_ADDRESS}`
    : identity.origin;
  const authHeader = (options: ProxyOptions, host?: string): ProxyOptions => ({
    ...options,
    configure(proxy) {
      proxy.on("proxyReq", (request) => {
        if (host) request.setHeader("Host", host);
        if (token) request.setHeader("Authorization", `Bearer ${token}`);
      });
    },
  });
  const proxy = {
    "^/api/auth/me(?:\\?.*)?$": authHeader(
      { target: identityTarget, changeOrigin: true },
      identity.host,
    ),
    "/crawler-api": authHeader({
      target: crawler,
      changeOrigin: true,
      rewrite: (path) => path.replace(/^\/crawler-api/, ""),
    }),
  };
  return {
    plugins: [react()],
    resolve: { alias: { "@": resolve(__dirname, "./src") } },
    server: { host: "127.0.0.1", port: 8022, strictPort: true, proxy },
    preview: { host: "127.0.0.1", port: 8022, strictPort: true, proxy },
    build: { outDir: "dist/standalone" },
  };
});

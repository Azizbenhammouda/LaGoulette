import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";

// In development every backend call goes through the API gateway, exactly like
// the nginx container does in Docker. Override with GATEWAY_URL if needed.
const gateway = process.env.GATEWAY_URL || "http://localhost:8080";
const proxied = ["/api", "/graphql", "/soap", "/workflow", "/healthz"];

export default defineConfig({
  plugins: [vue()],
  server: {
    port: 5173,
    proxy: Object.fromEntries(
      proxied.map((prefix) => [prefix, { target: gateway, changeOrigin: true }]),
    ),
  },
});

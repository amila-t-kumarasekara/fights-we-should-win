import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In dev, the Go API runs on :8080 and Vite proxies /api and /mcp to it.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      "/api": "http://localhost:8080",
      "/mcp": "http://localhost:8080",
    },
  },
});

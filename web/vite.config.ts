import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  server: {
    // Only used by `npm run dev` (Vite's dev server on :5173). Under
    // Compose, nginx does this same job — see web/nginx.conf. Lets a
    // reviewer run the frontend against a locally-running `api` (port 8080)
    // without Docker for the web service.
    proxy: {
      "/api": "http://localhost:8080",
    },
  },
  test: {
    environment: "jsdom",
    setupFiles: ["./src/test/setup.ts"],
    globals: false,
    css: false,
  },
});

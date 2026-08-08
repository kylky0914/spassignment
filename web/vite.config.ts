import { defineConfig } from "vitest/config";
import react from "@vitejs/plugin-react";

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
  build: {
    // Vite's default is `assets`, which collides with this application's own
    // /assets/{assetId} route. nginx serves the SPA with
    // `try_files $uri $uri/ /index.html` (web/nginx.conf), so a request for
    // the bare path /assets matches the real dist/assets/ directory via
    // `$uri/` and is 301'd to /assets/ before React Router ever runs —
    // confirmed with `curl -I`. Deeper paths like /assets/SS-001 do not
    // collide, since no such file exists, but a route family where the index
    // 301s and its children do not is a trap for whoever touches it next.
    //
    // Renaming the build output frees the route namespace for the
    // application, which is the one that has to match the URL the spec
    // requires. Nothing links to the bundle paths by name — index.html is
    // generated with whatever this is set to.
    assetsDir: "static",
  },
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

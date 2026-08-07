import { http, HttpResponse } from "msw";

// Default handlers shared by every component test. Mirrors the real
// contract (api/internal/httpapi/health.go): 200 {"status":"ok"}. Individual
// tests override with `server.use(...)` when they need a different
// response — see src/App.test.tsx for the smoke test's override, which
// proves MSW is actually intercepting rather than the app rendering a
// hardcoded string.
export const handlers = [
  http.get("/api/health", () => HttpResponse.json({ status: "ok" })),
];

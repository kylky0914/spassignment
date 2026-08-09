import { http, HttpResponse } from "msw";

// Default handlers shared by every component test. Mirrors the real
// contract (api/internal/httpapi/health.go): 200 {"status":"ok"}. Individual
// tests override with `server.use(...)` when they need a different
// response — see src/App.test.tsx for the smoke test's override, which
// proves MSW is actually intercepting rather than the app rendering a
// hardcoded string.
//
// The imports default mirrors api/internal/httpapi/imports.go's success
// shape with nothing rejected, so a test that does not care about the
// upload outcome does not have to override it just to avoid MSW's
// onUnhandledRequest: "error" failing the test.
export const handlers = [
  http.get("/api/health", () => HttpResponse.json({ status: "ok" })),
  http.post("/api/imports", () =>
    HttpResponse.json({
      importId: "imp_test0000000000",
      totalRows: 0,
      importedCount: 0,
      insertedCount: 0,
      updatedCount: 0,
      unchangedCount: 0,
      rejectedCount: 0,
      directRejectedCount: 0,
      cascadeRejectedCount: 0,
      committed: true,
      rejections: { items: [] },
    }),
  ),
  http.post("/api/reset", () => HttpResponse.json({ reset: true })),
  // Empty-tree defaults for the lazy explorer (ticket 09,
  // api/internal/httpapi/assets.go). Individual tests override with
  // server.use(...) for anything with actual nodes — see
  // src/components/AssetTree.test.tsx.
  http.get("/api/assets/roots", () => HttpResponse.json({ items: [] })),
  http.get("/api/assets/:id/children", () => HttpResponse.json({ items: [] })),
];

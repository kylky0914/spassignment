import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterAll, afterEach, beforeAll } from "vitest";
import { server } from "../mocks/server";

// onUnhandledRequest: "error" so an unmocked request fails the test loudly
// instead of silently passing — per .claude/skills/react-testing.
beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

// React Testing Library normally registers this cleanup automatically, but
// only when it can see a global `afterEach` — vite.config.ts sets
// `test.globals: false`, so that auto-detection never fires. Without it,
// every render in a test file after the first leaks its DOM into the next
// test (invisible with one test per file, which is all that existed before
// ticket 04's multi-test HomePage.test.tsx surfaced it).
afterEach(() => cleanup());

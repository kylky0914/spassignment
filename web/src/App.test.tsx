import { describe, expect, it } from "vitest";
import { http, HttpResponse } from "msw";
import { screen } from "@testing-library/react";
import { App } from "./App";
import { server } from "./mocks/server";
import { renderWithProviders } from "./test/test-utils";

describe("App", () => {
  it("renders data that came from the mocked /api/health response", async () => {
    // Override the default handler with a sentinel value the app could not
    // produce any other way (not hardcoded, not the same string the real
    // API returns). If this text appears, MSW intercepted the request and
    // the component rendered what the network layer gave it — not a
    // hardcoded heading, which is the point of this test.
    const sentinel = "mocked-status-7f3a";
    server.use(
      http.get("/api/health", () => HttpResponse.json({ status: sentinel })),
    );

    renderWithProviders(<App />);

    expect(await screen.findByText(`API status: ${sentinel}`)).toBeInTheDocument();
  });
});

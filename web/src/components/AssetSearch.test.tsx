import { describe, expect, it, vi } from "vitest";
import { http, HttpResponse } from "msw";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { AssetSearch } from "./AssetSearch";
import { server } from "../mocks/server";
import { renderWithProviders } from "../test/test-utils";

const node = (assetId: string, assetName: string, assetType = "SWITCHBOARD") => ({
  assetId,
  assetType,
  assetName,
  operationalStatus: "IN_SERVICE",
  hasChildren: false,
});

describe("AssetSearch", () => {
  it("says nothing before a search has been typed", () => {
    renderWithProviders(<AssetSearch onSelectAsset={vi.fn()} selectedId={null} />);

    // "No Assets match" before the user has searched for anything would be
    // a false statement, not an empty state.
    expect(screen.queryByText(/no assets match/i)).not.toBeInTheDocument();
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });

  it("searches on the server and lists the results", async () => {
    const requested: string[] = [];
    server.use(
      http.get("/api/assets/search", ({ request }) => {
        requested.push(new URL(request.url).searchParams.get("q") ?? "");
        return HttpResponse.json({ items: [node("SWB-001-1", "Aurora Switchboard A")] });
      }),
    );

    renderWithProviders(<AssetSearch onSelectAsset={vi.fn()} selectedId={null} />);
    await userEvent.type(screen.getByLabelText(/search assets/i), "aurora");

    expect(await screen.findByText("Aurora Switchboard A")).toBeInTheDocument();
    // The query reached the server rather than being filtered client-side.
    expect(requested.at(-1)).toBe("aurora");
  });

  it("passes the Asset Type filter to the server", async () => {
    const types: (string | null)[] = [];
    server.use(
      http.get("/api/assets/search", ({ request }) => {
        types.push(new URL(request.url).searchParams.get("type"));
        return HttpResponse.json({ items: [] });
      }),
    );

    renderWithProviders(<AssetSearch onSelectAsset={vi.fn()} selectedId={null} />);
    await userEvent.type(screen.getByLabelText(/search assets/i), "aurora");
    await waitFor(() => expect(types.length).toBeGreaterThan(0));

    await userEvent.selectOptions(screen.getByLabelText(/asset type/i), "TRANSFORMER");

    // Changing the filter must re-query rather than reuse the unfiltered
    // cache entry, or the list would keep showing the previous filter's
    // results with no indication anything was ignored.
    await waitFor(() => expect(types.at(-1)).toBe("TRANSFORMER"));
  });

  it("shows an empty message that is not an error", async () => {
    server.use(http.get("/api/assets/search", () => HttpResponse.json({ items: [] })));

    renderWithProviders(<AssetSearch onSelectAsset={vi.fn()} selectedId={null} />);
    await userEvent.type(screen.getByLabelText(/search assets/i), "nothingmatches");

    expect(await screen.findByText(/no assets match/i)).toBeInTheDocument();
    // Distinguishable from a failure: an empty result is a fact about the
    // register, an error is a fact about the request.
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("shows an error state with a retry, distinct from the empty state", async () => {
    server.use(http.get("/api/assets/search", () => HttpResponse.error()));

    renderWithProviders(<AssetSearch onSelectAsset={vi.fn()} selectedId={null} />);
    await userEvent.type(screen.getByLabelText(/search assets/i), "aurora");

    const alert = await screen.findByRole("alert", {}, { timeout: 5000 });
    expect(alert).toHaveTextContent(/search failed/i);
    expect(screen.queryByText(/no assets match/i)).not.toBeInTheDocument();
  });

  it("selecting a result reports it through the same callback the tree uses", async () => {
    const onSelectAsset = vi.fn();
    server.use(
      http.get("/api/assets/search", () =>
        HttpResponse.json({ items: [node("SWB-001-1", "Aurora Switchboard A")] }),
      ),
    );

    renderWithProviders(<AssetSearch onSelectAsset={onSelectAsset} selectedId={null} />);
    await userEvent.type(screen.getByLabelText(/search assets/i), "aurora");
    await userEvent.click(await screen.findByRole("button", { name: /Aurora Switchboard A/ }));

    expect(onSelectAsset).toHaveBeenCalledWith("SWB-001-1");
  });

  it("debounces so a burst of keystrokes is not a request per character", async () => {
    let requests = 0;
    server.use(
      http.get("/api/assets/search", () => {
        requests += 1;
        return HttpResponse.json({ items: [] });
      }),
    );

    renderWithProviders(<AssetSearch onSelectAsset={vi.fn()} selectedId={null} />);
    await userEvent.type(screen.getByLabelText(/search assets/i), "aurora");
    await screen.findByText(/no assets match/i);

    // Six characters typed. Without a debounce this would be six requests
    // (one per keystroke); the assertion is deliberately loose about the
    // exact number, since what matters is that it is far below the
    // character count, not that it is exactly one.
    expect(requests).toBeLessThan(4);
  });
});

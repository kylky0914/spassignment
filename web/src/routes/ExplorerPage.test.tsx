import { describe, expect, it } from "vitest";
import { http, HttpResponse } from "msw";
import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Route, Routes } from "react-router";
import { ExplorerPage } from "./ExplorerPage";
import { server } from "../mocks/server";
import { renderWithProviders } from "../test/test-utils";

const node = (assetId: string, assetName: string, assetType: string, hasChildren: boolean) => ({
  assetId,
  assetType,
  assetName,
  operationalStatus: "IN_SERVICE",
  hasChildren,
});

/**
 * A three-level register: SS-1 → SWB-1 → PNL-1, plus a second root SS-2
 * whose branch must stay closed.
 */
function mockRegister() {
  server.use(
    http.get("/api/assets/roots", () =>
      HttpResponse.json({
        items: [node("SS-1", "Root One", "SUBSTATION", true), node("SS-2", "Root Two", "SUBSTATION", true)],
      }),
    ),
    http.get("/api/assets/SS-1/children", () =>
      HttpResponse.json({ items: [node("SWB-1", "Board One", "SWITCHBOARD", true)] }),
    ),
    http.get("/api/assets/SS-2/children", () =>
      HttpResponse.json({ items: [node("SWB-2", "Board Two", "SWITCHBOARD", false)] }),
    ),
    http.get("/api/assets/SWB-1/children", () =>
      HttpResponse.json({ items: [node("PNL-1", "Panel One", "SWITCHBOARD_PANEL", false)] }),
    ),
    http.get("/api/assets/PNL-1/ancestors", () =>
      HttpResponse.json({
        items: [node("SS-1", "Root One", "SUBSTATION", true), node("SWB-1", "Board One", "SWITCHBOARD", true)],
      }),
    ),
    http.get("/api/assets/SS-1/ancestors", () => HttpResponse.json({ items: [] })),
    http.get("/api/assets/PNL-1", () =>
      HttpResponse.json({ ...node("PNL-1", "Panel One", "SWITCHBOARD_PANEL", false), descendantCounts: {} }),
    ),
    http.get("/api/assets/SS-1", () =>
      HttpResponse.json({ ...node("SS-1", "Root One", "SUBSTATION", true), descendantCounts: {} }),
    ),
  );
}

function renderAt(path: string) {
  return renderWithProviders(
    <Routes>
      <Route path="/assets" element={<ExplorerPage />} />
      <Route path="/assets/:assetId" element={<ExplorerPage />} />
    </Routes>,
    { route: path },
  );
}

describe("ExplorerPage deep links", () => {
  it("expands the tree to reveal the Asset the route names", async () => {
    mockRegister();

    // This is the pasted-link and the browser-refresh case: the app starts
    // cold on a deep route with no prior interaction, and the branches above
    // the selection must already be open.
    renderAt("/assets/PNL-1");

    // Awaited on a tree row rather than on the name text: "Panel One" is
    // also the details panel's heading, so matching text alone resolves
    // before the tree has expanded and the assertion below races.
    await waitFor(() => {
      const ids = screen.getAllByRole("treeitem").map((item) => item.dataset.assetId);
      expect(ids).toContain("SWB-1");
      expect(ids).toContain("PNL-1");
    });

    // The unrelated root's branch must not have been opened.
    expect(
      screen.getAllByRole("treeitem").map((item) => item.dataset.assetId),
    ).not.toContain("SWB-2");
  });

  it("marks the Asset the route names as selected", async () => {
    mockRegister();
    renderAt("/assets/PNL-1");

    await waitFor(() => {
      const selected = screen
        .getAllByRole("treeitem")
        .filter((item) => item.getAttribute("aria-selected") === "true");
      expect(selected).toHaveLength(1);
      expect(selected[0].dataset.assetId).toBe("PNL-1");
    });
  });

  it("will not let an ancestor of the selection be collapsed", async () => {
    mockRegister();
    renderAt("/assets/PNL-1");

    await waitFor(() =>
      expect(
        screen.getAllByRole("treeitem").map((item) => item.dataset.assetId),
      ).toContain("PNL-1"),
    );

    // SWB-1 is an ancestor of the selection. Collapsing it would hide
    // PNL-1, which is the one thing the route promised to show — so the
    // control may be activated, and the branch stays open.
    const boardRow = screen
      .getAllByRole("treeitem")
      .find((item) => item.dataset.assetId === "SWB-1");
    const disclosure = boardRow!.querySelector("button");
    await userEvent.click(disclosure!);

    expect(
      screen.getAllByRole("treeitem").map((item) => item.dataset.assetId),
    ).toContain("PNL-1");
    expect(boardRow).toHaveAttribute("aria-expanded", "true");
  });

  it("shows a not-found state for an Asset that does not exist", async () => {
    mockRegister();
    server.use(
      http.get("/api/assets/GONE/ancestors", () =>
        HttpResponse.json({ error: { code: "asset_not_found", message: "asset \"GONE\" does not exist" } }, { status: 404 }),
      ),
    );

    renderAt("/assets/GONE");

    const alert = await screen.findByRole("alert", {}, { timeout: 5000 });
    expect(alert).toHaveTextContent(/no asset with id/i);
    // A stale link must not read as an empty register — the roots are still
    // listed behind the message.
    expect(screen.getByText("Root One")).toBeInTheDocument();
  });

  it("does not call the ancestors endpoint when a root is selected directly from the roots list", async () => {
    mockRegister();
    let ancestorsCalls = 0;
    server.use(
      http.get("/api/assets/SS-2/ancestors", () => {
        ancestorsCalls++;
        return HttpResponse.json({ items: [] });
      }),
      http.get("/api/assets/SS-2", () =>
        HttpResponse.json({ ...node("SS-2", "Root Two", "SUBSTATION", true), descendantCounts: {} }),
      ),
    );

    renderAt("/assets");

    // Root Two is already known from the roots list this render depends on
    // — its ancestor chain is knowably empty without asking the API.
    await userEvent.click(await screen.findByText("Root Two"));

    await waitFor(() => {
      const selected = screen
        .getAllByRole("treeitem")
        .filter((item) => item.getAttribute("aria-selected") === "true");
      expect(selected[0]?.dataset.assetId).toBe("SS-2");
    });

    expect(ancestorsCalls).toBe(0);
  });

  it("keeps manually expanded branches open when the selection changes", async () => {
    mockRegister();
    renderAt("/assets/SS-1");

    // Scoped to the tree row rather than matching "Root One" as text: that
    // string is also the details panel's heading once SS-1's own detail
    // loads, and matching on text alone is ambiguous the moment both are
    // on screen together.
    await waitFor(() =>
      expect(
        screen.getAllByRole("treeitem").map((item) => item.dataset.assetId),
      ).toContain("SS-1"),
    );

    // Open SS-2's branch by hand. It is not an ancestor of anything
    // selected, so only userToggledIds keeps it open.
    const rootTwo = screen
      .getAllByRole("treeitem")
      .find((item) => item.dataset.assetId === "SS-2");
    await userEvent.click(rootTwo!.querySelector("button")!);
    await waitFor(() =>
      expect(
        screen.getAllByRole("treeitem").map((item) => item.dataset.assetId),
      ).toContain("SWB-2"),
    );

    // Navigate to a different Asset entirely. Scoped to the tree row: the
    // selected Asset's name is also the details panel heading, so matching
    // on text alone is ambiguous.
    const rootOneRow = screen
      .getAllByRole("treeitem")
      .find((item) => item.dataset.assetId === "SS-1");
    await userEvent.click(rootOneRow!);

    // Manual exploration survives the navigation; re-deriving expansion
    // from ancestors alone would have closed it.
    expect(
      screen.getAllByRole("treeitem").map((item) => item.dataset.assetId),
    ).toContain("SWB-2");
  });
});

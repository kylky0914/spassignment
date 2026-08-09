import { describe, expect, it } from "vitest";
import { http, HttpResponse, delay } from "msw";
import userEvent from "@testing-library/user-event";
import { AssetTree } from "./AssetTree";
import { server } from "../mocks/server";
import { renderWithProviders, screen, waitFor, within } from "../test/test-utils";

/**
 * State-scoped tests for the lazy tree explorer (ticket 09,
 * docs/adr/0006-lazy-tree-loading.md), per .claude/skills/react-testing:
 * loading, empty, error + retry, and the caching claim that is this
 * ticket's least "assume it" acceptance item, plus ARIA roles/levels and
 * keyboard navigation. No tests on AssetTreeNode in isolation — it has no
 * behaviour worth testing apart from the tree it composes into.
 */

function substation(overrides: Partial<Record<string, unknown>> = {}) {
  return {
    assetId: "SS-001",
    assetType: "SUBSTATION",
    assetName: "Aurora Substation",
    operationalStatus: "IN_SERVICE",
    hasChildren: true,
    ...overrides,
  };
}

function transformer(overrides: Partial<Record<string, unknown>> = {}) {
  return {
    assetId: "TX-001",
    assetType: "TRANSFORMER",
    assetName: "Aurora T1",
    operationalStatus: "IN_SERVICE",
    hasChildren: false,
    ...overrides,
  };
}

/** The disclosure triangle is aria-hidden (see AssetTreeNode) since a
 * keyboard user expands via ArrowRight on the treeitem itself; it exists
 * purely as a mouse affordance. `hidden: true` opts the role query back
 * into elements hidden from the accessibility tree, mirroring what a mouse
 * user — as opposed to a screen reader user — can see and click. */
function disclosureFor(treeitem: HTMLElement): HTMLElement {
  return within(treeitem).getByRole("button", { hidden: true });
}

describe("AssetTree loading, empty and error states", () => {
  it("shows a loading indicator while Substations are loading", async () => {
    server.use(
      http.get("/api/assets/roots", async () => {
        await delay(50);
        return HttpResponse.json({ items: [] });
      }),
    );

    renderWithProviders(<AssetTree />);

    expect(await screen.findByRole("status")).toHaveTextContent(/loading/i);
    await waitFor(() => expect(screen.queryByRole("status")).not.toBeInTheDocument());
  });

  it("shows an empty state when no assets have been imported, distinguishable from a failure", async () => {
    server.use(http.get("/api/assets/roots", () => HttpResponse.json({ items: [] })));

    renderWithProviders(<AssetTree />);

    expect(await screen.findByText(/no assets have been imported yet/i)).toBeInTheDocument();
    // The empty state must not also look like a failure.
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.queryByRole("tree")).not.toBeInTheDocument();
  });

  it("shows an error state with a retry action, and retry recovers without a reload", async () => {
    let attempt = 0;
    server.use(
      http.get("/api/assets/roots", () => {
        attempt++;
        if (attempt === 1) {
          return HttpResponse.json(
            { error: { code: "internal_error", message: "database unreachable" } },
            { status: 500 },
          );
        }
        return HttpResponse.json({ items: [substation({ hasChildren: false })] });
      }),
    );

    const user = userEvent.setup();
    renderWithProviders(<AssetTree />);

    expect(await screen.findByRole("alert")).toHaveTextContent(/could not load/i);

    await user.click(screen.getByRole("button", { name: /retry/i }));

    expect(await screen.findByText("Aurora Substation")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(attempt).toBe(2);
  });
});

describe("AssetTree expansion and caching", () => {
  it("fetches children on expand, hides them on collapse, and does not refetch on re-expand", async () => {
    let childRequests = 0;
    server.use(
      http.get("/api/assets/roots", () => HttpResponse.json({ items: [substation()] })),
      http.get("/api/assets/:id/children", () => {
        childRequests++;
        return HttpResponse.json({ items: [transformer()] });
      }),
    );

    const user = userEvent.setup();
    renderWithProviders(<AssetTree />);

    const treeitem = await screen.findByRole("treeitem", { name: /Aurora Substation/i });
    const disclosure = disclosureFor(treeitem);

    // Nothing below the substation before expansion — the whole premise of
    // lazy loading.
    expect(screen.queryByText("Aurora T1")).not.toBeInTheDocument();
    expect(childRequests).toBe(0);

    await user.click(disclosure);
    expect(await screen.findByText("Aurora T1")).toBeInTheDocument();
    expect(childRequests).toBe(1);

    // Collapse hides the children again without discarding the cache.
    await user.click(disclosure);
    expect(screen.queryByText("Aurora T1")).not.toBeInTheDocument();

    // Re-expand: children reappear instantly and no second network call was
    // made — the concrete evidence for "re-expanding does not refetch",
    // not an assumption about TanStack Query's defaults (which default to
    // staleTime 0 and *would* refetch here without useAssetChildren's
    // explicit staleTime: Infinity).
    await user.click(disclosure);
    expect(await screen.findByText("Aurora T1")).toBeInTheDocument();
    expect(childRequests).toBe(1);
  });

  it("shows a loading indicator on the node being expanded, and an error with retry if its children fail", async () => {
    let fail = true;
    server.use(
      http.get("/api/assets/roots", () => HttpResponse.json({ items: [substation()] })),
      http.get("/api/assets/:id/children", async () => {
        await delay(30);
        if (fail) {
          fail = false;
          return HttpResponse.json({ error: { code: "internal_error", message: "boom" } }, { status: 500 });
        }
        return HttpResponse.json({ items: [transformer()] });
      }),
    );

    const user = userEvent.setup();
    renderWithProviders(<AssetTree />);

    const treeitem = await screen.findByRole("treeitem", { name: /Aurora Substation/i });
    await user.click(disclosureFor(treeitem));

    // The loading indicator is scoped to the node — it renders inside the
    // treeitem, not as a page-level spinner.
    expect(await within(treeitem).findByRole("status")).toHaveTextContent(/loading/i);

    expect(await within(treeitem).findByRole("alert")).toHaveTextContent(/could not load children/i);

    await user.click(within(treeitem).getByRole("button", { name: /retry/i }));
    expect(await within(treeitem).findByText("Aurora T1")).toBeInTheDocument();
  });
});

describe("AssetTree ARIA semantics and keyboard navigation", () => {
  async function renderTwoRootTree() {
    server.use(
      http.get("/api/assets/roots", () =>
        HttpResponse.json({
          items: [
            substation({ assetId: "SS-001", assetName: "Aurora Substation" }),
            substation({ assetId: "SS-002", assetName: "Beta Substation", hasChildren: false }),
          ],
        }),
      ),
      http.get("/api/assets/:id/children", () => HttpResponse.json({ items: [transformer()] })),
    );

    const user = userEvent.setup();
    renderWithProviders(<AssetTree />);
    await screen.findByText("Aurora Substation");
    return user;
  }

  it("exposes tree/treeitem/group roles with aria-level, aria-expanded and aria-selected", async () => {
    await renderTwoRootTree();

    const tree = screen.getByRole("tree", { name: /asset hierarchy/i });
    const auroraItem = screen.getByRole("treeitem", { name: /Aurora Substation/i });
    const betaItem = screen.getByRole("treeitem", { name: /Beta Substation/i });

    expect(tree).toBeInTheDocument();
    expect(auroraItem).toHaveAttribute("aria-level", "1");
    expect(auroraItem).toHaveAttribute("aria-expanded", "false");
    expect(auroraItem).toHaveAttribute("aria-selected", "false");
    // A leaf never claims aria-expanded — there is nothing to expand, and
    // asserting it here catches accidentally rendering a disclosure for a
    // node whose hasChildren is false.
    expect(betaItem).not.toHaveAttribute("aria-expanded");
  });

  it("roves tabindex with ArrowDown/ArrowUp across visible siblings", async () => {
    const user = await renderTwoRootTree();

    const auroraItem = screen.getByRole("treeitem", { name: /Aurora Substation/i });
    const betaItem = screen.getByRole("treeitem", { name: /Beta Substation/i });

    await waitFor(() => expect(auroraItem).toHaveAttribute("tabindex", "0"));
    expect(betaItem).toHaveAttribute("tabindex", "-1");

    auroraItem.focus();
    await user.keyboard("{ArrowDown}");

    expect(betaItem).toHaveAttribute("tabindex", "0");
    expect(betaItem).toHaveFocus();

    await user.keyboard("{ArrowUp}");
    expect(auroraItem).toHaveAttribute("tabindex", "0");
    expect(auroraItem).toHaveFocus();
  });

  it("expands with ArrowRight, descends into a loaded child, and Enter selects it", async () => {
    const user = await renderTwoRootTree();

    const auroraItem = screen.getByRole("treeitem", { name: /Aurora Substation/i });
    auroraItem.focus();

    // First ArrowRight expands (children start fetching).
    await user.keyboard("{ArrowRight}");
    expect(auroraItem).toHaveAttribute("aria-expanded", "true");
    await screen.findByText("Aurora T1");

    // Second ArrowRight, now that the child is loaded, descends into it.
    await user.keyboard("{ArrowRight}");
    const childItem = screen.getByRole("treeitem", { name: /Aurora T1/i });
    expect(childItem).toHaveFocus();
    expect(childItem).toHaveAttribute("aria-level", "2");

    await user.keyboard("{Enter}");
    expect(childItem).toHaveAttribute("aria-selected", "true");
    expect(auroraItem).toHaveAttribute("aria-selected", "false");

    // ArrowLeft on a leaf moves focus back to its parent.
    await user.keyboard("{ArrowLeft}");
    expect(auroraItem).toHaveFocus();

    // ArrowLeft on the (now-focused) expanded parent collapses it.
    await user.keyboard("{ArrowLeft}");
    expect(auroraItem).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByText("Aurora T1")).not.toBeInTheDocument();
  });
});

describe("selecting a nested node", () => {
  /**
   * Regression: clicking a child selected its top-level Substation instead.
   *
   * The click handler lived on the `li[role="treeitem"]`, and a node's
   * children are nested inside that same `li` (as `ul[role="group"]`), so a
   * click on a child bubbled through every ancestor treeitem and each one
   * ran its own onSelect. The outermost fired last and won, which is why
   * the details panel showed the Substation whichever descendant was
   * clicked — and why the clicked row still took focus, making it look like
   * the click had registered.
   */
  it("reports the clicked child, not its ancestor", async () => {
    server.use(
      http.get("/api/assets/roots", () => HttpResponse.json({ items: [substation()] })),
      http.get("/api/assets/SS-001/children", () =>
        HttpResponse.json({
          items: [transformer({ assetId: "SWB-001-1", assetType: "SWITCHBOARD", assetName: "Aurora 22kV Switchboard A" })],
        }),
      ),
    );

    const selected: string[] = [];
    renderWithProviders(<AssetTree onSelectAsset={(id) => selected.push(id)} />);

    const root = await screen.findByRole("treeitem", { name: /Aurora Substation/ });
    await userEvent.click(disclosureFor(root));

    const child = await screen.findByRole("treeitem", { name: /Switchboard A/ });
    await userEvent.click(within(child).getByText("Aurora 22kV Switchboard A"));

    expect(selected).toEqual(["SWB-001-1"]);
  });

  it("marks only the clicked child as selected", async () => {
    server.use(
      http.get("/api/assets/roots", () => HttpResponse.json({ items: [substation()] })),
      http.get("/api/assets/SS-001/children", () =>
        HttpResponse.json({
          items: [transformer({ assetId: "SWB-001-1", assetType: "SWITCHBOARD", assetName: "Aurora 22kV Switchboard A" })],
        }),
      ),
    );

    renderWithProviders(<AssetTree />);

    const root = await screen.findByRole("treeitem", { name: /Aurora Substation/ });
    await userEvent.click(disclosureFor(root));

    const child = await screen.findByRole("treeitem", { name: /Switchboard A/ });
    await userEvent.click(within(child).getByText("Aurora 22kV Switchboard A"));

    await waitFor(() => {
      const selectedIds = screen
        .getAllByRole("treeitem")
        .filter((item) => item.getAttribute("aria-selected") === "true")
        .map((item) => item.dataset.assetId);
      expect(selectedIds).toEqual(["SWB-001-1"]);
    });
  });
});

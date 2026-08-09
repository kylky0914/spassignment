import { describe, expect, it } from "vitest";
import { http, HttpResponse } from "msw";
import { screen, within } from "@testing-library/react";
import { AssetDetailPanel } from "./AssetDetailPanel";
import { server } from "../mocks/server";
import { renderWithProviders } from "../test/test-utils";

const detail = {
  assetId: "SWB-001-1",
  assetType: "SWITCHBOARD",
  assetName: "Aurora 22kV Switchboard A",
  operationalStatus: "IN_SERVICE",
  parentAssetId: "SS-001",
  voltageKv: 22,
  manufacturer: "Arcwell Industries",
  descendantCounts: { SWITCHBOARD_PANEL: 5 },
};

describe("AssetDetailPanel", () => {
  it("prompts for a selection before an Asset is chosen, without fetching", async () => {
    renderWithProviders(<AssetDetailPanel assetId={null} />);
    expect(await screen.findByText(/select an asset/i)).toBeInTheDocument();
  });

  it("shows the Attribute Fields the tree nodes omit", async () => {
    server.use(
      http.get("/api/assets/SWB-001-1", () => HttpResponse.json(detail)),
      http.get("/api/assets/SWB-001-1/children", () => HttpResponse.json({ items: [] })),
    );

    renderWithProviders(<AssetDetailPanel assetId="SWB-001-1" />);

    expect(await screen.findByText("Aurora 22kV Switchboard A")).toBeInTheDocument();
    // voltage_kv and manufacturer are not on a tree node — they are the
    // reason this panel makes a second call at all.
    expect(screen.getByText("Arcwell Industries")).toBeInTheDocument();
    expect(screen.getByText("22")).toBeInTheDocument();
    // An absent optional field reads as an em dash rather than a blank cell.
    const model = screen.getByText("Model").nextElementSibling;
    expect(model).toHaveTextContent("—");
  });

  it("renders all four descendant Asset Types including the zeros the response omits", async () => {
    server.use(
      http.get("/api/assets/SWB-001-1", () => HttpResponse.json(detail)),
      http.get("/api/assets/SWB-001-1/children", () => HttpResponse.json({ items: [] })),
    );

    renderWithProviders(<AssetDetailPanel assetId="SWB-001-1" />);
    await screen.findByText("Aurora 22kV Switchboard A");

    // The fixture deliberately supplies only SWITCHBOARD_PANEL. The other
    // three must still render as 0 — the panel must not need the server to
    // have sent them, and a missing row would read as "no data" rather
    // than "zero", which is the distinction that makes counts comparable
    // across Assets.
    // Matched on the row header's exact text rather than a name regex:
    // /^SWITCHBOARD/ also matches SWITCHBOARD_PANEL, which is precisely the
    // pair this assertion has to keep apart.
    const rowFor = (assetType: string) =>
      screen
        .getAllByRole("row")
        .find((row) => within(row).getByRole("rowheader").textContent === assetType);

    // Matched on the human label the panel renders, not the enum: the tree
    // calls a SWITCHBOARD_PANEL a "Panel", and the details panel has to
    // agree with it or the same Asset reads as two different types.
    for (const [assetType, expected] of [
      ["Transformer", "0"],
      ["LV board", "0"],
      ["Switchboard", "0"],
      ["Panel", "5"],
    ]) {
      const row = rowFor(assetType);
      expect(row, `no row for ${assetType}`).toBeDefined();
      expect(within(row!).getByRole("cell")).toHaveTextContent(expected);
    }

    // A Substation can never be a descendant, so it must never be a row.
    expect(rowFor("Substation")).toBeUndefined();
  });

  it("groups immediate children by Asset Type", async () => {
    server.use(
      http.get("/api/assets/SS-001", () =>
        HttpResponse.json({ ...detail, assetId: "SS-001", assetType: "SUBSTATION" }),
      ),
      http.get("/api/assets/SS-001/children", () =>
        HttpResponse.json({
          items: [
            { assetId: "TX-1", assetType: "TRANSFORMER", assetName: "T1", operationalStatus: "IN_SERVICE", hasChildren: false },
            { assetId: "TX-2", assetType: "TRANSFORMER", assetName: "T2", operationalStatus: "IN_SERVICE", hasChildren: false },
            { assetId: "SWB-1", assetType: "SWITCHBOARD", assetName: "S1", operationalStatus: "IN_SERVICE", hasChildren: true },
          ],
        }),
      ),
    );

    renderWithProviders(<AssetDetailPanel assetId="SS-001" />);

    expect(await screen.findByRole("heading", { name: "Transformer (2)" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Switchboard (1)" })).toBeInTheDocument();
  });

  it("shows its own error state with a retry, separate from the tree's", async () => {
    server.use(
      http.get("/api/assets/SWB-001-1", () => HttpResponse.error()),
      http.get("/api/assets/SWB-001-1/children", () => HttpResponse.json({ items: [] })),
    );

    renderWithProviders(<AssetDetailPanel assetId="SWB-001-1" />);

    const alert = await screen.findByRole("alert", {}, { timeout: 5000 });
    expect(alert).toHaveTextContent(/could not load details/i);
    expect(within(alert).getByRole("button", { name: /retry/i })).toBeInTheDocument();
  });
});

import { describe, expect, it } from "vitest";
import { http, HttpResponse } from "msw";
import userEvent from "@testing-library/user-event";
import { server } from "../mocks/server";
import { renderWithProviders, screen, within } from "../test/test-utils";
import { ImportForm } from "./ImportForm";
import { ImportResults } from "./ImportResults";
import { useImportMutation } from "../hooks/useImportMutation";
import type { ImportResult } from "../api/imports";

/**
 * A minimal harness composing ImportForm + useImportMutation + ImportResults
 * — the same shape HomePage (tickets 04/09+) wires up — kept local to this
 * file so these tests exercise the real upload round trip through MSW
 * without depending on (or being able to edit) src/routes/HomePage.tsx.
 */
function ImportHarness() {
  const mutation = useImportMutation();
  return (
    <>
      <ImportForm onSubmit={(file) => mutation.mutate(file)} isSubmitting={mutation.isPending} />
      {mutation.isSuccess && <ImportResults result={mutation.data} />}
    </>
  );
}

function csvFile(name = "assets.csv") {
  return new File(["asset_id,parent_asset_id,asset_type,asset_name,operational_status,voltage_kv,rating_kva,manufacturer,model,serial_number,commissioned_date\n"], name, {
    type: "text/csv",
  });
}

async function upload(user: ReturnType<typeof userEvent.setup>, file: File) {
  await user.upload(screen.getByLabelText(/csv file/i), file);
  await user.click(screen.getByRole("button", { name: /upload/i }));
}

function breakdownValue(label: string): string {
  const li = screen.getByText(label).closest("li");
  if (!li) throw new Error(`no <li> ancestor for breakdown label ${label}`);
  return within(li).getByText(/^\d+$/).textContent ?? "";
}

const fullResult: ImportResult = {
  importId: "imp_full",
  totalRows: 222,
  importedCount: 203,
  insertedCount: 0,
  updatedCount: 0,
  unchangedCount: 203,
  rejectedCount: 19,
  directRejectedCount: 18,
  cascadeRejectedCount: 1,
  committed: true,
  rejections: { items: [] },
};

describe("ImportResults breakdown", () => {
  it("renders the Inserted/Updated/Unchanged and Direct/Cascade breakdown directly from a result prop", () => {
    renderWithProviders(<ImportResults result={fullResult} />);

    expect(breakdownValue("Inserted")).toBe("0");
    expect(breakdownValue("Updated")).toBe("0");
    expect(breakdownValue("Unchanged")).toBe("203");
    expect(breakdownValue("Direct")).toBe("18");
    expect(breakdownValue("Cascade")).toBe("1");

    // The pre-existing three top-level stats are untouched — still exactly
    // three <dd> elements, in the same order (see
    // src/routes/HomePage.test.tsx, which pins this same count).
    const stats = screen.getAllByRole("definition").map((dd) => dd.textContent);
    expect(stats).toEqual(["222", "203", "19"]);
  });

  it("tags each rejection with its Direct or Cascade kind", () => {
    renderWithProviders(
      <ImportResults
        result={{
          ...fullResult,
          rejections: {
            items: [
              {
                line: 97,
                assetId: "PNL-CY-D",
                raw: { asset_id: "PNL-CY-D" },
                message: "parent_asset_id \"SWB-CY-C\" was itself Rejected",
                kind: "cascade",
              },
              {
                line: 95,
                assetId: "SWB-CY-C",
                raw: { asset_id: "SWB-CY-C" },
                message: "unsupported operational_status",
                kind: "direct",
              },
            ],
          },
        }}
      />,
    );

    expect(screen.getByText("cascade")).toBeInTheDocument();
    expect(screen.getByText("direct")).toBeInTheDocument();
  });

  it("shows a live upload's breakdown end to end through MSW, matching the API response shape", async () => {
    server.use(
      http.post("/api/imports", () =>
        HttpResponse.json({
          importId: "imp_msw",
          totalRows: 3,
          importedCount: 3,
          insertedCount: 0,
          updatedCount: 1,
          unchangedCount: 2,
          rejectedCount: 0,
          directRejectedCount: 0,
          cascadeRejectedCount: 0,
          committed: true,
          rejections: { items: [] },
        }),
      ),
    );

    const user = userEvent.setup();
    renderWithProviders(<ImportHarness />);
    await upload(user, csvFile());

    expect(await screen.findByText("Import results")).toBeInTheDocument();
    expect(breakdownValue("Updated")).toBe("1");
    expect(breakdownValue("Unchanged")).toBe("2");
    expect(breakdownValue("Inserted")).toBe("0");
  });

  it("reports 0 inserted / 0 updated / 203 unchanged for a byte-identical re-upload of the supplied fixture, mirroring the real second-Import response", async () => {
    server.use(
      http.post("/api/imports", () =>
        HttpResponse.json({
          ...fullResult,
          importId: "imp_second_upload",
        }),
      ),
    );

    const user = userEvent.setup();
    renderWithProviders(<ImportHarness />);
    await upload(user, csvFile());

    expect(await screen.findByText("Import results")).toBeInTheDocument();
    expect(breakdownValue("Inserted")).toBe("0");
    expect(breakdownValue("Updated")).toBe("0");
    expect(breakdownValue("Unchanged")).toBe("203");
  });
});

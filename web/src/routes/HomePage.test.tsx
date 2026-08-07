import { describe, expect, it } from "vitest";
import { http, HttpResponse, delay } from "msw";
import userEvent from "@testing-library/user-event";
import { HomePage } from "./HomePage";
import { server } from "../mocks/server";
import { renderWithProviders, screen, waitFor } from "../test/test-utils";

function csvFile(name = "assets.csv") {
  return new File(
    ["asset_id,parent_asset_id,asset_type,asset_name,operational_status,voltage_kv,rating_kva,manufacturer,model,serial_number,commissioned_date\n"],
    name,
    { type: "text/csv" },
  );
}

async function selectAndSubmit(user: ReturnType<typeof userEvent.setup>, file: File) {
  const input = screen.getByLabelText(/csv file/i);
  await user.upload(input, file);
  await user.click(screen.getByRole("button", { name: /upload/i }));
}

describe("HomePage import workflow", () => {
  it("shows an in-flight indicator while the upload is pending, then the results", async () => {
    server.use(
      http.post("/api/imports", async () => {
        await delay(50);
        return HttpResponse.json({
          importId: "imp_abc123",
          totalRows: 2,
          importedCount: 2,
          rejectedCount: 0,
          committed: true,
          rejections: { items: [] },
        });
      }),
    );

    const user = userEvent.setup();
    renderWithProviders(<HomePage />);

    await selectAndSubmit(user, csvFile());

    // Progress is visible while the request is in flight, and the form
    // disables so the same file cannot be submitted twice.
    expect(await screen.findByRole("status")).toHaveTextContent(/uploading/i);
    expect(screen.getByRole("button", { name: /uploading/i })).toBeDisabled();

    await waitFor(() => expect(screen.getByText(/data committed to the database/i)).toBeInTheDocument());
    const stats = screen.getAllByRole("definition").map((dd) => dd.textContent);
    expect(stats).toEqual(["2", "2", "0"]); // total, imported, rejected
  });

  it("renders rejections with line, asset id, message and a togglable raw row", async () => {
    server.use(
      http.post("/api/imports", () =>
        HttpResponse.json({
          importId: "imp_def456",
          totalRows: 2,
          importedCount: 1,
          rejectedCount: 1,
          committed: true,
          rejections: {
            items: [
              {
                line: 3,
                assetId: "",
                raw: { asset_id: "", asset_type: "SUBSTATION", asset_name: "Missing Asset ID" },
                message: "asset_id is required",
              },
            ],
          },
        }),
      ),
    );

    const user = userEvent.setup();
    renderWithProviders(<HomePage />);
    await selectAndSubmit(user, csvFile());

    expect(await screen.findByText("Line 3")).toBeInTheDocument();
    expect(screen.getByText("asset_id is required")).toBeInTheDocument();
    expect(screen.getByText("(no asset_id)")).toBeInTheDocument();

    // Raw row is collapsed by default, behind a <details> toggle — present
    // in the DOM either way, but only visible once opened (jest-dom's
    // toBeVisible accounts for a closed <details>, unlike a plain presence
    // check, which jsdom would not filter by itself).
    expect(screen.getByText("Missing Asset ID")).not.toBeVisible();
    await user.click(screen.getByText("Raw row"));
    expect(screen.getByText("Missing Asset ID")).toBeVisible();
  });

  it("states explicitly when nothing was committed", async () => {
    server.use(
      http.post("/api/imports", () =>
        HttpResponse.json({
          importId: "imp_ghi789",
          totalRows: 2,
          importedCount: 0,
          rejectedCount: 0,
          committed: false,
          message: "the accepted rows were not committed: the database rejected the write (…)",
          rejections: { items: [] },
        }),
      ),
    );

    const user = userEvent.setup();
    renderWithProviders(<HomePage />);
    await selectAndSubmit(user, csvFile());

    expect(await screen.findByText(/nothing was committed/i)).toBeInTheDocument();
  });

  it("shows an error message when the upload request fails", async () => {
    server.use(
      http.post("/api/imports", () =>
        HttpResponse.json(
          { error: { code: "invalid_header", message: "wrong header row: expected …" } },
          { status: 400 },
        ),
      ),
    );

    const user = userEvent.setup();
    renderWithProviders(<HomePage />);
    await selectAndSubmit(user, csvFile());

    expect(await screen.findByRole("alert")).toHaveTextContent(/wrong header row/i);
  });
});

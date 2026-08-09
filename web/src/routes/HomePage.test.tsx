import { afterEach, describe, expect, it, vi } from "vitest";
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

    // The envelope's message is shown cleanly, not the raw JSON body.
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/wrong header row/i);
    expect(alert).not.toHaveTextContent(/\{"error"/);
  });

  // ticket 08: a Refused Import (CONTEXT.md, docs/adr/0007-upload-size-limit.md)
  // is what the server returns when a client's own row-count check is
  // skipped (or missing entirely) — this proves the *server's* 413 renders
  // distinctly, independent of ImportForm.test.tsx's client-side coverage.
  it("shows a Refused Import distinctly from an ordinary upload error, and never renders a results screen", async () => {
    server.use(
      http.post("/api/imports", () =>
        HttpResponse.json(
          {
            error: {
              code: "import_refused",
              message:
                "an Import may contain at most 2000 data rows; this file has at least 2001, " +
                "so it was refused before any row was read for validation",
            },
          },
          { status: 413 },
        ),
      ),
    );

    const user = userEvent.setup();
    renderWithProviders(<HomePage />);
    await selectAndSubmit(user, csvFile());

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(/import refused/i);
    expect(alert).toHaveTextContent(/2000/);
    expect(alert).toHaveTextContent(/2001/);

    // Not a results screen with zero rows — a Refused Import produced no
    // row outcomes at all, so ImportResults must not be on the page.
    expect(screen.queryByText("Import results")).not.toBeInTheDocument();
    expect(screen.queryByRole("definition")).not.toBeInTheDocument();
  });
});

describe("HomePage reset button", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("does nothing when the confirmation is declined", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(false);
    let resetCalls = 0;
    server.use(
      http.post("/api/reset", () => {
        resetCalls++;
        return HttpResponse.json({ reset: true });
      }),
    );

    const user = userEvent.setup();
    renderWithProviders(<HomePage />);

    await user.click(screen.getByRole("button", { name: /reset data/i }));

    expect(window.confirm).toHaveBeenCalled();
    expect(resetCalls).toBe(0);
    expect(screen.queryByText(/all assets removed/i)).not.toBeInTheDocument();
  });

  it("resets the register once confirmed, and confirms it happened", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    let resetCalls = 0;
    server.use(
      http.post("/api/reset", () => {
        resetCalls++;
        return HttpResponse.json({ reset: true });
      }),
    );

    const user = userEvent.setup();
    renderWithProviders(<HomePage />);

    await user.click(screen.getByRole("button", { name: /reset data/i }));

    expect(await screen.findByText(/all assets removed/i)).toBeInTheDocument();
    expect(resetCalls).toBe(1);
  });

  it("shows an error message when the reset request fails", async () => {
    vi.spyOn(window, "confirm").mockReturnValue(true);
    server.use(
      http.post("/api/reset", () =>
        HttpResponse.json(
          { error: { code: "internal_error", message: "could not reset the register" } },
          { status: 500 },
        ),
      ),
    );

    const user = userEvent.setup();
    renderWithProviders(<HomePage />);

    await user.click(screen.getByRole("button", { name: /reset data/i }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/could not reset/i);
  });
});

describe("HomePage health status", () => {
  it("does not show the free-tier wake-up note once the API responds ok", async () => {
    renderWithProviders(<HomePage />);

    await waitFor(() => expect(screen.getByText("API status: ok")).toBeInTheDocument());
    expect(screen.queryByText(/free tier/i)).not.toBeInTheDocument();
  });

  it("shows a free-tier wake-up note while the health check is still pending", async () => {
    server.use(
      http.get("/api/health", async () => {
        await delay(50);
        return HttpResponse.json({ status: "ok" });
      }),
    );

    renderWithProviders(<HomePage />);

    // The delayed handler above stands in for a Render free-tier cold
    // start: the request is genuinely in flight, not instant and not
    // failed, for the whole wake-up window.
    expect(await screen.findByText(/free tier/i)).toBeInTheDocument();
    expect(screen.getByText("API status: checking…")).toBeInTheDocument();

    await waitFor(() => expect(screen.getByText("API status: ok")).toBeInTheDocument());
    expect(screen.queryByText(/free tier/i)).not.toBeInTheDocument();
  });

  it("shows a free-tier wake-up note when the health check fails", async () => {
    server.use(http.get("/api/health", () => HttpResponse.error()));

    renderWithProviders(<HomePage />);

    await waitFor(() => expect(screen.getByText("API status: unreachable")).toBeInTheDocument());
    expect(screen.getByText(/free tier/i)).toBeInTheDocument();
  });
});

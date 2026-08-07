import { describe, expect, it, vi } from "vitest";
import userEvent from "@testing-library/user-event";
import { ImportForm } from "./ImportForm";
import { renderWithProviders, screen, waitFor } from "../test/test-utils";
import { MAX_IMPORT_ROWS } from "../api/imports";

const HEADER =
  "asset_id,parent_asset_id,asset_type,asset_name,operational_status,voltage_kv,rating_kva,manufacturer,model,serial_number,commissioned_date";

function csvWithRows(n: number, opts?: { multilineAt?: number }): string {
  const rows: string[] = [];
  for (let i = 0; i < n; i++) {
    const name =
      opts?.multilineAt === i
        ? `"Aurora\nSubstation\nAcross\nSeveral\nLines"`
        : `Aurora ${i}`;
    rows.push(`SS-${i},,SUBSTATION,${name},IN_SERVICE,22,,,,SUB-${i},15/2/09`);
  }
  return `${HEADER}\n${rows.map((r) => `${r}\n`).join("")}`;
}

function csvFile(content: string, name = "assets.csv") {
  return new File([content], name, { type: "text/csv" });
}

function uploadButton() {
  return screen.getByRole("button", { name: /^upload$/i });
}

describe("ImportForm — row cap (ticket 08)", () => {
  it("states the row limit before any file is chosen", () => {
    renderWithProviders(<ImportForm onSubmit={vi.fn()} isSubmitting={false} />);

    expect(screen.getByText(new RegExp(`${MAX_IMPORT_ROWS.toLocaleString()} data rows`))).toBeInTheDocument();
    // No file has been selected yet — the upload button starts disabled.
    expect(uploadButton()).toBeDisabled();
  });

  it("refuses an over-cap file locally, without calling onSubmit", async () => {
    const onSubmit = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<ImportForm onSubmit={onSubmit} isSubmitting={false} />);

    const overCapRows = MAX_IMPORT_ROWS + 1;
    const file = csvFile(csvWithRows(overCapRows));
    await user.upload(screen.getByLabelText(/csv file/i), file);

    const refusal = await screen.findByRole("alert");
    expect(refusal).toHaveTextContent(new RegExp(MAX_IMPORT_ROWS.toLocaleString()));
    expect(refusal).toHaveTextContent(new RegExp(overCapRows.toLocaleString()));
    expect(refusal).toHaveTextContent(/refused/i);

    // The upload button stays disabled — a refused file is never a
    // selected file as far as submission is concerned.
    expect(uploadButton()).toBeDisabled();

    // Nothing calls onSubmit — the file was never uploaded.
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("does not refuse a file at exactly the cap, and submits it normally", async () => {
    const onSubmit = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<ImportForm onSubmit={onSubmit} isSubmitting={false} />);

    const file = csvFile(csvWithRows(MAX_IMPORT_ROWS));
    await user.upload(screen.getByLabelText(/csv file/i), file);

    await waitFor(() => expect(uploadButton()).toBeEnabled());
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();

    await user.click(uploadButton());
    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(onSubmit.mock.calls[0][0].name).toBe("assets.csv");
  });

  it("does not refuse a legal 1,999-row file containing a multi-line quoted value", async () => {
    // The exact shape docs/adr/0007-upload-size-limit.md warns about: a
    // naive count of "\n" characters would see more "lines" than the
    // 2,000-row cap in this file, even though it is legally 1,999 rows.
    const onSubmit = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<ImportForm onSubmit={onSubmit} isSubmitting={false} />);

    const content = csvWithRows(1999, { multilineAt: 500 });
    expect(content.split("\n").length - 1).toBeGreaterThan(MAX_IMPORT_ROWS);

    const file = csvFile(content);
    await user.upload(screen.getByLabelText(/csv file/i), file);

    await waitFor(() => expect(uploadButton()).toBeEnabled());
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("clears a previous refusal once a valid file is chosen afterward", async () => {
    const onSubmit = vi.fn();
    const user = userEvent.setup();
    renderWithProviders(<ImportForm onSubmit={onSubmit} isSubmitting={false} />);

    const input = screen.getByLabelText(/csv file/i);
    await user.upload(input, csvFile(csvWithRows(MAX_IMPORT_ROWS + 1), "too-big.csv"));
    await screen.findByRole("alert");

    await user.upload(input, csvFile(csvWithRows(5), "fine.csv"));
    await waitFor(() => expect(uploadButton()).toBeEnabled());
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});

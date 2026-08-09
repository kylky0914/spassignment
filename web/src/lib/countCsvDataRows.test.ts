import { describe, expect, it } from "vitest";
import { countCsvDataRows } from "./countCsvDataRows";

const HEADER =
  "asset_id,parent_asset_id,asset_type,asset_name,operational_status,voltage_kv,rating_kva,manufacturer,model,serial_number,commissioned_date";

function csvWithNDataRows(n: number): string {
  const rows: string[] = [];
  for (let i = 0; i < n; i++) {
    rows.push(`SS-${i},,SUBSTATION,Aurora ${i},IN_SERVICE,22,,,,SUB-${i},15/2/09`);
  }
  return `${HEADER}\n${rows.map((r) => `${r}\n`).join("")}`;
}

describe("countCsvDataRows", () => {
  it("returns 0 for a header-only file", () => {
    expect(countCsvDataRows(`${HEADER}\n`, 2000)).toEqual({ count: 0, exceeded: false });
  });

  it("returns 0 for an empty string", () => {
    expect(countCsvDataRows("", 2000)).toEqual({ count: 0, exceeded: false });
  });

  it("counts ordinary data rows, not the header", () => {
    expect(countCsvDataRows(csvWithNDataRows(5), 2000)).toEqual({ count: 5, exceeded: false });
  });

  it("counts a final row that has no trailing newline", () => {
    const input = `${HEADER}\nSS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09`;
    expect(countCsvDataRows(input, 2000)).toEqual({ count: 1, exceeded: false });
  });

  it("is not exceeded exactly at the limit", () => {
    const { count, exceeded } = countCsvDataRows(csvWithNDataRows(2000), 2000);
    expect(count).toBe(2000);
    expect(exceeded).toBe(false);
  });

  it("is exceeded one row past the limit, and reports the exact count", () => {
    const { count, exceeded } = countCsvDataRows(csvWithNDataRows(2001), 2000);
    expect(count).toBe(2001);
    expect(exceeded).toBe(true);
  });

  it("reports the exact count for a file far over the limit — no short-circuiting client-side", () => {
    const { count, exceeded } = countCsvDataRows(csvWithNDataRows(2500), 2000);
    expect(count).toBe(2500);
    expect(exceeded).toBe(true);
  });

  // The exact shape docs/adr/0007-upload-size-limit.md warns about: a
  // legal 1,999-row file with one quoted, multi-line value. A naive count
  // of "\n" characters would see more "lines" than the 2,000-row cap and
  // wrongly refuse this file.
  it("does not inflate the count for a quoted multi-line value — the exact trap ADR-0007 warns about", () => {
    const rows: string[] = [];
    const totalRows = 1999;
    const multilineRow = 500;
    for (let i = 0; i < totalRows; i++) {
      if (i === multilineRow) {
        rows.push(`SS-${i},,SUBSTATION,"Aurora\nSubstation\nAcross\nSeveral\nLines",IN_SERVICE,22,,,,SUB-${i},15/2/09`);
        continue;
      }
      rows.push(`SS-${i},,SUBSTATION,Aurora ${i},IN_SERVICE,22,,,,SUB-${i},15/2/09`);
    }
    const input = `${HEADER}\n${rows.map((r) => `${r}\n`).join("")}`;

    // Sanity check the trap is real for this fixture: naive newline
    // counting exceeds 2,000 even though the true row count is 1,999.
    const naiveNewlineCount = input.split("\n").length - 1;
    expect(naiveNewlineCount).toBeGreaterThan(2000);

    const { count, exceeded } = countCsvDataRows(input, 2000);
    expect(count).toBe(totalRows);
    expect(exceeded).toBe(false);
  });

  it("treats a doubled quote as an escaped literal quote, not a field close", () => {
    const input = `${HEADER}\nSS-001,,SUBSTATION,"Aurora ""North"" Substation",IN_SERVICE,22,,,,SUB-1,15/2/09\nSS-002,,SUBSTATION,Aurora South,IN_SERVICE,22,,,,SUB-2,15/2/09\n`;
    expect(countCsvDataRows(input, 2000)).toEqual({ count: 2, exceeded: false });
  });

  it("handles CRLF line endings the same as LF", () => {
    const input = `${HEADER}\r\nSS-001,,SUBSTATION,Aurora,IN_SERVICE,22,,,,SUB-1,15/2/09\r\nSS-002,,SUBSTATION,Boreal,IN_SERVICE,22,,,,SUB-2,15/2/09\r\n`;
    expect(countCsvDataRows(input, 2000)).toEqual({ count: 2, exceeded: false });
  });
});

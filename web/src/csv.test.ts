import { expect, test } from "vitest";
import { parseCsv, readTable, toCsv, readAmount } from "./csv";

test("what is written is read again", () => {
  const rows = [
    ["name", "note"],
    ['Nguyễn "Ty" Văn, A', "line 1\nline 2"],
    ["", "last; one"],
  ];
  const file = toCsv(rows);
  expect(file.startsWith("\uFEFF")).toBe(true);
  expect(parseCsv(file)).toEqual(rows);
});

test("a cell cannot run in a spreadsheet, and a phone number stays", () => {
  const file = toCsv([["name"], ["=1+1"], ["@cmd"], ["-2+A1"], ["+84 (90) 123-456"], [-5]]);
  expect(parseCsv(file).flat()).toEqual([
    "name",
    "'=1+1",
    "'@cmd",
    "'-2+A1",
    "+84 (90) 123-456",
    "-5",
  ]);
  expect(readTable(file).rows.map((row) => row.get("name"))).toEqual([
    "=1+1",
    "@cmd",
    "-2+A1",
    "+84 (90) 123-456",
    "-5",
  ]);
});

test("other separators and line ends", () => {
  expect(parseCsv('a;"b;c"\rd;e')).toEqual([
    ["a", "b;c"],
    ["d", "e"],
  ]);
  expect(parseCsv("a\tb\n\n , \nc\td\n")).toEqual([["a", "b"], [" , "], ["c", "d"]]);
  expect(parseCsv("")).toEqual([]);
});

test("headings are found however they are written", () => {
  const { rows } = readTable("Tracking Number,SKU\n 123 ,\n,tee\n");
  expect(
    rows.map((row) => [row.number, row.get("tracking_number", "sku"), row.get("nothing")]),
  ).toEqual([
    [2, "123", ""],
    [3, "tee", ""],
  ]);
});

test("amounts as people write them", () => {
  const written = ["5", "5.5", "12,5", "$1,234.50", "1.234,50 €", "1,234", "USD 7", "120.000,00 ₫"];
  expect(written.map(readAmount)).toEqual([5, 5.5, 12.5, 1234.5, 1234.5, 1234, 7, 120000]);
  expect(["-5", "five", "1.2.3", "", "1e3"].map(readAmount)).toEqual([
    null,
    null,
    null,
    null,
    null,
  ]);
});

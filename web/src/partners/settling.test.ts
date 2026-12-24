import type { ApiRecord } from "@metap/platform-ui";
import { expect, test } from "vitest";
import { match, readInvoice, statementFile, totalsOf, withNote, type Settled } from "./settling";

const work = (id: string, data: Partial<Settled> = {}) =>
  ({
    id,
    data: {
      title: "Tee",
      customerName: "Alex",
      status: "shipped",
      currency: "USD",
      fulfillmentCost: "8.0000",
      shippingCost: 2.5,
      settlementStatus: "pending",
      ...data,
    },
  }) as ApiRecord<Settled>;

test("each row of an invoice is compared with the work", () => {
  const known = [
    work("a"),
    work("b", { trackingNumber: "00123" }),
    work("c"),
    work("d"),
    work("e"),
    work("f", { fulfillmentCost: null }),
    work("paid", { settlementStatus: "paid" }),
  ];
  const rows = readInvoice(
    "Reference;Tracking number;Fulfillment cost;Shipping cost;Currency\n" +
      "A;;8,00;2,50;usd\n" +
      ";00123;9;2,50;\n" +
      "c;;8;2,50;EUR\n" +
      "d;;eight;2,50;\n" +
      "e;;8;2,50;\n" +
      "e;;8;2,50;\n" +
      "f;;8;;\n" +
      "paid;;8;2,50;\n" +
      ";;1;1;\n" +
      "g;;;;\n",
  )!;
  const open = new Set(["a", "b", "c", "d", "e", "f"]);
  const { asked, strange } = match(rows, known, open);
  expect([...asked].map(([id, one]) => [id, one.verdict])).toEqual([
    ["a", "same"],
    ["b", "differs"],
    ["c", "otherCurrency"],
    ["d", "wrongAmount"],
    ["e", "repeated"],
    ["f", "differs"],
  ]);
  expect(strange.map((one) => [one.asked.row, one.work?.id])).toEqual([
    [9, "paid"],
    [10, undefined],
  ]);
});

test("our own statement is read back as it is", () => {
  const open = [work("a"), work("b", { shippingCost: "0" })];
  const rows = readInvoice(statementFile(open))!;
  const { asked, strange } = match(rows, open, new Set(["a", "b"]));
  expect([...asked.values()].map((one) => one.verdict)).toEqual(["same", "same"]);
  expect(strange).toEqual([]);
  expect(readInvoice("reference,carrier\n1,DHL\n")).toBeNull();
});

test("sums for each currency, without unknown costs", () => {
  const some = [
    work("a", { fulfillmentCost: "0.1", shippingCost: "0.2" }),
    work("b"),
    work("c", { currency: "EUR" }),
    work("d", { shippingCost: null }),
  ];
  expect(totalsOf(some.map((one) => one.data))).toEqual([
    { currency: "EUR", total: 10.5 },
    { currency: "USD", total: 10.8 },
  ]);
});

test("notes are kept", () => {
  expect(withNote("Agreed by phone", "Paid")).toBe("Agreed by phone\nPaid");
  expect(withNote(null, "Paid")).toBe("Paid");
});

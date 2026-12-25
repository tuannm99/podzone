import { parseCsv } from "@metap/platform-ui";
import { expect, test } from "vitest";
import { isRounded, readTracking, sheetFile, type SheetWork } from "./sheet";

const work: SheetWork = {
  id: "f1",
  orderId: "o1",
  partnerId: "p1",
  shipBy: "2026-03-02T10:00:00Z",
  customerName: "Alex",
  address: {
    line1: "1 Main St, Apt 2",
    line2: "",
    city: "Austin",
    region: "TX",
    postalCode: "07701",
    country: "US",
    phone: "+1 555",
  },
  lines: [
    {
      sku: "TEE",
      title: "Tee",
      color: "Black",
      size: "M",
      quantity: 2,
      files: [
        { side: "front", url: "https://files/1" },
        { side: "back", url: "https://files/2" },
      ],
    },
    { sku: "MUG", title: "Mug", color: "", size: "", quantity: 1, files: [] },
  ],
};

test("a row for each line, with the address on each", () => {
  const [headings, first, second] = parseCsv(sheetFile([work]));
  const cell = (row: string[] | undefined, name: string) => row?.[headings!.indexOf(name)];
  expect(cell(first, "ship_by")).toBe("2026-03-02");
  expect(cell(first, "print_files")).toBe("front: https://files/1\nback: https://files/2");
  expect([cell(second, "sku"), cell(second, "address1"), cell(second, "phone")]).toEqual([
    "MUG",
    "1 Main St, Apt 2",
    "+1 555",
  ]);
});

test("the numbers come back, once for each piece of work", () => {
  expect(readTracking(sheetFile([work]))).toEqual([]);
  const file =
    "Reference;Carrier;Tracking Number;Tracking URL\n" +
    "F1;;;\nF1;DHL;123;https://dhl.example/123\nF1;UPS;9;\nf2;UPS;456;\n;UPS;7;\n";
  expect(readTracking(file)).toEqual([
    { id: "f1", carrier: "DHL", trackingNumber: "123", trackingUrl: "https://dhl.example/123" },
    { id: "f2", carrier: "UPS", trackingNumber: "456", trackingUrl: "" },
  ]);
  expect(readTracking("name,city\nAlex,Austin\n")).toBeNull();
});

test("a number that a spreadsheet rounded is noticed", () => {
  expect(["9.40011E+21", "9,4E+21", "1E+5"].map(isRounded)).toEqual([true, true, true]);
  expect(["9400110200881234567890", "1Z999AA10123456784", "RE+12"].map(isRounded)).toEqual([
    false,
    false,
    false,
  ]);
});

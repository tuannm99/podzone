import { readCsv } from "@metap/platform-ui";
import { expect, test } from "vitest";
import { shippedFile } from "./shipped";
import { readTracking } from "./sheet";

const parcel = {
  id: "a",
  reference: "1001",
  title: "Tee",
  carrier: "USPS",
  trackingNumber: "9400111899223197428490",
  trackingUrl: "https://example.com/t?a=1,2",
  shippedAt: "2026-12-24T03:00:00Z",
};

test("a shop gets its own number, and one row for each line of a parcel", () => {
  const file = shippedFile(
    [parcel, { ...parcel, id: "b", reference: "=1+1" }],
    [
      { fulfillmentId: "a", sku: "TEE", quantity: 2 },
      { fulfillmentId: "b", sku: "MUG", quantity: 1 },
      { fulfillmentId: "a", sku: "CAP", quantity: 1 },
      { fulfillmentId: "other", sku: "NO", quantity: 1 },
    ],
  );
  const { rows } = readCsv(file);
  expect(rows.map((row) => [row.get("reference"), row.get("sku"), row.get("quantity")])).toEqual([
    ["1001", "TEE", "2"],
    ["1001", "CAP", "1"],
    ["=1+1", "MUG", "1"],
  ]);
  expect(rows[0]!.get("tracking_url")).toBe(parcel.trackingUrl);
  expect(rows[0]!.get("shipped_at")).toBe("2026-12-24");
  expect(file).toContain("'=1+1");
  expect(readTracking(file)![0]!.trackingNumber).toBe(parcel.trackingNumber);
});

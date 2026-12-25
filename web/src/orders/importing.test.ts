import { toCsv } from "@metap/platform-ui";
import { expect, test } from "vitest";
import {
  checkItems,
  EXAMPLE,
  readCountry,
  readOrders,
  toRequest,
  totalHere,
  type ImportedOrder,
  type Sold,
} from "./importing";

const sold = new Map<string, Sold>([
  ["TEE-BLACK-M", { id: "v1", title: "Tee", price: 20, currency: "USD", onSale: true }],
  ["MUG-1", { id: "v2", title: "Mug", price: 9.95, currency: "USD", onSale: true }],
  ["OLD", { id: "v3", title: "Old", price: 1, currency: "USD", onSale: false }],
  ["EURO", { id: "v4", title: "Euro", price: 1, currency: "EUR", onSale: true }],
]);

const read = (file: string) => {
  const orders = readOrders(file);
  if (typeof orders === "string") throw new Error(orders);
  return orders;
};

test("rows of one order come together", () => {
  const [order, ...rest] = read(toCsv(EXAMPLE)) as [ImportedOrder];
  expect(rest).toEqual([]);
  expect(checkItems(order, sold)).toEqual([]);
  expect(totalHere(order, sold)).toBe(54.95);
  expect(toRequest(order, sold, "s1")).toMatchObject({
    storeId: "s1",
    requestId: "csv:1001",
    reference: "1001",
    customerName: "Alex Doe",
    addressLine1: "1 Main St",
    country: "US",
    lines: [
      { variantId: "v1", quantity: 2 },
      { variantId: "v2", quantity: 1 },
    ],
    shippingCharged: 5,
  });
});

test("an export of Shopify", () => {
  const [first, second, third] = read(
    "Name,Email,Financial Status,Fulfillment Status,Currency,Shipping,Taxes,Total,Discount Amount," +
      "Lineitem quantity,Lineitem sku,Billing Name,Shipping Name,Shipping Address1,Shipping City," +
      "Shipping Zip,Shipping Province,Shipping Country,Cancelled at\n" +
      "#1001,a@example.com,paid,unfulfilled,USD,5.00,1.50,46.50,0.00,1,tee-black-m,Bill,Alex Doe,1 Main St,Austin,'07701,TX,US,\n" +
      "#1001,a@example.com,,,,,,,,1,TEE-BLACK-M,,,,,,,,\n" +
      "#1002,b@example.com,refunded,,USD,0,0,20,0,1,TEE-BLACK-M,Bill,Kim,2 Main St,Austin,78701,TX,US,\n" +
      "#1003,c@example.com,paid,,USD,0,0,20,0,1,TEE-BLACK-M,Bill,Kim,2 Main St,Austin,78701,TX,US,2026-03-01\n",
  );
  expect(first).toMatchObject({ reference: "#1001", total: 46.5, tax: 1.5, problems: [] });
  expect(first!.buyer).toMatchObject({
    customerName: "Alex Doe",
    city: "Austin",
    postalCode: "07701",
  });
  expect([...first!.items]).toEqual([["TEE-BLACK-M", 2]]);
  expect(totalHere(first!, sold)).toBe(46.5);
  expect(second!.problems).toEqual([{ kind: "closed", what: "refunded" }]);
  expect(third!.problems).toEqual([{ kind: "closed", what: "cancelled" }]);
});

test("an order that is partly sent or paid back is not placed again as a whole", () => {
  const heading =
    "Name,Financial Status,Fulfillment Status,Lineitem quantity,Lineitem sku,Shipping Name,Shipping Address1,Shipping City,Shipping Country\n";
  const rest = "2,TEE-BLACK-M,Bill,2 Main St,Austin,US\n";
  const orders = read(
    `${heading}#1,paid,partial,${rest}#2,partially_refunded,unfulfilled,${rest}#3,paid,unfulfilled,${rest}`,
  );
  expect(orders.map((one) => one.problems)).toEqual([
    [{ kind: "closed", what: "partial" }],
    [{ kind: "closed", what: "partially_refunded" }],
    [],
  ]);
});

test("each problem is named", () => {
  const orders = read(
    "reference,name,address1,city,country,sku,quantity,shipping,currency\n" +
      "1,Alex,,Austin,Mars,TEE-BLACK-M,0,x,\n" +
      ",Alex,1 Main St,Austin,US,,1,,\n" +
      "3,Alex,1 Main St,Austin,US,NOPE,1,,\n" +
      "3,Kim,,,,OLD,1,,\n" +
      "4,Alex,1 Main St,Austin,US,EURO,1,,usd\n" +
      `${"5".repeat(91)},Alex,1 Main St,Austin,US,MUG-1,1,,\n`,
  );
  expect(orders.map((order) => [order.row, checkItems(order, sold)])).toEqual([
    [
      2,
      [
        { kind: "missing", what: "address1" },
        { kind: "badCountry", what: "Mars" },
        { kind: "badNumber", what: "0" },
        { kind: "badNumber", what: "x" },
      ],
    ],
    [
      3,
      [
        { kind: "missing", what: "reference" },
        { kind: "missing", what: "sku" },
      ],
    ],
    [
      4,
      [
        { kind: "differs", what: "name" },
        { kind: "unknownSku", what: "NOPE" },
        { kind: "notOnSale", what: "OLD" },
      ],
    ],
    [6, [{ kind: "currencies", what: "USD, EUR" }]],
    [7, [{ kind: "tooLong", what: "5".repeat(91) }]],
  ]);
});

test("files that are something else", () => {
  expect(readOrders("a,b\n1,2\n")).toBe("notOrders");
  expect(readOrders("reference,sku,quantity\n")).toBe("notOrders");
  expect(readOrders("reference,name,sku,quantity,print_files\n1,Alex,TEE,1,\n")).toBe(
    "isWorkSheet",
  );
  const many = Array.from({ length: 501 }, (_, i) => `${i},TEE,1\n`).join("");
  expect(readOrders(`reference,sku,quantity\n${many}`)).toBe("tooManyOrders");
});

test("countries by code and by name", () => {
  const written = ["us", "United States", "Hoa Kỳ", "USA", "uk", "Việt Nam", "Vietnam", "Mars"];
  expect(written.map(readCountry)).toEqual(["US", "US", "US", "US", "GB", "VN", "VN", undefined]);
});

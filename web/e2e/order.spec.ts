import { readFile } from "node:fs/promises";
import { expect, test, type Page } from "@playwright/test";
import { mailsTo, makeWorkspace, type Mail, type Workspace } from "./workspace.ts";

test.describe.configure({ mode: "serial" });

let workspace: Workspace;
/** The team, signed in. */
let team: Page;
/** What the partner works on. */
let references: string[] = [];
const errors: string[] = [];
/** The buyer in the shop, who typed the address wrong at first. */
const buyerAt = (name: string) => `${name}@${workspace.address}.example.com`;

/** The only mail to somebody, once it is there. */
async function mailTo(email: string, timeout = 30_000): Promise<Mail> {
  await expect.poll(async () => (await mailsTo(email)).length, { timeout }).toBe(1);
  return (await mailsTo(email))[0]!;
}

const linkIn = (mail: Mail) => /https?:\/\/\S+\/order\/\S+/.exec(mail.text)?.[0];

/** Everything that breaks in a page is a failure, also when nobody sees it. */
function watch(page: Page) {
  page.on("pageerror", (error) => errors.push(`${page.url()}: ${error.message}`));
}

const csv = (name: string, rows: string[]) => ({
  name,
  mimeType: "text/csv",
  buffer: Buffer.from(rows.join("\n")),
});

/** The rows of a file that the page writes, with the headings as keys. */
async function download(page: Page) {
  const coming = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download the file" }).click();
  const text = await readFile(await (await coming).path(), "utf8");
  return text.replace(/^\uFEFF/, "").trimEnd();
}

test.beforeAll(async ({ browser }) => {
  workspace = await makeWorkspace(browser);
  team = workspace.page;
  watch(team);
  // What FirstSteps shows depends on the shop, which came after the page.
  await team.goto("/");
  await expect(team.getByRole("heading", { name: "Overview" })).toBeVisible();
});

test.afterEach(() => {
  expect(errors.splice(0)).toEqual([]);
});

test("the team imports products", async () => {
  await team.goto("/import-products");
  await team.getByRole("checkbox", { name: "Put them on sale at once" }).check();
  await team
    .locator("input[type=file]")
    .setInputFiles(
      csv("products.csv", [
        "product,product_type,sku,price,cost,color,size",
        "Sun Tee,t-shirt,SUN-S,20,7,Black,S",
        "Sun Tee,t-shirt,SUN-M,20,7,Black,M",
        "Bad Tee,t-shirt,BAD,abc,7,Black,S",
      ]),
    );
  await expect(team.getByRole("row", { name: /Bad Tee.*abc/ })).toBeVisible();
  await team.getByRole("button", { name: "Add 1 products" }).click();
  await expect(team.getByRole("row", { name: /Sun Tee.*2 new variants/ })).toBeVisible();
});

test("the team chooses what buyers hear", async () => {
  await team.goto("/records/pod.stores");
  await team.getByRole("link", { name: "Main shop" }).click();
  const paidBack = team.getByRole("checkbox", { name: "Mail when money was paid back" });
  const shipped = team.getByRole("checkbox", { name: "Mail when a parcel is on its way" });
  // One right after the other, before the page has read the store again.
  await paidBack.setChecked(false);
  await expect(paidBack).toBeEnabled();
  await shipped.setChecked(false);
  await expect(shipped).toBeEnabled();
  await team.reload();
  await expect(shipped).not.toBeChecked();
  await expect(paidBack).not.toBeChecked();
  await paidBack.setChecked(true);
  await expect(paidBack).toBeEnabled();
  await shipped.setChecked(true);
  await expect(shipped).toBeEnabled();
  await team.reload();
  await expect(shipped).toBeChecked();
  await expect(paidBack).toBeChecked();
});

test("a buyer orders and pays", async ({ browser }) => {
  const buyer = await (await browser.newContext({ baseURL: workspace.url })).newPage();
  watch(buyer);
  await buyer.goto(`/shop/${workspace.shop}`);
  await buyer.getByRole("link", { name: /Sun Tee/ }).click();
  await buyer.getByRole("button", { name: "S", exact: true }).click();
  await buyer.getByRole("button", { name: "Add to cart" }).click();
  await buyer.getByRole("link", { name: "Go to the cart" }).click();
  await buyer.getByRole("button", { name: "Increase" }).click();
  await expect(buyer.getByRole("spinbutton", { name: "Quantity: Sun Tee" })).toHaveValue("2");
  for (const [field, value] of [
    ["Your name", "Ann Lee"],
    ["Email", buyerAt("anm")],
    ["Address", "1 Main St"],
    ["City", "Austin"],
  ] as const) {
    await buyer.getByRole("textbox", { name: `${field} *` }).fill(value);
  }
  await buyer.getByLabel(/^Country/).fill("United States");
  await buyer.getByRole("option", { name: "United States (US)" }).click();
  // Two for 20, and 5 for the shipping.
  await expect(buyer.getByText("$45.00")).toBeVisible();
  await buyer.getByRole("button", { name: "Go to the payment" }).click();
  await buyer.getByRole("button", { name: "Pay", exact: true }).click();
  await buyer.waitForURL(/\/order\//);
  await expect(buyer.getByText("Sun Tee")).toBeVisible();
  await expect(buyer.getByText("Ann Lee")).toHaveCount(0);
  await buyer.goto(`/shop/${workspace.shop}/cart`);
  await expect(buyer.getByText("The cart is empty.")).toBeVisible();
});

test("the buyer gets the link by mail, also at a corrected address", async ({ browser }) => {
  const first = await mailTo(buyerAt("anm"));
  expect(first.subject).toContain("Main shop");
  expect(first.text).toContain("45");

  await team.goto("/records/pod.orders");
  await team
    .getByRole("row", { name: /Ann Lee/ })
    .getByRole("link")
    .first()
    .click();
  await team.getByRole("button", { name: "Correct", exact: true }).click();
  const dialog = team.getByRole("dialog");
  await dialog.getByRole("textbox", { name: /^Email/ }).fill(buyerAt("ann"));
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(team.getByText(buyerAt("ann"))).toBeVisible();
  await team.getByRole("button", { name: "Send the mail again" }).click();

  const second = await mailTo(buyerAt("ann"));
  expect(linkIn(second)).toBe(linkIn(first));
  expect(await mailsTo(buyerAt("anm"))).toHaveLength(1);
  // Somebody else's browser, as the mail opens anywhere.
  const buyer = await (await browser.newContext()).newPage();
  watch(buyer);
  await buyer.goto(linkIn(second)!);
  await expect(buyer.getByText("Sun Tee")).toBeVisible();
});

test("the team imports orders of another shop", async () => {
  await team.goto("/import-orders");
  await team
    .locator("input[type=file]")
    .setInputFiles(
      csv("orders.csv", [
        "reference,name,email,address1,city,region,postal_code,country,sku,quantity",
        "A-1,Bob Ray,bob@example.com,2 Main St,Austin,TX,78701,US,SUN-M,1",
        "A-2,Cy Day,cy@example.com,3 Main St,Austin,TX,78701,US,NOPE,1",
      ]),
    );
  await expect(team.getByRole("row", { name: /A-2.*NOPE/ })).toBeVisible();
  await team.getByRole("button", { name: "Place 1 orders" }).click();
  await expect(team.getByRole("row", { name: /A-1.*Placed/ })).toBeVisible();
  await team.goto("/records/pod.orders");
  await expect(team.getByRole("row", { name: /Ann Lee/ })).toBeVisible();
  await expect(team.getByRole("row", { name: /Bob Ray/ })).toBeVisible();
});

test("the partner gets the work and sends tracking numbers", async () => {
  await team.goto("/hand-over");
  await expect(team.getByRole("heading", { name: "Print Fast · 2 chosen" })).toBeVisible();
  expect(await download(team)).toContain("1 Main St");
  await team.getByRole("button", { name: "Start production" }).click();
  await expect(team.getByText("There is nothing to do here.")).toBeVisible();

  await team.getByRole("tab", { name: "In production" }).click();
  await expect(team.getByRole("heading", { name: "Print Fast · 2 chosen" })).toBeVisible();
  const [headings = "", ...rows] = (await download(team)).split(/\r?\n/);
  const at = headings.split(",").indexOf("tracking_number");
  expect(at).toBeGreaterThan(0);
  const ids = [...new Set(rows.map((row) => row.split(",")[0]))];
  expect(ids).toHaveLength(2);
  await team
    .locator("input[type=file]")
    .setInputFiles(
      csv("tracking.csv", [
        "reference,carrier,tracking_number",
        ...ids.map((id, index) => `${id},DHL,TRACK-${index}`),
      ]),
    );
  await expect(team.getByRole("listitem").filter({ hasText: /Sun Tee.*Done/ })).toHaveCount(2);
  references = ids as string[];
});

test("the invoice of the partner is checked and paid", async () => {
  await team.goto("/settle");
  await expect(team.getByRole("heading", { name: "Print Fast · 2 chosen" })).toBeVisible();
  const ours = (await download(team)).split(/\r?\n/);
  expect(ours).toHaveLength(3);
  // The partner asks for the right amount once, and for too much once.
  const right = ours.find((row) => row.startsWith(references[0]!))!;
  const wrong = `${references[1]},999,1`;
  const [reference, , , , , making, shipping] = right.split(",");
  await team
    .locator("input[type=file]")
    .setInputFiles(
      csv("invoice.csv", [
        "reference,fulfillment_cost,shipping_cost",
        `${reference},${making},${shipping}`,
        wrong,
      ]),
    );
  await expect(team.getByRole("heading", { name: "Print Fast · 1 chosen" })).toBeVisible();
  await expect(team.getByRole("row", { name: /Differs by/ })).toHaveCount(1);
  await team.getByRole("button", { name: "Agree" }).click();
  await expect(team.getByRole("listitem").filter({ hasText: /Sun Tee.*Done/ })).toBeVisible();

  await team.getByRole("tab", { name: "To pay" }).click();
  await team.getByRole("textbox", { name: "Number of the payment" }).fill("BANK-7");
  await team.getByRole("button", { name: "Mark as paid" }).click();
  await expect(team.getByText("There is nothing in this step.")).toBeVisible();
  await team.getByRole("tab", { name: "Paid", exact: true }).click();
  await expect(team.getByRole("row", { name: /BANK-7/ })).toHaveCount(1);
});

test("the team designs a product", async () => {
  await team.goto("/records/pod.products");
  await team.getByRole("link", { name: "Sun Tee" }).first().click();
  await team.getByRole("tab", { name: "Design" }).click();
  await team.getByRole("link", { name: "Open the design editor" }).click();
  await team.getByRole("button", { name: "Text", exact: true }).click();
  // The canvas lies under what shows the selection, and the pointer goes to its middle.
  await expect(team.getByRole("img", { name: /^The design on the front/ })).toBeVisible();
  await team.getByRole("img", { name: /^The design on the front/ }).click({ force: true });
  const text = team.getByRole("textbox", { name: "Text", exact: true });
  await expect(text).toBeFocused();
  await text.fill("Hello");
  await expect(team.getByRole("region", { name: "Layers" })).toContainText("Hello");
  await expect(team.getByRole("status").getByText("Saved", { exact: true })).toBeVisible();
  await team.getByRole("button", { name: "Generate" }).click();
  // The photo, the worn one, and the file for the printer.
  const images = team.getByRole("complementary", { name: "Images" });
  await expect(images.getByRole("link")).toHaveCount(3, { timeout: 30_000 });
  await images.getByRole("button", { name: "Approve" }).click();
  await images.getByRole("button", { name: "Yes, approve" }).click();
  await expect(images.getByText("New orders print this design.")).toBeVisible();

  await team.getByRole("link", { name: "Back to the product" }).click();
  await expect(team.getByText("New orders print this design.")).toBeVisible();
});

test("a new order prints the design", async () => {
  await team.goto("/import-orders");
  await team
    .locator("input[type=file]")
    .setInputFiles(
      csv("orders.csv", [
        "reference,name,email,address1,city,region,postal_code,country,sku,quantity",
        `A-3,Di Fox,${buyerAt("di")},4 Main St,Austin,TX,78701,US,SUN-S,1`,
      ]),
    );
  await team.getByRole("button", { name: "Place 1 orders" }).click();
  await expect(team.getByRole("row", { name: /A-3.*Placed/ })).toBeVisible();
  await team.goto("/hand-over");
  await expect(team.getByRole("heading", { name: "Print Fast · 1 chosen" })).toBeVisible();
  // A link to the file, in the column for it.
  const [headings = "", row = ""] = (await download(team)).split(/\r?\n/);
  expect(headings.split(",")).toContain("print_files");
  const link = /front: (http[^,\s"]+)/.exec(row)?.[1];
  const file = await team.request.get(link!);
  expect(file.headers()["content-type"]).toBe("image/png");
});

test("the team cancels an order", async () => {
  await team.goto("/records/pod.orders");
  await team
    .getByRole("row", { name: /Di Fox/ })
    .getByRole("link")
    .first()
    .click();
  await team.getByRole("button", { name: "Cancel the order" }).click();
  const dialog = team.getByRole("dialog");
  await dialog.getByRole("textbox", { name: /^Why/ }).fill("No more ink");
  await dialog.getByRole("button", { name: "Cancel the order" }).click();
  await expect(dialog).toBeHidden();
  await expect(team.getByText("Goes out within minutes")).toBeVisible();
});

test("the team notes that the buyer was paid back", async () => {
  await team.goto("/");
  await expect(team.getByText("Orders that still owe their buyer money: 1.")).toBeVisible();
  await team.goto("/pay-back");
  const row = team.getByRole("row", { name: /Di Fox/ });
  await expect(row).toContainText(/\$\d/);
  await row.getByRole("button", { name: "Mark as paid back" }).click();
  const dialog = team.getByRole("dialog");
  await dialog.getByRole("textbox", { name: "Number of the payment" }).fill("BANK-77");
  await dialog.getByRole("button", { name: "Mark as paid back" }).click();
  await expect(team.getByText("Nobody waits for money.")).toBeVisible();
  await team.getByRole("tab", { name: "Paid" }).click();
  await expect(team.getByRole("row", { name: /BANK-77/ })).toBeVisible();
});

test("the buyer sees that the money was paid back", async ({ browser }) => {
  await team.goto("/pay-back");
  await team.getByRole("tab", { name: "Paid" }).click();
  await team
    .getByRole("row", { name: /BANK-77/ })
    .getByRole("link")
    .click();
  // Somebody noted the wrong order, and then the right one.
  await team.getByRole("button", { name: "Take back" }).click();
  await team.getByRole("dialog").getByRole("textbox", { name: "Why?" }).fill("Wrong day");
  await team.getByRole("dialog").getByRole("button", { name: "Take back" }).click();
  await expect(team.getByText("Taken back: Wrong day")).toBeVisible();
  await team.getByRole("button", { name: "Mark as paid back" }).click();
  await team.getByRole("dialog").getByRole("button", { name: "Mark as paid back" }).click();
  await expect(team.getByRole("button", { name: "Take back" })).toBeVisible();
  // The order came from a file, so nobody opened its page yet.
  await team.getByRole("button", { name: "Page for the buyer" }).click();
  await team.getByRole("button", { name: "Make a link" }).click();
  const link = await team.getByRole("textbox", { name: "Link" }).inputValue();
  const buyer = await (await browser.newContext()).newPage();
  watch(buyer);
  await buyer.goto(link);
  await expect(buyer.getByText(/^Money was paid back to you on/)).toBeVisible();
  await expect(buyer.getByText("BANK-77")).toHaveCount(0);
});

test("a buyer gets money back for a parcel that went wrong", async () => {
  await team.goto("/records/pod.fulfillments");
  await team.getByRole("row", { name: /Ann/ }).getByRole("link").first().click();
  await team.getByRole("button", { name: "Report an issue" }).click();
  const dialog = team.getByRole("dialog");
  await dialog.getByRole("combobox").click();
  await team.getByRole("option").first().click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await team.getByRole("button", { name: "Record what is done" }).click();
  await dialog.getByRole("combobox").click();
  await team.getByRole("option", { name: "Refund" }).click();
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog.getByText("say how much the buyer gets back")).toBeVisible();
  await dialog.getByLabel("Money back to the buyer").fill("5");
  await dialog.getByRole("button", { name: "Save" }).click();
  await expect(dialog).toBeHidden();
  await team.goto("/pay-back");
  await expect(team.getByRole("row", { name: /Ann/ })).toContainText("$5.00");
});

test("the team marks several payments to buyers, and all old ones", async () => {
  await team.goto("/pay-back");
  await team.getByRole("checkbox", { name: "Choose all" }).click();
  await team.getByRole("button", { name: "Mark 1 as paid back" }).click();
  const dialog = team.getByRole("dialog");
  await dialog.getByRole("textbox", { name: "Number of the payment" }).fill("FILE-7");
  await dialog.getByRole("button", { name: "Mark as paid back" }).click();
  await expect(team.getByText("Nobody waits for money.")).toBeVisible();

  await team.getByRole("tab", { name: "Paid" }).click();
  await team
    .getByRole("row", { name: /FILE-7/ })
    .getByRole("link")
    .click();
  await team.getByRole("button", { name: "Take back" }).click();
  await dialog.getByRole("textbox", { name: "Why?" }).fill("Not yet");
  await dialog.getByRole("button", { name: "Take back" }).click();
  await expect(team.getByText("Taken back: Not yet")).toBeVisible();

  await team.goto("/pay-back");
  await team.getByRole("button", { name: "Mark old orders" }).click();
  await dialog.getByLabel("Ordered before").fill("2020-01-01");
  await dialog.getByRole("button", { name: "Look" }).click();
  await expect(dialog.getByText("Nobody waits for money.")).toBeVisible();
  await expect(dialog.getByRole("button", { name: "Mark as paid back" })).toBeDisabled();
  const tomorrow = new Date(Date.now() + 86_400_000).toISOString().slice(0, 10);
  await dialog.getByLabel("Ordered before").fill(tomorrow);
  await dialog.getByRole("button", { name: "Look" }).click();
  await expect(dialog.getByText("Orders that owe money: 1 · $5.00")).toBeVisible();
  await dialog.getByRole("button", { name: "Mark as paid back" }).click();
  await expect(team.getByText("Nobody waits for money.")).toBeVisible();
});

test("the team prints again for a buyer, and another partner goes on with it", async ({
  browser,
}) => {
  await workspace.addPartner("Second Press", 4);
  await team.goto("/records/pod.fulfillments");
  await team.getByRole("row", { name: /Ann/ }).getByRole("link").first().click();
  await team.getByRole("button", { name: "Print again" }).click();
  const dialog = team.getByRole("dialog");
  const choose = (partner: string) =>
    dialog
      .getByRole("listitem")
      .filter({ hasText: partner })
      .getByRole("button", { name: "Choose" })
      .click();
  await choose("Print Fast");
  await expect(team.getByText("Printed again: the work before")).toBeVisible();
  await team.getByRole("button", { name: "Start production" }).click();
  await expect(team.getByRole("button", { name: "Mark as shipped" })).toBeVisible();

  await team.getByRole("button", { name: "Another partner" }).click();
  await expect(dialog.getByText("Print Fast")).toHaveCount(0);
  await dialog.getByRole("textbox", { name: "Why?" }).fill("No ink");
  await choose("Second Press");
  await expect(team.getByText("Another partner: the work before")).toBeVisible();
  await expect(team.getByText("Second Press").first()).toBeVisible();

  await team.getByRole("link", { name: "Order", exact: true }).click();
  await team.getByRole("button", { name: "Page for the buyer" }).click();
  const link = await team.getByRole("textbox", { name: "Link" }).inputValue();
  const buyer = await (await browser.newContext()).newPage();
  watch(buyer);
  await buyer.goto(link);
  await expect(buyer.getByText("Parcel 2 · Sent again")).toBeVisible();
  await expect(buyer.getByText(/Parcel 3|Cancelled|No ink/)).toHaveCount(0);
  // The pieces that were ordered stay.
  await team.goto("/reports");
  await expect(team.getByText("Most ordered")).toBeVisible();
});

// The last ones, as these mails wait two minutes. In that time the team can correct the number.
test("the buyer gets the tracking number by mail", async () => {
  test.setTimeout(180_000);
  await expect
    .poll(async () => (await mailsTo(buyerAt("ann"))).length, { timeout: 150_000 })
    .toBe(2);
  const mail = (await mailsTo(buyerAt("ann")))[0]!;
  expect(mail.subject).toContain("on its way");
  expect(mail.text).toContain("DHL");
  expect(mail.text).toMatch(/TRACK-\d/);
  expect(linkIn(mail)).toBeTruthy();
});

test("the buyer hears that the order was cancelled, and that the money was paid back", async () => {
  test.setTimeout(180_000);
  const mails = () => mailsTo(buyerAt("di"));
  await expect.poll(async () => (await mails()).length, { timeout: 150_000 }).toBe(2);
  // The payment that was taken back gave no mail.
  const paid = (await mails()).find(({ subject }) => subject.includes("paid back"))!;
  expect(paid.text).toContain("Paid back: $");
  expect(paid.text).not.toContain("BANK-77");
  expect(linkIn(paid)).toBeTruthy();
  const mail = (await mails()).find(({ subject }) => subject.includes("was cancelled"))!;
  // The money went back before the mail did.
  expect(mail.text).not.toContain("To be paid back");
  expect(mail.text).not.toContain("ink");
});

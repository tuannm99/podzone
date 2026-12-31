import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { BASE, mailed } from "./workspace.ts";

const PASSWORD = "correct horse battery";

/** Opens an account with the pages, as somebody new does. */
async function signUp(page: Page, email: string, name: string) {
  await page.goto(BASE);
  await page.getByRole("link", { name: "Create one" }).click();
  // Until then, the field is that of the sign-in.
  await expect(page.getByRole("heading", { name: "Create an account" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  await page.getByRole("button", { name: "Send me a link" }).click();
  await expect(page.getByText(`We sent a mail to ${email}`)).toBeVisible();
  await page.goto(`${BASE}/signup/verify?token=${await mailed(email)}`);
  await page.getByLabel("Your name").fill(name);
  await page.getByLabel("Password", { exact: true }).fill(PASSWORD);
  await page.getByLabel("Repeat the password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create the account" }).click();
}

async function makeWorkspace(page: Page, name: string, address: string) {
  await page.getByLabel("Workspace name").fill(name);
  await page.getByLabel("Workspace address").fill(address);
  await page.getByRole("button", { name: "Make the workspace" }).click();
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible({ timeout: 30_000 });
  expect(new URL(page.url()).hostname).toBe(`${address}.${new URL(BASE).hostname}`);
}

async function fromMenu(page: Page, entry: string) {
  await page.getByRole("button", { name: "Account menu" }).click();
  await page.getByRole("menuitem", { name: entry }).click();
}

test("people sign in first, and then choose a workspace", async ({ browser }) => {
  const id = randomUUID().slice(0, 8);
  const [ann, bob] = [`ann@${id}.example.com`, `bob@${id}.example.com`];
  const page = await (await browser.newContext()).newPage();

  await signUp(page, ann, "Ann");
  // Without a workspace, the first page is the form for one.
  await expect(page.getByRole("heading", { name: "Make your first workspace" })).toBeVisible();
  await makeWorkspace(page, `North ${id}`, `north-${id}`);

  await fromMenu(page, "Switch workspace");
  await expect(page.getByRole("heading", { name: "Choose a workspace" })).toBeVisible();
  await page.getByRole("link", { name: "New workspace" }).click();
  await makeWorkspace(page, `South ${id}`, `south-${id}`);

  await page.goto(new URL("/admin/users", page.url()).href);
  await page.getByRole("button", { name: "Add user" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Email").fill(bob);
  await expect(dialog.getByLabel("Set a password now instead of inviting")).toHaveCount(0);
  await dialog.getByRole("button", { name: "Send invitation" }).click();
  await expect(page.getByText(`Invitation sent to ${bob}.`)).toBeVisible();

  // The mail of the invitation leads to the workspace. Bob has no account, makes one and finds the invitation there.
  const other = await (await browser.newContext()).newPage();
  const invitation = await mailed(bob);
  await other.goto(new URL(`/accept-invite?token=${invitation}`, page.url()).href);
  await expect(other.getByRole("link", { name: "Sign in to join" })).toBeVisible();
  await signUp(other, bob, "Bob");
  await other.getByRole("link", { name: `South ${id}` }).click();
  await expect(other.getByRole("heading", { name: "Overview" })).toBeVisible();

  // Signing out ends the session at the base address too, and there the next sign-in starts.
  await fromMenu(page, "Log out");
  await expect(page.getByRole("heading", { name: "You are signed out" })).toBeVisible();
  await page.goto(BASE);
  await expect(page.getByRole("heading", { name: "Log In" })).toBeVisible();

  // A link into a workspace asks who somebody is, and not which workspace.
  const elsewhere = await (await browser.newContext()).newPage();
  const orders = `http://north-${id}.${new URL(BASE).host}/records/pod.orders`;
  await elsewhere.goto(orders);
  await elsewhere.getByLabel("Email").fill(ann);
  await elsewhere.getByLabel("Password", { exact: true }).fill(PASSWORD);
  await elsewhere.keyboard.press("Enter");
  await expect(elsewhere.getByRole("heading", { name: "Orders", exact: true })).toBeVisible();
  expect(elsewhere.url()).toBe(orders);
  await elsewhere.goto(BASE);
  await expect(elsewhere.getByRole("link", { name: `North ${id}` })).toBeVisible();
  await expect(elsewhere.getByRole("link", { name: `South ${id}` })).toBeVisible();
});

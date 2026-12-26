import { expect, test } from "@playwright/test";
import { makeWorkspace } from "./workspace.ts";

/** A browser gives keys only to pages with https, or on localhost, and only for the address that podzone was told. */
test("somebody adds a passkey and signs in with it", async ({ browser }) => {
  const workspace = await makeWorkspace();
  const page = await (await browser.newContext({ baseURL: workspace.url })).newPage();
  const chrome = await page.context().newCDPSession(page);
  await chrome.send("WebAuthn.enable");
  await chrome.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });

  await page.goto("/login");
  await page.getByLabel("Email").fill(workspace.email);
  await page.getByLabel("Password", { exact: true }).fill(workspace.password);
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();

  await page.goto("/account/security");
  await page.getByRole("button", { name: "Add a passkey" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Name").fill("Laptop");
  await dialog.getByLabel("Password").fill(workspace.password);
  await dialog.getByRole("button", { name: "Add a passkey" }).click();
  // The first key brings codes for the day it is lost.
  await dialog.getByRole("checkbox", { name: "I have saved these codes" }).check();
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(page.getByText("Laptop", { exact: true })).toBeVisible();

  await page.context().clearCookies();
  await page.goto("/login");
  // The page asks for a passkey by itself, and this authenticator says yes at once. Nobody has to press the button.
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
});

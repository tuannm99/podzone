import { randomUUID } from "node:crypto";
import { expect, type Browser, type Page } from "@playwright/test";

/** Of an environment that serves its pages itself, such as https://podzone.example.com. */
const PAGES = process.env.PAGES_URL;
const API = process.env.API_URL ?? PAGES ?? "http://localhost:8090";
/** mockhub, which gets all mails. An environment that others can reach has a token for it. */
const MOCKHUB = process.env.MOCKHUB_URL ?? "http://localhost:8053";
const MOCKHUB_TOKEN = process.env.MOCKHUB_TOKEN;

/** Where people sign in. */
export const BASE = new URL(PAGES ?? "http://localhost:5180").origin;

export type Workspace = {
  /** Where its pages are. */
  url: string;
  /** The first part of it, which no other run has. */
  address: string;
  email: string;
  password: string;
  shop: string;
  /** The owner, signed in and on the first page. */
  page: Page;
  addPartner: (name: string, shipping: number) => Promise<unknown>;
};

type Saved = { id: string; version: number };

async function call<T>(method: string, path: string, body?: unknown, token?: string): Promise<T> {
  const answer = await fetch(API + path, {
    method,
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await answer.text();
  if (!answer.ok) throw new Error(`${method} ${path}: ${answer.status} ${text.slice(0, 300)}`);
  return (JSON.parse(text) as { data: T }).data;
}

export type Mail = { id: string; subject: string; text: string };

/** What came for this address, the newest first. */
export async function mailsTo(email: string): Promise<Mail[]> {
  const found = await fetch(
    `${MOCKHUB}/v1/mail/messages?limit=100&to=${encodeURIComponent(email)}`,
    { headers: MOCKHUB_TOKEN ? { Authorization: `Bearer ${MOCKHUB_TOKEN}` } : {} },
  );
  if (!found.ok) throw new Error(`mockhub: ${found.status}`);
  return ((await found.json()) as { data: Mail[] }).data;
}

/** The token in the link that was mailed. */
export async function mailed(email: string): Promise<string> {
  for (let tries = 0; tries < 30; tries++) {
    const token = /token=([\w.~%-]+)/.exec((await mailsTo(email))[0]?.text ?? "")?.[1];
    if (token) return token;
    await new Promise((done) => setTimeout(done, 500));
  }
  throw new Error(`no mail came for ${email}`);
}

/** Opens an account through the API. sign-in.spec.ts does it with the pages. */
export async function signUp(email: string, password: string, displayName: string) {
  await call("POST", "/auth/signup", { email });
  const token = await mailed(email);
  await call("POST", "/auth/invitations/accept", { token, password, displayName });
}

export async function signIn(page: Page, email: string, password: string) {
  await page.goto(`${BASE}/login`);
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page.keyboard.press("Enter");
}

/** An account with a workspace that has a shop and a partner. Its owner is on the first page. */
export async function makeWorkspace(browser: Browser): Promise<Workspace> {
  const address = `e2e-${randomUUID().slice(0, 8)}`;
  const email = `owner@${address}.example.com`;
  const password = "correct horse battery";
  await signUp(email, password, "Owner");
  const login = await call<{ token: string }>("POST", "/auth/login", { email, password });
  const made = { name: `Test ${address}`, address };
  const { url } = await call<{ url: string }>("POST", "/me/workspaces", made, login.token);

  const context = await browser.newContext({ baseURL: url });
  const page = await context.newPage();
  await signIn(page, email, password);
  // The only workspace opens at once.
  await expect(page.getByRole("heading", { name: "Overview" })).toBeVisible();
  const { hostname } = new URL(url);
  const session = (await context.cookies()).find(
    (one) => one.name === "metap_session" && one.domain === hostname,
  );
  const token = session?.value;

  const store = await call<Saved>(
    "POST",
    "/api/pod.stores",
    {
      data: {
        name: "Main shop",
        shopAddress: "tees",
        mailWhenOrdered: true,
        mailWhenShipped: true,
        mailWhenCancelled: true,
        mailWhenPaidBack: true,
        shippingPrices: [{ region: "US", currency: "USD", price: 5 }],
      },
    },
    token,
  );
  await call(
    "POST",
    `/api/pod.stores/${store.id}/transitions/activate`,
    { version: store.version },
    token,
  );
  const addPartner = (name: string, cost: number) =>
    call(
      "POST",
      "/api/pod.partners",
      {
        data: {
          name,
          partnerType: "print_on_demand",
          supportedRegions: ["us"],
          shippingCostRules: [{ region: "us", cost }],
        },
      },
      token,
    );
  await addPartner("Print Fast", 3.5);
  return { url, address, email, password, shop: "tees", page, addPartner };
}

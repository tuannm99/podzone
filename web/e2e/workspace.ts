import { randomUUID } from "node:crypto";

/** Makes a workspace through the API, as signing up is no part of these tests. */

/** Of an environment that serves its pages itself, such as https://podzone.example.com. */
const PAGES = process.env.PAGES_URL;
const API = process.env.API_URL ?? PAGES ?? "http://localhost:8090";
/** mockhub, which gets all mails. An environment that others can reach has a token for it. */
const MOCKHUB = process.env.MOCKHUB_URL ?? "http://localhost:8053";
const MOCKHUB_TOKEN = process.env.MOCKHUB_TOKEN;

export type Workspace = {
  /** Where its pages are. */
  url: string;
  /** The first part of it, which no other run has. */
  address: string;
  email: string;
  password: string;
  shop: string;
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
async function mailed(email: string): Promise<string> {
  for (let tries = 0; tries < 30; tries++) {
    const token = /token=([\w.~%-]+)/.exec((await mailsTo(email))[0]?.text ?? "")?.[1];
    if (token) return token;
    await new Promise((done) => setTimeout(done, 500));
  }
  throw new Error(`no mail came for ${email}`);
}

export async function makeWorkspace(): Promise<Workspace> {
  const address = `e2e-${randomUUID().slice(0, 8)}`;
  const email = `owner@${address}.example.com`;
  const password = "correct horse battery";
  await call("POST", "/signup/request", {
    email,
    password,
    tenantName: `Test ${address}`,
    displayName: "Owner",
    address,
  });
  const { tenantId } = await call<{ tenantId: string }>("POST", "/signup/verify", {
    token: await mailed(email),
  });
  const login = await fetch(`${API}/auth/login`, {
    method: "POST",
    headers: { "Content-Type": "application/json", "X-Tenant-ID": tenantId },
    body: JSON.stringify({ email, password }),
  });
  const { token } = ((await login.json()) as { data: { token: string } }).data;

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
  await call(
    "POST",
    "/api/pod.partners",
    {
      data: {
        name: "Print Fast",
        partnerType: "print_on_demand",
        supportedRegions: ["us"],
        shippingCostRules: [{ region: "us", cost: 3.5 }],
      },
    },
    token,
  );
  const url = new URL(PAGES ?? "http://localhost:5180");
  url.hostname = `${address}.${url.hostname}`;
  return { url: url.origin, address, email, password, shop: "tees" };
}

import { randomUUID } from "node:crypto";

/** Makes a workspace through the API, as signing up is no part of these tests. */

/** Of an environment that serves its pages itself, such as https://podzone.example.com. */
const PAGES = process.env.PAGES_URL;
const API = process.env.API_URL ?? PAGES ?? "http://localhost:8090";
const MAIL = process.env.MAILPIT_URL ?? "http://localhost:8026";

export type Workspace = {
  /** Where its pages are. */
  url: string;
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

/** The token in the link that was mailed. */
async function mailed(email: string): Promise<string> {
  for (let tries = 0; tries < 30; tries++) {
    const found = await fetch(`${MAIL}/api/v1/search?query=${encodeURIComponent(`to:${email}`)}`);
    const { messages } = (await found.json()) as { messages: { ID: string }[] };
    if (messages[0]) {
      const mail = await fetch(`${MAIL}/api/v1/message/${messages[0].ID}`);
      const token = /token=([\w.~%-]+)/.exec(((await mail.json()) as { Text: string }).Text)?.[1];
      if (token) return token;
    }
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
  return { url: url.origin, email, password, shop: "tees" };
}

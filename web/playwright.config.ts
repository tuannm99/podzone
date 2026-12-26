import { defineConfig, devices } from "@playwright/test";

/**
 * The way of an order through the pages, on a running `make dev`. See e2e/README.md.
 * CHROMIUM is the path of a browser that is there already.
 */
const executablePath = process.env.CHROMIUM;

const server = (cwd: string, port: number) => ({
  command: "pnpm dev",
  cwd,
  port,
  reuseExistingServer: true,
  timeout: 60_000,
});

export default defineConfig({
  testDir: "e2e",
  // The steps need each other: what is ordered in one is sent in the next.
  workers: 1,
  timeout: 60_000,
  expect: { timeout: 15_000 },
  reporter: "list",
  use: {
    ...devices["Desktop Chrome"],
    locale: "en-US",
    actionTimeout: 10_000,
    trace: "retain-on-failure",
    launchOptions: executablePath ? { executablePath } : {},
  },
  // An environment with a PAGES_URL has its own.
  webServer: process.env.PAGES_URL ? undefined : [server(".", 5180), server("../editor", 5181)],
});

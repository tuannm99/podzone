import path from "node:path";
import type { IncomingMessage } from "node:http";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// The ingress of `make dev`. The Host header goes along, as it names the workspace.
const target = process.env.API_URL ?? "http://localhost:8090";

// Pages and API share some paths, such as /admin/users. A browser that opens a page asks for HTML.
function page(request: IncomingMessage) {
  return request.method === "GET" && request.headers.accept?.includes("text/html")
    ? "/index.html"
    : undefined;
}

const api = { target };
const apiOrPage = { target, bypass: page };

export default defineConfig({
  plugins: [react()],
  resolve: {
    // The linked packages have a node_modules of their own.
    dedupe: [
      "react",
      "react-dom",
      "react-router-dom",
      "react-i18next",
      "i18next",
      "@tanstack/react-query",
    ],
  },
  server: {
    port: 5180,
    strictPort: true,
    fs: { allow: [".", "../../platform-ui", "../../design-system"].map((p) => path.resolve(p)) },
    proxy: {
      "/api": api,
      "/metadata": api,
      "/me/": api,
      "/preferences": api,
      "/public": api,
      "/blank-products": api,
      "/tenant-users": api,
      // The sign-in of all workspaces. A browser opens /oauth/authorize, and it is no page of ours.
      "/oauth": api,
      "/.well-known": api,
      "^/auth/(?!oidc/callback)": api,
      // The editor is a project of its own, with its own dev server.
      "/editor": { target: process.env.EDITOR_URL ?? "http://localhost:5181", ws: true },
      "/admin": apiOrPage,
    },
  },
});

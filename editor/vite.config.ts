import path from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { alone } from "./alone.ts";

// The ingress of `make dev`. The Host header goes along, as it names the workspace.
const target = process.env.API_URL ?? "http://localhost:8090";

const api = { target };

const blanks = path.resolve(import.meta.dirname, "../deployments/mockup-templates");

export default defineConfig(({ mode }) => ({
  // On the same address as the workspace, so that the editor shares its login.
  base: "/editor/",
  plugins: [react(), mode === "alone" && alone(blanks)],
  assetsInclude: ["**/*.wasm"],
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
    port: 5181,
    strictPort: true,
    fs: { allow: [".", "../../platform-ui", "../../design-system"].map((p) => path.resolve(p)) },
    proxy:
      mode === "alone"
        ? undefined
        : {
            "/api": api,
            "/metadata": api,
            "/me/": api,
            "/preferences": api,
            "/public": api,
            "^/auth/(?!oidc/callback)": api,
          },
  },
}));

# Podzone web

The web app for the service on metap, see [ADR-0011](../docs/08-adr/ADR-0011-web-app-react-on-platform-ui.md).

## Run

Until `@metap/ui` and `@metap/platform-ui` are on npm, check out `metap-org/design-system` and `metap-org/platform-ui`
next to this repository, both on `main`. Then:

```bash
(cd ../../design-system && pnpm install && pnpm build)
(cd ../../platform-ui && pnpm install)
pnpm install
make -C .. dev   # in another terminal: the server
pnpm dev                      # http://localhost:5180
```

Sign up there, open the link from the mail on http://localhost:8686, and make a workspace. It opens at
`http://<address>.localhost:5180`.

Before a commit: `pnpm format:check && pnpm lint && pnpm test && pnpm build`. With `make dev` running, `make e2e` follows an order
through the pages in a browser, see [e2e](./e2e/README.md).

## Rules

- A page puts parts of `platform-ui` together. A button, an input or a table comes from `@metap/ui`, and
  `pnpm lint` refuses the plain elements. What another app could use too belongs in one of both, see
  [PZEP-0072](../docs/09-pzep/PZEP-0072-shared-parts-in-the-core.md).
- A page starts with `PageHeader` and follows the principles of [PZEP-0070](../docs/09-pzep/PZEP-0070-one-design-for-all-pages.md).
- Calls go through `apiFetch` or the hooks of `platform-ui`.
- Texts are in `src/texts.ts`, in English and Vietnamese. Names of entities, fields and values are in `src/labels.ts`.
- Products, stores and partners have the screens that `platform-ui` makes from metadata. Orders and fulfillments change
  through actions only, so they have pages of their own in `src/orders`.
- Files of a spreadsheet are written and read in the browser, with the CSV functions and `ImportPage` of `platform-ui`: the work and the invoices of a partner in
  `src/partners`, the orders of another shop in `src/orders/importing.ts`, and its products in
  `src/products/importing.ts`. `src/products/exporting.ts` writes products for Shopify. Products like one that exists come from `src/products/similar.ts`. The server gets one
  call for each record or order.
- The first page, `src/overview`, counts nothing itself. It asks metap for grouped numbers, which respect the rights of
  the reader.
- The design editor is a project of its own in [`editor/`](../editor/README.md). `pnpm dev` passes `/editor` on to its
  server, `EDITOR_URL`, or port 5181.
- `/admin/*` are pages and API at the same time. A browser that asks for HTML gets the page.
- The base address and a workspace are the same app with other pages, see `src/App.tsx`. Signing in, the list of workspaces and the account are only at the
  base address, and come from `platform-ui`.

`VITE_BASE_DOMAIN` is the domain the addresses are under, `localhost` when not set. It is `TENANT_BASE_DOMAIN` of
`tenant-manager`.

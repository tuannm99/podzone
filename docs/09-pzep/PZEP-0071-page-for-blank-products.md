# PZEP-0071: A page for blank products

## Status

Implemented, 2026-12-25. Phase 10 of [PZEP-0066](./PZEP-0066-ten-phases.md).

## Requirement sources

- The owner, 2026-12-25: all phases of PZEP-0066, of which this one lets people of the platform add a product, its photos and its
  print areas without a new version of podzone.

## Problem

A blank product was a folder in this repository with a `manifest.json` and up to 60 pictures. To add one, somebody drew masks and
shading, wrote corners as numbers, and released a new version.

## Decisions

| Question | Decision |
|---|---|
| Where | `platform.<base domain>`. No workspace can have this address. The edge sends it to `catalog manage`, a program of its own from the image of `catalog` |
| Who | Accounts of its own: another database, other keys. An owner of a workspace is nobody there, and the other way round. The role `catalog_editor` adds and publishes products, an admin also invites people |
| What it is made of | metap, as podzone: the record `cat.products` with history, roles and accounts. One database, `catalog`, and no workspaces |
| What if it is away | Nothing changes for others. It writes files in the storage, and `catalog` reads those as before, without a database |
| Two sources | `catalog import` writes `catalog/latest.json`, and the page writes `catalog/made.json`. Each file has one writer, so none undoes the other. The page cannot take the key of a product from a folder |
| Publishing | `publish` checks everything as `import` does, and writes a new version whose id is the hash of its content. A design keeps the version that it was made with |
| When the list is written | Every 5 seconds from the database, so it is right again after a crash between both |
| Withdrawing | The product leaves the list. Its versions stay, as designs use them |
| Photos | The browser cuts the middle to 2000 x 2000 pixels and turns a photo of a phone upright. The server takes nothing else, up to 30 MB |
| Shading and folds | Made from the photo: what is darker than its surroundings is a shadow, and a change of the light is a slope. Drawn layers are still better, and a product from a folder keeps them |
| Masks | Not needed. Without one, ink can be on the whole print area. A color then needs a photo of its own, as nothing says what to tint |
| Judging the result | "Test print" draws a line each inch with the same code as the mockups |

## Contract

`catalog manage`, at `platform.<base domain>`. All but the first need a login.

| Route | |
|---|---|
| `GET /public/workspace` | `{"data": {"id", "blankProducts": true}}`. The web app shows other pages then |
| `/api/cat.products` | The records, as with each entity of metap |
| `POST /api/cat.products/{id}/actions/publish`, `.../withdraw` | |
| `POST /blank-products/files?kind=photo` or `mask`, `layer` | The picture as the body. Answers `{file, shading, displacement}`, the last two only for a photo |
| `POST /blank-products/links` | `{files}`. Links to them for an hour |
| `POST /blank-products/test-print` | `{view, sides, color}`. Answers a JPEG |

## Checked on the Docker dev

- A hoodie with two photos and two print areas, only with a browser: a photo took about a second, and the product was in the
  list that the editor reads 30 seconds after publishing.
- `make dev-check` adds a product, publishes and withdraws it, and tries accounts of a workspace there and the other way round.

## Not in here

- **Kubernetes was not tried.** The manifests are valid, and the page is off in all environments, see
  [Deployment](../03-architecture-detail-design/10-deployment.md).
- Files that nobody uses any more stay in the storage, such as a photo that was replaced before publishing.
- Drawing a mask on the page.
- Photos of real products and phones were not tried yet, only the samples of the repository.

## Verification

```bash
go test ./internal/catalog/...
cd web && pnpm test && pnpm build
make dev-check
```

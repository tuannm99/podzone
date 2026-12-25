# PZEP-0064: The blank products as a program of their own

## Status

Implemented, 2026-12-25. The owner asked for the product catalog as a service of its own. What that covers, and the choices
below, are the agent's.

## Requirement sources

- The owner, 2026-12-25: "the other part is product catalog, right? Make it another service".
- [PZEP-0028](./PZEP-0028-mockup-views-and-design-editor.md): blank products, and the trial without a login.
- [PZEP-0063](./PZEP-0063-pods-of-a-cell.md): each cell has its own podzone and database.

## Which catalog

| | Blank products: a T-shirt, its photos, sides and colors | Products of a store: title, variants, prices |
|---|---|---|
| Belongs to | everybody | one workspace |
| Changes | with a new version of podzone | all day |
| Read by | the editor, guests without a login, the drawing of images | orders, reports, checkout, the shop |
| Written together with | nothing | orders, designs and approvals, in one transaction |
| Now | `catalog` | stays in podzone |

To move the second one would turn transactions into messages between services: an order could then name a price or a variant
that is gone.

## Problem

- Each cell kept its own copy of the blank products, imported by its own job.
- podzone, which has all data of the workspaces, answered guests of the trial, who need none of it.

## Design

```mermaid
flowchart LR
    B["Browser: editor, trial"] --> E["podzone-edge"] -->|"/public/product-templates"| C["catalog"]
    J["setup job: catalog import"] --> S[("storage")]
    C --> S
    P["podzone and its worker"] -->|"one version by its id"| S
    B -->|"photos, with links that end"| S
```

| Choice (agent) | Why |
|---|---|
| No database. A version is a file `catalog/<id>.json`, and `catalog/latest.json` names the newest ones | Only the import writes, and a version never changes. A database would need migrations, a login and copies for six rows. It gets one when people edit products in a page |
| podzone reads a version from the storage, and never asks `catalog` | Designs and images go on while `catalog` is away. The file is the contract between the two. Before, a cell read the versions of another one like that already |
| The routes and answers stay | The editor needs no change |
| One import at a time, by the setup job | Two at once could forget one name in `latest.json`. The next import puts it back |
| An answer is kept for 30 seconds, and does for 10 minutes while the storage is away | A product has a hundred links to sign. They work for 30 minutes |
| All who ask the same at once wait for one answer. After a failure of the storage, old answers go out for 2 seconds before it is asked again | Added on 2026-12-25. When an answer had ended, 500 questions at once read the storage 500 times |
| At most 16 unknown ids are looked up at once in each copy. More get 503 | Added on 2026-12-25. Anybody can invent ids, and each was a question to the storage. An id that a copy knows needs no storage |
| `podzone publish-templates` hands over what `pod.mockup_templates` has | Designs use old versions. The table goes in a later version |

### Contract

| | |
|---|---|
| `GET /public/product-templates`, `…/{id}` | As before. New: 503 `unavailable` when the storage is away, or too many unknown ids are asked for. Port 4006, with `/health`, `/ready`, and `/metrics` with `catalog_answers_total` |
| `catalog import <folder>...` | In place of `podzone import-templates`, which is gone |
| `podzone publish-templates` | New, run by the setup job |

The program has the key of the storage, as the import writes. A key that may only read is enough for serving.

## Upgrade

`make k8s` starts `catalog` before the other programs. While they are replaced, an old `podzone-edge` can send a question to a
new podzone, which answers 404. The editor then shows an error for some seconds. This happens once.

## Not in here

- A page to add or change blank products. They are folders in the repository.
- A rate limit in the program. The ingress has a rough one. Before, that of podzone counted.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | The routes answer as before, also for old versions | `catalog`, `make dev-check` |
| 2 | Designs, images and approval work with a version of `catalog` | `media`, `make dev-check` |
| 3 | Versions in the old table are found, and nothing newer is replaced | `media/templates` |
| 4 | An answer survives a short absence of the storage | `catalog` |
| 5 | Many questions at once, or invented ids, do not become as many questions to the storage | `catalog` |

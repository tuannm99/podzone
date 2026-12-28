# Podzone

A platform for print-on-demand sellers: a workspace has stores, a store has products with its own designs, and orders go
to partners who print and ship them. It is also a place to learn and try things, so it is not a finished product.

It is built on [metap](https://github.com/metap-org/metap), which makes tables, REST routes, permissions and history from
the records that we declare, and on [tenant-manager](https://github.com/metap-org/tenant-manager), which gives each
workspace a database of its own.

## What works today

- **Accounts and workspaces**: sign up, invite members, password reset, second factor, roles for one store or for all.
- **Stores, partners, products**: products with variants, costs and prices.
- **Orders**: an order with lines, divided among partners, with production, shipment, problems and costs.
- **Design editor**: layers, text, shapes, pen, masks, retouching, warp, effects, background removal and Photoshop files,
  all in the browser.
- **Mockups**: our own product photos in several views and colors, and print files at 300 DPI.
- **Trial**: anyone can try the editor for 30 minutes without an account.
- **Public page**: an active store with an address shows its products, photos and prices to everybody.
- **Page for the buyer**: a secret link shows how far an order is, with its tracking numbers.
- **Remove the buyer**: takes the name, the contact, the address and the notes out of an order that is done.

Not built yet: orders and payments of buyers, and connections to marketplaces, shipping companies or print partners.

## Quick start

You need Docker with Compose, Node.js 24, pnpm and `make`.

```bash
make dev         # the services; the first build takes long, as it also builds mockhub
make dev-check   # in another terminal: checks that workspaces and stores are apart
make e2e         # the same: an order from the shop to the paid invoice, in a browser
make break       # stops one part after the other while buyers order, and counts the orders
make watch       # Grafana on http://localhost:3000, and alerts on http://localhost:9090/alerts
make alerts-try  # what alerts send to Telegram, Slack, mail and SMS
make load        # how many requests it can take, next to the run before
make dev-down    # stops it
```

Then start the web app as [`web/README.md`](web/README.md) says, and the editor as [`editor/README.md`](editor/README.md)
says. There is no demo account: sign up at <http://localhost:5180/signup>.

| Address | What |
|---|---|
| `http://localhost:5180` | web app. A workspace is at `http://<address>.localhost:5180` |
| `http://localhost:5180/editor/try` | trial of the design editor |
| `http://localhost:8686` | [mockhub](https://github.com/tuannm99/mockhub), which gets every mail and SMS, and the alerts of `make watch` |
| `http://<address>.localhost:8090` | the API |

## Folders

| Folder | Content |
|---|---|
| `cmd/podzone`, `internal/podzone` | [the service](docs/03-architecture-detail-design/services/podzone/README.md): records, rules, actions, jobs |
| `cmd/catalog`, `internal/catalog` | [blank products](docs/09-pzep/PZEP-0064-catalog.md) that designs are printed on, and the [page](docs/09-pzep/PZEP-0071-page-for-blank-products.md) to add them |
| `cmd/storefront`, `internal/storefront` | [public pages of shops](docs/09-pzep/PZEP-0049-storefront.md) from a cache |
| `cmd/checkout`, `internal/checkout` | [orders of buyers](docs/09-pzep/PZEP-0053-checkout.md) and their payments, which are a mock |
| `internal/checkoutpb` | the gRPC contract between it and the service: `make proto` |
| `internal/stream` | the [events](docs/09-pzep/PZEP-0050-events-through-kafka.md) that both exchange through Kafka |
| `cmd/podzone-load` | puts load on the dev: `make load` |
| `pkg/testkit` | a Postgres and a Kafka for tests |
| `web/` | the web app (React) |
| `editor/` | the design editor (React), built on its own |
| `deployments/` | Docker Compose, Kubernetes, what the check from outside asks (`outside/`), the proxy with the web pages (`edge/`), photos of the blank products |
| `scripts/` | the check of the development stack, and the 3D scenes of the blank products |
| [`switchyard/`](switchyard/README.md) | Rust. Sends each request to the [cell](docs/09-pzep/PZEP-0063-pods-of-a-cell.md) of its workspace, when each cell has its own programs. |

## Development

You need Go 1.26. Many Go tests start Postgres in a container. The Go tools are pinned in `go.mod` and run with `go tool`.
`make help` lists all commands.

```bash
make test
make lint
make fmt
go run ./cmd/podzone migrate generate <name>   # after a change of the records; read the SQL
```

`web/` and `editor/` each have `pnpm format:check`, `pnpm lint`, `pnpm test` and `pnpm build`.

CI checks formatting, lint and builds. It does not run the tests, so run them before you push.

## Deployment

`deployments/kubernetes` has the manifests: `staging`, `onprem` and `cloud`. None has run on a
cluster yet. See [Deployment](docs/03-architecture-detail-design/10-deployment.md).

## Documentation

Start with the [documentation index](docs/README.md).

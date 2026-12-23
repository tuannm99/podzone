# Podzone

A platform for print-on-demand sellers: a workspace has stores, a store has products with its own
designs, and orders go to partners who print and ship them. It is a Go monorepo with one Angular
app. It is also a place to learn and try things, so it is not a finished product.

## What works today

- **Accounts**: sign up, email verification, password reset, Google sign-in (needs your own client).
- **Workspaces and stores**: create a workspace, invite members, request a store. Each store gets its
  own place in the database by itself.
- **Products and orders**: products with variants, orders with lines, one fulfillment order for each
  partner, and its production, shipment, problems and costs.
- **Mockups**: our own product photos in several views and colors, and print files at 300 DPI.
- **Design editor**: layers, text, shapes, pen, masks, retouching, warp, effects, background removal and
  Photoshop files, all in the browser.
- **Trial**: anyone can try the editor at `/design` for 30 minutes without an account.
- **Admin console**: review of store requests, organizations, roles and policies.

Not built yet: the storefront for buyers (`cmd/storefront` is a placeholder), payments, and
connections to marketplaces, shipping companies or print partners.

The state of each proposal is in the [PZEP index](./docs/09-pzep/README.md).

## Quick start

You need Docker with Compose, and `make`.

```bash
make docker-dev        # everything, with hot reload; the first build takes a while
make docker-dev-down   # stop it
```

Then open <http://localhost:3004>. The stack creates a demo workspace with a store. Sign in as
`devowner` with the password `DevPass123!`. These are for local use only.

| Address | What |
|---|---|
| <http://localhost:3004> | web app |
| <http://localhost:3004/design> | trial of the design editor |
| <http://localhost:8025> | Mailpit, which catches every email |
| `localhost:9080` | APISIX, the API gateway |
| `localhost:8080` | gRPC gateway |

The new stack on metap runs on its own, see [its design](docs/03-architecture-detail-design/services/podzone/README.md):

```bash
make docker-dev-metap         # http://<workspace>.localhost:8090, mails on http://localhost:8026
make docker-dev-metap-check   # tests that workspaces and stores are apart
make docker-dev-metap-down    # stop it
```

Start less with `PROFILE`, for example `make docker-dev PROFILE=iam,frontend-v2`. The profiles are
`iam`, `onboarding`, `backoffice`, `frontend-v2` and `full`. `make help` lists all commands.

If your Postgres volume is older than the Design service, create its database once:

```bash
docker compose -f deployments/docker/infras.yml exec postgres createdb -U postgres design
```

## Services

| Service | Folder | Owns | API |
|---|---|---|---|
| Podzone | `cmd/podzone` | stores and partners on metap, not used by the web app yet | REST |
| Auth | `cmd/auth`, `cmd/auth-worker` | people, sessions, tokens | gRPC |
| IAM | `cmd/iam`, `cmd/iam-worker` | organizations, workspaces, members, roles, policies | gRPC |
| Onboarding | `cmd/onboarding` | store requests and where a store keeps its data | HTTP |
| Backoffice | `cmd/backoffice` | products, orders, fulfillment | GraphQL |
| Partner | `cmd/partner` | print and shipping partners of a store | gRPC |
| Design | `cmd/design`, `cmd/design-worker` | uploaded files, drafts of designs, guest sessions | gRPC |
| Mockup | `cmd/mockup`, `cmd/mockup-worker` | templates, mockup images, print files | gRPC |
| gRPC gateway | `cmd/grpcgateway` | nothing; HTTP for the gRPC services | HTTP |

Tools for the command line: `cmd/iam-bootstrap` (first platform admin), `cmd/mockup-templates` and
`cmd/design-admin`.

Behind them: PostgreSQL with PgBouncer, MongoDB, Redis, Kafka, etcd for APISIX, and S3 storage
(SeaweedFS in development).

## Folders

| Folder | Content |
|---|---|
| `api/` | protobuf contracts |
| `cmd/`, `internal/` | services: how they start, and their code |
| `pkg/` | code that several services share |
| `web/` | the web app for the stack on metap (React), see [its README](web/README.md) |
| `editor/` | the design editor for the stack on metap (React), built on its own, see [its README](editor/README.md) |
| `frontend-v2/` | the old web app (Angular), frozen |
| `frontend/` | the old web app (SolidJS), frozen and only for reference |
| `deployments/` | Docker Compose, Kubernetes, the proxy with the web pages (`edge/`), photos of the product templates |
| `nextgen-gateway/` | an experiment with a gateway in Rust, not in use |
| `scripts/` | development data, and the 3D scenes of the product templates |

## Development

You need Go 1.26, Node.js 24 and Docker; many Go tests start databases in containers. The Go tools are
pinned in `go.mod` and run with `go tool`.

```bash
make test        # all Go tests
make lint
make fmt
make vulncheck
make proto       # after a change in api/proto
make gql-backoffice
make mocks-gen

cd frontend-v2
npm ci
npm run format:check
npm run build
npm run test
```

CI checks formatting, lint and builds. It does not run the tests, so run them before you push.

## Deployment

`deployments/kubernetes/staging` has manifests for all services, workers and setup jobs. They have not run
on a cluster yet, and there are none for production. See
[Deployment](./docs/03-architecture-detail-design/10-deployment.md) and the notes on
[setting up a k3s cluster](./docs/10-knowledge-base/staging/k3s-cluster-setup.md).

## Documentation

Start with the [documentation index](./docs/README.md).

- [Vision](./docs/00-project-vision/README.md) and [requirements](./docs/01-srs/README.md)
- [Architecture](./docs/02-architecture-overall/README.md): context, containers, who owns which data
- [Detail design](./docs/03-architecture-detail-design/README.md), with a page for
  [each service](./docs/03-architecture-detail-design/services/README.md)
- [Decisions (ADR)](./docs/08-adr/README.md) and [proposals (PZEP)](./docs/09-pzep/README.md)
- [Rules for people and agents](./docs/00-governance/README.md)

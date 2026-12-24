# PZEP-0031: Workspaces, stores and the full move to metap

## Status

Accepted by the project owner, 2026-12-23, with all three [choices](#choices) as proposed. It details steps 2 to 6 of
[PZEP-0030](./PZEP-0030-move-to-metap.md), whose step 1 is done. Step A is [done here](#step-a) and waits for releases.

## Summary

- **A workspace is a tenant.** It has its own database, accounts and members. Nothing in our code filters by it.
- **A store is a scope inside the workspace.** It is a row, not a database. Everything a store owns carries `storeId`,
  and metap uses this field to limit a person to some stores.
- metap can do most of this today. It needs changes in three rounds, and the first has only small ones.
- The move has five steps. An old service goes in the same step as its replacement works, not at the end.

## Workspace and store

```mermaid
flowchart TB
    TM[("tenant-manager: list of workspaces and their addresses")]
    subgraph W1["Workspace acme = database tenant_1"]
        A1["Accounts, sessions, members, roles, audit"]
        P1["Partners, own templates"]
        S1["Store Main: products, designs, orders"]
        S2["Store Kids: products, designs, orders"]
    end
    subgraph W2["Workspace beta = database tenant_2"]
        X["The same tables, other data"]
    end
    TM --> W1
    TM --> W2
```

| | Workspace | Store |
|---|---|---|
| In metap | tenant | scope of the type `store` |
| Kept apart by | the database. A query cannot reach another one | the permission check on `storeId` |
| Made by | signup, in `tenant-manager` | `POST /api/pod.stores`, by an admin, at once |
| Chosen by | the address, `acme.podzone.example`, then the token | the page, `/stores/{id}`. It is a filter, not a right |
| A person | one account for each workspace | one account, with a role in each store |

Why a store is not a tenant: people move between the stores of a workspace all day, partners are shared, and reports
go over all stores. With a tenant for each store, each of these would cross databases and accounts.

### Where a record belongs

| Belongs to | Records | Rule |
|---|---|---|
| Platform | workspaces, signups. Built-in mockup templates | `tenant-manager`. The templates are files in the image |
| Workspace | members, roles, partners, the workspace's own templates | no `storeId` |
| Store | products, variants, designs, revisions, renders, orders, lines, shipments, settlements | `storeId` |

### Rules for a record of a store

One helper in `internal/podzone/entities` applies the first four, so no entity can forget one.

1. `storeId` is a required, indexed reference to `pod.stores`.
2. The entity declares `metadata.Scope("store", "storeId")`. Without it a role in a store reaches none of its records.
3. Unique fields are unique together with `storeId`, such as the SKU.
4. `storeId` cannot change after the record is made.
5. Child records carry it too. An order line has the `storeId` of its order, set by our code and not by the client.
6. A reference stays in the store: a line of store A cannot name a product of store B.

Rule 6 is **not** checked by metap today, see [what we tried](#what-we-tried).

### Roles

A person has roles for the whole workspace, and roles in single stores. metap adds them up for each store and does not
let a role in one store reach another.

| Role | Held in | Can do |
|---|---|---|
| `admin` | workspace | everything, and only an admin gives roles |
| `member` | workspace | read partners and templates. Nothing that belongs to a store |
| `store_manager` | store | everything in the store, read and change the store itself |
| `designer` | store | products and designs |
| `operator` | store | orders, routing, shipments |
| `viewer` | store | read |

A role that is held in the workspace works in **all** stores. So `member` must never get rights on a store's records,
and a test checks this for each entity. Every person in a store also needs `member`, or the partner list is empty.

### One program that runs twice, one database for each workspace

[ADR-0010](../08-adr/ADR-0010-design-service-and-guest-sessions.md) wants designs apart from orders, so that heavy work
does not slow them down. The editor draws in the browser, so the heavy work of the server is only to check pictures and
to render. These are jobs, and `podzone` runs a second time only for them. A second program with the same entities and
migrations would separate nothing more. A design refers to a product with a foreign key.

### Guests of the design editor

A guest has no workspace, and nothing of a guest reaches the server. The work stays in the browser. The server gives
everybody the blank products, with links to the photos that end after 30 minutes.

The trial is at `/editor/try` on the base domain. To keep a design, a guest types the address of a workspace. The trial
opens `/editor/take-over` there and sends the work from window to window, as a browser keeps the data of each address
apart. After the sign-in it becomes a draft product with the design.

## What we tried

Run on metap 1.2 with a store, products and order lines, by a person with a role in store A only:

| Case | Result |
|---|---|
| Lists and reads show store A only | Yes. Also covered by the tests of metap |
| Same product name in two stores, not twice in one | Yes |
| A person with a role in one store makes a new store | Refused |
| **A line in store A names a product of store B** | **Accepted.** Needs a change |
| **A reference to a record that does not exist** | Refused, but as a raw database error and not as a wrong field |

## Changes in metap

### Round 1, before the web app

| Repository | Change | Size |
|---|---|---|
| metap | Accounts in the workspace's database, [PR 193](https://github.com/metap-org/metap/pull/193) | open for review |
| metap | A reference can be limited to the same scope: `RefField(...).SameScope("store")`, checked by the database | medium |
| metap | A reference to nothing is a `validation_failed` on the field | small |
| metap | A request without `X-Tenant-ID` finds its workspace by the address, with `Lifecycle.TenantForHostname`, which exists | small |
| metap | `app.Options` takes the store of connection strings. `RABBITMQ_URL` is optional | small |
| tenant-manager | Signup asks for a short name and sets the address of the workspace | small |
| tenant-manager | The registry can be imported without its entities. A release with a version | small |
| design-system, platform-ui | Published to npm | small |
| platform-ui | The members screen gives a role in one store. The server can do it, no screen does | medium |

### Round 2, before orders and media

| Repository | Change | Size |
|---|---|---|
| tenant-manager | `migrate-tenants`: a new version migrates all workspaces, one after the other, and reports which failed | medium |
| metap | Signed links for upload and download in `ObjectStore` | small |
| metap | A queue for long jobs, over all workspaces, with retries | large |

The queue is one table in the database of the service, with the workspace in each job, so a worker asks one database and
not all. A job goes there through the outbox of the workspace, so a rolled back change leaves no job.

### Round 3, before many workspaces

| Repository | Change | Reason |
|---|---|---|
| metap | The audit loop only asks workspaces in use, and sweeps the others now and then | Done in step C, see [many workspaces](#many-workspaces) |
| metap | Month partitions of the audit table in the workspace databases | Done, [metap 200](https://github.com/metap-org/metap/pull/200). After the first year all entries went to one partition |

Connections are the limit of this design. Each program keeps a pool for each workspace in use. `pool_max_conns` in
`TENANT_DSN_TEMPLATE` limits it. See [what we measured](#many-workspaces).

## Steps

| Step | Work | Goes away | Done when |
|---|---|---|---|
| A. Base | Round 1. The helper for records of a store, roles, addresses such as `acme.localhost` in Docker dev | the patch in this repository | Two people with roles in different stores see only their own, tested for each entity and role |
| B. Web app | New ADR for React. `web/` with sign-in, members, stores, partners | Auth, IAM, Onboarding, Partner, Mongo, Kafka | The first flow in a browser, with pictures for the owner |
| C. Orders | Round 2 without the queue. Products, variants, orders, routing, exceptions, shipments, settlement. Our domain code moves as it is, 2,100 lines of old database code do not | Backoffice, gRPC, GraphQL | The old tests of our rules pass on the new service |
| D. Media | The queue. Mockup, designs, guests. `editor/`, a React project with its own build and image | Mockup, Design, their old workers | A design is drawn, rendered and approved. A guest can try it |
| E. End | Round 3, staging manifests, docs | APISIX, etcd, `frontend-v2`, `frontend`, `pkg` | Docker dev has PostgreSQL, S3 and our programs |

From step B until D the old web app does not work, because Auth and IAM are gone. This is why nothing new goes into the old
code. If the owner needs a working demo in that time, the old services stay until D instead.

### Backoffice on metap

| Today | Then |
|---|---|
| Lists, reads and simple changes | made by metap from the entity |
| `advanceRoutedOrder`, `forceReroute`, shipment, settlement, exception | declared actions, which call our domain code |
| Order, its lines and its activity in one transaction | one `Step` of an action |
| Activity log | the audit trail of metap, plus notes of operators as a record |
| Money in cents | money of metap, `numeric(18,4)`. Our code still counts in cents and converts in one place |

## Choices

All accepted.

1. **GraphQL** goes. Its only user is the old web app, and the new one gets lists and forms from REST. Its
   23 operations become about 12 actions.
2. **A new store works at once**, without a request and an approval. Onboarding has an approval today because a store
   needed a place for its data. If approval is a business rule, it becomes a status before `draft`.
3. **The old web app stops working in step B**, and comes back as the new one, screen by screen.

## Step A

| Repository | Pull request |
|---|---|
| metap | [193](https://github.com/metap-org/metap/pull/193), then [194](https://github.com/metap-org/metap/pull/194) on top of it |
| tenant-manager | [22](https://github.com/metap-org/tenant-manager/pull/22) |
| design-system | [12](https://github.com/metap-org/design-system/pull/12) |
| platform-ui | [43](https://github.com/metap-org/platform-ui/pull/43) |

Podzone builds with commits of the first two. The patch, our own query for workspaces and the made-up address of
RabbitMQ are gone. Left for the owner: merge, make the releases, publish the two packages to npm. Then `go.mod` moves to
the releases. Step B needs the npm packages.

## Step B

**Started.** [`web/`](../../web/README.md) has sign-up, sign-in, stores, partners, members, roles and policies, and
works against Docker dev. The old services and the old web app still run.

Workspaces with an address of their own needed two more changes, both on top of the pull requests of step A:

| Pull request | Change |
|---|---|
| [metap 195](https://github.com/metap-org/metap/pull/195) | Links in mails, security keys and passkeys work at the address of the workspace |
| [platform-ui 44](https://github.com/metap-org/platform-ui/pull/44) | The sign-in form shows no error before the person did anything |

Left: the packages on npm, `web/` in CI and Docker, then removing Auth, IAM, Onboarding, Partner, Mongo and Kafka. The
old services go after step C, not before it, because the Backoffice needs Auth and IAM until then.

## Step C

**Backend and screens done.** The records and actions are in the
[description of the service](../03-architecture-detail-design/services/podzone/README.md). The rules came over with their
tests. Different from the old Backoffice:

- The email, phone and address of a buyer are a table of their own.
- The history of a record takes the place of the activity log and the notes.
- Many orders at once, cancelling an order and the design of a product are not there. The old one could not cancel
  either, and designs come in step D.

Left: remove the old services in one go.

### Many workspaces

Docker dev with 512 MB for PostgreSQL. A script makes workspaces and reads the stores of each.

| | metap before | metap 196 |
|---|---|---|
| Reached | about 36 workspaces. Then PostgreSQL ran out of memory and restarted | 88 workspaces |
| Connections while 52 are in use | not reached | 87 to 100 |
| Connections after 10 quiet minutes | at least one for each workspace, and more with time | 0 |
| A read, half of them within | 20 ms | 9 to 35 ms |

So what counts is how many workspaces work at the same time, about 2 connections for each. The next limit is
`max_connections`, and then a connection pooler such as PgBouncer.

This brought four more pull requests:

| Pull request | Change |
|---|---|
| [metap 196](https://github.com/metap-org/metap/pull/196) | A pool closes after 10 quiet minutes. The audit loop only asks workspaces in use |
| [metap 197](https://github.com/metap-org/metap/pull/197) | A restart of PostgreSQL is an error 503. It signed everybody out before |
| [tenant-manager 23](https://github.com/metap-org/tenant-manager/pull/23) | `migrate-tenants` brings the workspaces that exist to a new version. Docker dev runs it at each start |
| [metap 198](https://github.com/metap-org/metap/pull/198), [199](https://github.com/metap-org/metap/pull/199) | The queue for long jobs and the signed links, for step D |

## Step D

- Pictures, designs, revisions and their images are records of a store, see
  [the service](../03-architecture-detail-design/services/podzone/README.md). Only actions and jobs write them.
- The rules and the drawing came from Mockup and Design with their tests. The copies of pictures between these two
  services are gone, and so are their queues, their gRPC and their clean-up programs.
- An order line names the approved revision, so the printer gets the file that somebody approved.

## Step E

- `deployments/edge` serves the pages in place of APISIX, and `deployments/kubernetes/staging/metap` has the manifests. They
  were tried with Docker, not on a cluster.
- The old services, both old web apps, the shared packages but `pkg/testkit`, their contracts, containers, manifests and
  docs are removed. [STATUS_CURRENT](../STATUS_CURRENT.md#not-carried-over) lists what the new service does not have.
- Docker dev has PostgreSQL, S3, a mail catcher and our programs.

## Risks

- metap has no product yet with a database for each tenant. We find its gaps first, as in step 1.
- A wrong or missing scope shows records of another store. The helper and the test for each entity are the guard.
- Three repositories are released in order: metap, then `tenant-manager`, then Podzone.

## Not decided here

- The public shop for buyers, with the address of a store. It needs a map from an address to a workspace and a store.
- Third-party platforms, and plans with limits such as a number of stores.

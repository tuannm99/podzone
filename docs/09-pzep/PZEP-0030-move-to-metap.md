# PZEP-0030: Move Podzone onto metap

## Status

Approved by the project owner on 2026-12-23, with the three [choices](#choices) below. Step 1 is done, see
[its result](#result-of-step-1).

Compared: Podzone at `ece1510`, [metap](https://github.com/metap-org/metap) v1.2.0, and `tenant-manager`,
`design-system` and `platform-ui` as of the same day.

## Summary

The two do not match yet. The base is the same: Go 1.26, PostgreSQL, S3 storage, an outbox, services that own
their data. Four things differ at the core: how accounts and workspaces relate, the protocol between services,
the message broker, and the UI framework.

metap can replace most of the code for records, permissions, sign-in and admin screens. It has nothing for the
design editor, the rendering of mockups, or the rules for routing and fulfillment. These stay our code.

Podzone can run on PostgreSQL as its only database.

## Comparison: backend

"Fits" means a move without a change of behavior. "Differs" means both have it, in another shape.

| Topic | Podzone | metap | Result |
|---|---|---|---|
| Language, module | Go 1.26.12 | Go 1.26.12, public module, Apache 2.0 | Fits |
| Database | PostgreSQL, and Mongo for Onboarding | PostgreSQL | Fits, Mongo goes with Onboarding |
| Access to it | `lib/pq` and `sqlx`, SQL written by hand | `pgx`, SQL made from the entity | Differs |
| Migrations | goose, one job for all services | `migrate generate`, `up`, `down` for each service, reviewed | Differs |
| Start of a service | fx modules | `app.Main(app.Options{...})` | Differs |
| Configuration | YAML with variables | the same idea | Fits |
| Lists: filter, sort, pages | `pkg/collection` and SQL for each service | made from the entity | Fits, less code |
| API | gRPC with an HTTP gateway, GraphQL in Backoffice | REST with JSON only. gRPC and GraphQL were removed on purpose | **Differs** |
| Events | Kafka, outbox, inbox | RabbitMQ, outbox. `RABBITMQ_URL` is required at start | **Differs** |
| Token | HS256, one shared secret | RS256 or EdDSA with public keys | **Differs** |
| Id of a user | a number | a UUID | **Differs** |
| Passwords | bcrypt | argon2id only | **Differs** |
| Session in the browser | token in local storage | `HttpOnly` cookie and a CSRF header | **Differs** |
| Account | one account, many workspaces | one account for each tenant, no switching | **Differs** |
| Isolation | one schema for each workspace (Backoffice), `workspace_id` elsewhere | one database for each tenant | **Differs** |
| Permissions | IAM in the style of AWS: policies, groups, boundaries, organizations, assumed roles | roles, policies with conditions, roles inside a scope | Differs, metap has less |
| Audit | log tables in Auth and IAM | every change, in a chain of hashes | metap has more |
| Sign-in | password, Google, email links | also second factor, passkeys, SAML, SCIM | metap has more |
| Files | links signed for the browser (`pkg/pds3`) | `ObjectStore` with put and get. No signed links | **Missing in metap** |
| Background jobs | job tables in Mockup and Design | cron and scheduler. No queue for long jobs | Stays ours |
| Money | whole cents | `numeric(18,4)` | Differs, converted in one place |

### Packages

| Podzone `pkg` | In metap |
|---|---|
| `collection`, `ddd`, `pdsql`, `pdserver`, `pdhttp`, `pdlog`, `pdconfig`, `pdglobalmiddleware`, `pdauthn`, `pdpprof`, `testkit` | `query`, `action`, `db`, `app`, `kit/httpx`, `config`, `auth`, `testkit` |
| `messaging`, `pdkafka` | `messaging/outbox`, `messaging/eventbus`, on RabbitMQ |
| `pdtenantdb` | `tenancy` |
| `api`, `pdgrpc`, `pdgrpcgateway`, `pdgraphql` | not needed with REST |
| `pdmongo`, `pdkvstores`, `toolkit/kvstores` | not needed without Onboarding |
| `pds3` | `storage/s3store`, once it can sign links |
| `pdredis`, `pdworker`, `pdstoreauth` | in part. Look again with the service that uses it |

### Services

| Service | Fit | Reason |
|---|---|---|
| Partner | High | Records with a status. A good first one |
| Auth | High | metap has all of it. Users need new ids |
| IAM | Medium | metap covers members, roles and policies. Not organizations, boundaries or assumed roles |
| Onboarding | Medium | A request with an approval is a metap workflow. Placement is our own logic |
| Backoffice | Medium | Stores and products are records. Routing, settlement and fulfillment become typed actions that keep our domain code |
| Mockup, Design | Low | Rendering, picture processing, signed links, guests. metap would only hold the lists |

## Comparison: UI

| Topic | Podzone `frontend-v2` | metap | Result |
|---|---|---|---|
| Framework | Angular 22 and Material | React 19, Tailwind, Radix | **Differs** |
| Lists and forms | written for each screen, typed fields ([ADR-0008](../08-adr/ADR-0008-frontend-v2-declarative-collection-field-spec.md)) | made from the metadata of an entity | Same idea, less code in metap |
| Members, roles, account, sign-in | about 3,600 lines of our own | ready in `platform-ui` | metap has more |
| Languages | English in the code | Vietnamese and English | metap has more |
| API client | REST and GraphQL, token | REST, cookie | **Differs** |
| Packages | none | not on npm. `platform-ui` links to a folder next to it | Publish first |
| Design editor | 4,800 lines without Angular, and Angular panels around them | nothing | Core can move as it is |

The components of `platform-ui` cannot be used in Angular. Angular could read the metadata of metap, but we
would then write the generated screens a second time.

## Direction from the owner

Given on 2026-12-23, after the comparison above:

- Move most of Podzone to metap. Backoffice may keep GraphQL.
- Remove the gRPC layer and APISIX.
- Use `tenant-manager` for tenants.
- When Podzone needs something general that metap lacks, change metap. Do not keep a package here for it.

## Target

```mermaid
flowchart LR
    Browser --> Ingress["Ingress: paths, TLS"]
    Ingress --> Web["Web app"]
    Ingress --> Editor["Design editor: a React project of its own"]
    Ingress --> Core["podzone: stores, partners, products, orders. REST, and GraphQL for Backoffice"]
    Ingress --> Media["media: mockup and design, with their workers"]
    Ingress --> TM["tenant-manager: signup, tenants"]
    Core --> TDB[("One PostgreSQL database for each workspace")]
    Media --> TDB
    Media --> S3[("S3 storage")]
    TM --> TMDB[("PostgreSQL: tenants")]
    TM --> TDB
```

| Today | Target |
|---|---|
| Auth, IAM (18,000 lines) | metap: accounts, sessions, roles, policies, audit |
| Onboarding (8,400 lines) | `tenant-manager` creates the database of a workspace. A store is a record in it, with a workflow if it needs an approval |
| Partner, Backoffice | one service, `podzone`. The rules for routing, settlement and fulfillment stay ours, as typed actions |
| Mockup, Design | one service, `media`, with the workers separate. Still apart from Backoffice, see [ADR-0010](../08-adr/ADR-0010-design-service-and-guest-sessions.md) |
| gRPC, its gateway | REST of metap |
| APISIX, etcd | an ingress. It only routes by path today. CORS and rate limits exist in metap. The limit for guest sessions moves into `media` |
| Kafka, Mongo | nothing. The flows that used them are gone |
| `pkg` (7,600 lines without generated code) | metap. The goal is an empty `pkg` |

PostgreSQL and S3 are the only things to operate. Redis is optional in metap. RabbitMQ is only used by two programs
of metap, for events between services, and Podzone has no such events in this design.

### Workspaces

A workspace is a tenant of `tenant-manager`, with a database of its own. A store is a scope inside it, so a person
can work in one store only. Nothing in our code has to filter by workspace any more.

**This changes the first flow.** An account belongs to one workspace. A person in two workspaces has two accounts,
also with the same email, as in Slack. The address of the workspace, such as `acme.podzone.example`, says which one
it is:

```text
open the address of the workspace -> sign in -> choose store -> Backoffice
```

### Design editor

The editor for mockups and designs is a React project of its own, with its own build and image. It is not a part of
the web app, as it is of the Angular app today. The owner asked for this on 2026-12-23. The web app opens it by
link, and a guest can use it without the web app. The two share the sign-in cookie and the published packages of
`design-system`, and no source code.

### GraphQL

Backoffice has 23 operations in GraphQL. They stay in `podzone` as a route of our own behind the sign-in of metap,
and call the same actions as REST. metap does not need a change for it. The generated screens of `platform-ui` use
REST, so simple lists such as partners and stores do not go through GraphQL.

## Changes in metap and its other repositories

| Repository | Change | Used for |
|---|---|---|
| metap | Accounts, sessions, keys, members and the audit trail can live in the database of the tenant. The code is in [a patch](../../deployments/docker/metap/identity-in-tenant-database.patch) | **sign-in, needed for any release** |
| metap | `app.Options` takes the store of connection strings. Podzone sets environment variables until then | each workspace |
| metap | Month partitions of the audit table are also made in the databases of tenants. Entries go to the default partition until then | long use |
| metap | Signed links for upload and download in `ObjectStore` | design files |
| metap | A queue for long jobs in PostgreSQL, over all tenants, with retries. Mockup and Design each have their own today | rendering |
| metap | `RABBITMQ_URL` becomes optional | fewer parts to run |
| tenant-manager | The registry can be imported without its records. Podzone has a copy of the query until then | each workspace |
| tenant-manager | Signup sets the address of the workspace. It is empty today, so a client has to send `X-Tenant-ID` | the web app |
| tenant-manager | A new version of the product migrates the databases of all tenants | each release |
| design-system, platform-ui | Published packages | the web app |

Sign-in with Google was not found in metap as a choice for everybody, only OIDC for a tenant. It is not in this plan.

These stay in Podzone, because no other project needs them: the renderer, the picture code, the PSD and print
files, guest sessions, routing, settlement and fulfillment.

## Steps

There is no production data, so accounts and data are not copied. New code is written next to the old one, and an
old service is removed when its replacement works.

| Step | Work | Done when |
|---|---|---|
| 1. A thin path, **done** | `podzone` on metap with stores and partners, `tenant-manager`, an ingress in Docker dev | Sign up, sign in, make a store, make a partner. A second workspace sees none of it |
| 2. Web app | A new app on `platform-ui` with sign-in, members, stores and partners. Needs the first change in metap released, and the address of a workspace | The same path in a browser |
| 3. metap | Signed links, job queue, optional RabbitMQ, migration of all tenants | A release of both |
| 4. Backoffice | Products, orders, routing, settlement, with GraphQL | The tests of our rules pass on the new service |
| 5. Media | Mockup, Design and guests on metap. The editor becomes its own React project, with its core unchanged | A design is drawn, rendered and approved |
| 6. Clean up | Old services, `pkg`, gRPC, APISIX, Kafka, Mongo and `frontend-v2` go | Docker dev has PostgreSQL, S3 and our services |

Step 1 is the test of the whole idea and is small. Stop there if it does not give less code.

## Result of step 1

The path works in Docker dev: `make docker-dev-metap`, then `make docker-dev-metap-check`. The service is described in
[its design](../03-architecture-detail-design/services/podzone/README.md).

**Less code: yes.** Lines of Go without tests, mocks and generated code:

| | Old | New |
|---|---|---|
| Partner | 1,133 | |
| Stores in Backoffice, domain and repository only | 547 | |
| Both, with the start of the service | 1,680 | 497 |

About 100 of the 497 lines connect to `tenant-manager` and go with the changes above. The new service also has
an audit trail, a workflow for the status, members, roles and sign-in, which the 1,680 lines do not have.

**metap 1.2 is not enough.** `tenant-manager` makes the first account of a workspace in the database of that workspace.
metap reads accounts from the database of the service, by design, so nobody can sign in. The patch adds a setting,
`IDENTITY_IN_TENANT_DATABASE`. Without it metap behaves as before. Docker dev builds with the patch. **The code in
this repository compiles with metap 1.2, but nobody can sign in until a release has the change.**

## Choices

The owner agreed to all three on 2026-12-23.

1. One account for each workspace, as described above. If later one account must reach many workspaces, that becomes a
   feature of `tenant-manager`, and changes a decision of metap (roadmap 128).
2. React with `platform-ui` instead of Angular. It needs an ADR that replaces
   [ADR-0007](../08-adr/ADR-0007-frontend-v2-sole-active-app-frontend-frozen.md).
3. IAM loses organizations with policies, permission boundaries and assumed roles. metap has none of them.

## Risks

- metap is young, and waap is the only product that we know on it. It marks storage, jobs and other packages as
  experimental. Podzone would be the first product with a database for each tenant.
- Many workspaces mean many databases and connections on one server.
- The editor has 4,800 lines without Angular, but its panels must be written again in React.
- Until step 6 there are two systems. New features should wait or go only into the new one.

## Not checked

- Services other than Partner and the stores of Backoffice. The table of services is a reading of the code.
- A person with a role in one store only. Members without the admin role have no rights yet.
- A new version of the tables in workspaces that exist already.
- Speed of lists with many roles inside scopes.
- GraphQL behind the sign-in of metap. It is read from the code.

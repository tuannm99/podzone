# PZEP-0030: Move Podzone onto metap

## Status

Draft. The owner asked for the comparison on 2026-12-23. Nothing is approved, and the
[decisions](#decisions-for-the-owner) come first.

Compared: Podzone at `ece1510`, [metap](https://github.com/metap-org/metap) v1.2.0, and `tenant-manager`,
`design-system` and `platform-ui` as of the same day.

## Summary

The two do not match yet. The base is the same: Go 1.26, PostgreSQL, S3 storage, an outbox, services that own
their data. Four things differ at the core: how accounts and workspaces relate, the protocol between services,
the message broker, and the UI framework.

metap can replace most of the code for records, permissions, sign-in and admin screens. It has nothing for the
design editor, the rendering of mockups, or the rules for routing and fulfillment. These stay our code.

Podzone can run on PostgreSQL as its only database. The first step does that, and is useful even without metap.

## Comparison: backend

"Fits" means a move without a change of behavior. "Differs" means both have it, in another shape.

| Topic | Podzone | metap | Result |
|---|---|---|---|
| Language, module | Go 1.26.12 | Go 1.26.12, public module, Apache 2.0 | Fits |
| Database | PostgreSQL, and Mongo for Onboarding | PostgreSQL | Fits after step 1 |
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
| `pdmongo`, `pdkvstores`, `toolkit/kvstores` | not needed after step 1 |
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

## Decisions for the owner

### 1. Accounts and workspaces

| | A. One database, a workspace is a scope | B. One database for each workspace |
|---|---|---|
| Used by | waap | `tenant-manager` |
| One account in many workspaces | yes, as today | no. The same email has an account in each |
| Isolation | roles and rules in Go. A mistake in our own SQL can cross workspaces | the database |
| Work in metap | owners must be able to invite people and give roles in their own workspace. Today only an admin of the whole system can | none known |
| Operation | one database to migrate and back up | one for each workspace |

**Recommended: A.** Podzone starts with "sign in, choose workspace", and B removes that step. metap already has
roles inside a scope. Its own tests for them pass: such a role lists, counts and changes only the records of its
scope. A large customer who needs a separate database can still get a separate installation.

A gives up the schema for each workspace that Backoffice has now, so every entity needs a test that another
workspace cannot read it.

### 2. Messages

metap needs RabbitMQ at start, so there would be a second broker next to Kafka. **Recommended:** RabbitMQ for the
services on metap, and Kafka leaves with the last event that uses it. Only two flows use Kafka: IAM to Auth, and
the connections of Onboarding. The first ends when metap replaces Auth and IAM.

### 3. API

**Recommended:** REST for each service that moves. The others keep gRPC until their turn, and call a moved one
through an adapter behind the port that exists today.

### 4. UI

**Recommended: React with `platform-ui`**, in a new app next to `frontend-v2`, one area at a time. This replaces
[ADR-0005](../08-adr/ADR-0005-frontend-framework-angular-replaces-solidjs.md) and
[ADR-0007](../08-adr/ADR-0007-frontend-v2-sole-active-app-frontend-frozen.md) and is the third framework of the
project, so it needs an ADR of its own. Staying with Angular works too, but then `design-system` and `platform-ui`
give us nothing.

### 5. What IAM may lose

metap has no organizations with their own policies, permission boundaries or assumed roles. **Recommended:** drop
them unless a customer needs them.

## Migration

Each step ends with a product that works, and can be the last one.

| Step | Work | Done when |
|---|---|---|
| 1. Only PostgreSQL | Onboarding moves from ten Mongo collections to its own database, with the runtime connections that Backoffice reads. Mongo, `pdmongo` and the driver go | Workspace to store to Backoffice works without Mongo |
| 2. Tokens and ids | Users get a UUID next to their number. Auth signs with a private key and publishes the public one, with the claims that metap expects. Old tokens stay valid until they expire | A metap service accepts a Podzone session |
| 3. Changes in metap | Accept a bcrypt password once and store it as argon2id, or every user sets a new one. Invitations and roles by the owner of a scope. Signed links in `ObjectStore`. `@metap/ui` and `@metap/platform-ui` on a registry | A release of metap with them |
| 4. Partner, as the trial | Partner on metap with REST, and its screens in the new React app. Backoffice calls it over HTTP | Same behavior, and we compare code, speed and effort. **Decide here to go on or stop** |
| 5. Sign-in and members | metap replaces Auth and the used part of IAM. Users, workspaces, members and roles are copied | IAM, its Kafka flow and the old screens are gone |
| 6. Backoffice | Stores, then products, then orders. GraphQL goes at the end | No schema for each workspace is left |
| 7. Onboarding | Requests as a workflow. Placement shrinks, because option A has no databases to place | Kafka is gone |
| 8. Mockup and Design | Only sign-in, permissions and records move. The editor moves to React with the same core | `frontend-v2` is frozen |

Step 1 comes first because it is needed in every case. Partner comes before Auth because it is small: a mistake
there costs little.

## Risks

- metap is young, and waap is the only product that we know on it. It marks storage, jobs, the outbox and other
  packages as experimental, so their API may change in a minor version.
- Steps 2 to 7 have two systems side by side: two brokers, two UIs, two ways to check permissions.
- Moving accounts is hard to undo. Step 5 needs a rehearsal on a copy of the data and a way back.
- Reports with SQL over many tables, as in settlement, may not fit the queries of metap. Step 4 does not show
  this, so try one of them before step 6.

## Not checked

- No Podzone code has run on metap. The table of services is a reading of the code on both sides.
- Speed of lists with many roles inside scopes.

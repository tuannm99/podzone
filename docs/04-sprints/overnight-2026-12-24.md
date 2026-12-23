# Night of 2026-12-24: plan and decisions

The owner asked for work without questions until 9:00 (UTC+7), with each decision written down here. The plan is
[PZEP-0031](../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md), steps B and C.

## Plan

| # | Work | State |
|---|---|---|
| 1 | Fix the three gaps for workspaces with an address of their own | done, [metap 195](https://github.com/metap-org/metap/pull/195), [platform-ui 44](https://github.com/metap-org/platform-ui/pull/44) |
| 2 | Step C, catalog: products and variants on metap | done |
| 3 | Step C, orders: order, lines, routing, exceptions, shipments, settlement as records and actions | done |
| 4 | Screens for 2 and 3 in `web/` | done |
| 5 | Measure with many workspaces, and fix what breaks | done |
| 6 | Changes in metap that step D needs: a queue for long jobs, signed links | done, open for review |
| 7 | Step D, server: templates, designs, mockups on metap | done |
| 8 | Step D, `editor/`: the design editor as a React project of its own, also for guests | done |
| 9 | Step E, first part: a proxy with the web pages in place of APISIX, and manifests for staging | done, not applied to a cluster |
| 10 | Read all new code again. Partitions of the audit table in each workspace, [metap 200](https://github.com/metap-org/metap/pull/200) | done |
| 11 | A pull request that removes the old services, [33](https://github.com/tuannm99/podzone/pull/33) | open, for the owner to decide |
| 12 | Docs and a report | done |

## Decisions

| # | Decision | Why |
|---|---|---|
| 1 | Pull requests in `metap-org` are opened, not merged. No release, no npm publish | Other products use these repositories, and a release cannot be taken back |
| 2 | Pull requests in this repository are merged when all checks pass | The owner did it this way so far |
| 3 | The old services stay for now, also those that step B removes. New code is added next to them | Removing Auth and IAM stops the Backoffice before its replacement is there. The owner can remove them in one go after step C |
| 4 | The link that cancels the deletion of a workspace keeps the common address | The address of a suspended workspace does not resolve |
| 5 | The rules of orders and routing are copied from `internal/backoffice` with their tests, without its aggregates and events | The history and the outbox of metap replace these. The old code goes in one piece later, so the copy is short-lived |
| 6 | Orders are written by actions only, also for an admin | A plain change could give an order any status or amount |
| 7 | The buyer's email, phone and address are in a table of their own, without history | A designer or viewer must not see them. A separate table cannot leak through a list, a search or the history |
| 8 | A SKU is stored in upper case | It was unique without regard to case before. This way the database keeps that rule |
| 9 | A product goes back to draft, or to the archive and then to draft. It is no longer possible to go from archived to active in one step | Activation checks the prices, so there is one way to it |
| 10 | Changing many fulfillments at once, the activity feed and the note list of the old Backoffice are left out | The history of each record shows who changed what. Many at once can come when somebody needs it |
| 11 | The design of a product is not on the order line yet | Designs come with the design service in step D |
| 12 | A new product with another status than draft is refused by our guard | metap takes any first status. That is right for an import, so metap stays as it is |
| 13 | A product takes up to 200 variants, not 250 | metap gives at most 200 records at once. The order form and the check of prices need all of them |
| 14 | A dialog for actions, names for values, and a form that starts with values went into `platform-ui`, not into `web/` | Each product on metap needs them |
| 15 | The sentences that say why a partner was chosen stay in English in the Vietnamese app | They are stored with the order. A translation needs codes with values instead of sentences |
| 16 | Podzone builds with commits of open pull requests in metap and tenant-manager | The owner can review them later, and the work does not wait. Do not delete these branches before a release |
| 17 | Long jobs go to one table of the service, through the outbox of the workspace, without RabbitMQ | A worker then asks one database and not all. PZEP-0031 decided it |
| 18 | No program `media` of its own. The same program runs twice, and one of the two does the jobs | Drawing happens in the browser, so the server only checks and renders. That is separate already, and two builds with the same code would only cost work. This replaces a part of ADR-0010 |
| 19 | No workspace `trial` for guests | The work of a guest stays in the browser and never reaches the server. The server gives everybody the blank products with links of 30 minutes |
| 20 | One design for each product. The version of its record is the number of the draft | The old service kept drafts and their versions in two tables of its own. metap has versions |
| 21 | A picture never changes, so revisions name it and keep no copy | The copies existed because Design and Mockup were two services |
| 22 | A design has up to 900 KB of settings | metap takes requests of up to 1 MB. The old limit was larger, so a design with very many brush strokes can now be refused |
| 23 | Product templates are in the database of the service, not in each workspace | They are the same for everybody and have 72 MB of photos |
| 24 | A product without an approved design can still be ordered | A partner can print a design of its own. The order line then has no revision |
| 25 | Old files go when somebody asks for images, not at a fixed time | A nightly job would open the database of each workspace, also of those that nobody uses |
| 26 | The state of the editor is in `@preact/signals-react` | The Angular editor uses signals too, so its logic moved almost as it was. Drawing does not go through React |
| 27 | The editor opens at `/editor/` on the address of the workspace | It shares the sign-in of `web/`. `/login?next=/editor/…` leads back to it, and `next` takes no other address |
| 28 | In the editor the English sentence is the key of a text. Blend modes have English names in both languages | The compiler finds a missing translation. Designers know the English names |
| 29 | Icons come from `lucide-react`, a new dependency. The small controls in the panels are our own | `@metap/ui` uses the same icons. Its inputs need more room than a panel has |
| 30 | The 30 minutes of a guest are counted in the browser only, without a session on the server | Nothing of a guest is on the server, so there is nothing to protect. Somebody who changes the clock only gets more time to draw |
| 31 | A guest draws on the base domain and gives the design to a workspace through a new window | Browsers keep the data of each address apart. The person types the address of the workspace |
| 32 | A design from a trial becomes a draft product in the currency of the last product of the store, or in USD | It can be changed before it is sold |
| 33 | Images are made and approved in the editor. The product page and the order show them with the print files | One place to approve, next to what is approved |
| 34 | Designs without a draft, from before there were drafts, are not supported in the new editor | On metap each revision comes from a design |
| 35 | The old editor in `frontend-v2` stays until the old services go | It works with these services only |
| 36 | When a session ends, the editor stays open and asks to sign in in another window | Going to the sign-in page would lose what is not saved yet |
| 37 | Caddy serves the pages of `web/` and `editor/` and sends the rest to the services, in place of APISIX | The Docker stack uses Caddy already. One file with rules by path is enough, without etcd and seeding |
| 38 | Its image takes pages that were built outside of it | A build inside needs the `@metap` packages on npm |
| 39 | Staging gets its own domain, `podzone.tuannm.uk`, with a name for each workspace below it. The old services stay as they are | Both can run side by side until the owner has seen the new one |
| 40 | Migrations run in a job before the services, `make k8s-metap` | Two copies of a service would migrate at once |
| 41 | The staging manifests were tried with Docker, not with Kubernetes | The owner runs Kubernetes tests |
| 42 | CI builds `web/` and `editor/` with fixed commits of `design-system` and `platform-ui` | Both repositories are public, so there is no need to wait for npm. A new commit must be set in `ci.yml` by hand |
| 43 | The removal of the old services is a pull request that stays open | Decision 3: the owner decides when. It cannot be half done, because the parts need each other |
| 44 | ADRs, PZEPs, sprints and problems stay. Pages that only describe removed code go, and links to them lead to the last commit that had them | The first say why something is as it is. The second would mislead everybody who reads them |
| 45 | `CLAUDE.md` and `agent/` are written anew for the code that is left. The rules of work stay | They named services, commands and style guides that are gone |
| 46 | `make dev` and `make k8s` now mean the stack on metap | There is only one |
| 47 | `pkg/testkit` keeps Postgres only and uses the driver of the service | Nothing uses Mongo, Redis, Elasticsearch or a second Postgres driver |
| 48 | The least coverage stays at 90 %, now counted over all packages together | It is 90.6 %. Most rules are checked through the actions, from another package |
| 49 | `nextgen-gateway`, `deployments/cluster-dev` and SonarQube stay | They are not part of the services that were replaced |
| 50 | Work stopped when the plan was done, before 9:00 | New features would land in the open pull request 33, and need a proposal first |

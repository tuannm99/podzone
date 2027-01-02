# 09 Podzone Enhancement Proposals

Parent index: [Podzone Documentation Index](../README.md).

A PZEP (Podzone Enhancement Proposal) describes the feature-level solution
for a change that touches multiple components, contracts, permissions,
database schema, events, workers, or external integrations. Use
[`docs/05-process/pzep-template.md`](../05-process/pzep-template.md) to
write one.

Per `docs/00-governance/agent-working-rule.md`: **no PZEP, no
cross-component implementation.**

PZEP is not a business requirement (that's `docs/00-project-vision`) and
does not replace an ADR for pure architecture-boundary decisions (see
`docs/08-adr/`).

## Index

| ID | Title | Status | Date |
|---|---|---|---|
| [PZEP-0001](./PZEP-0001-onboarding-store-readiness-endpoint.md) | Onboarding store readiness endpoint | Done | 2026-07-10 |
| [PZEP-0002](./PZEP-0002-platform-admin-bootstrap-and-recovery.md) | Platform admin bootstrap and recovery (`cmd/iam-bootstrap`) | Done | 2026-07-12 |
| [PZEP-0003](./PZEP-0003-iam-decoupling-and-sdk-phase-1.md) | Backoffice/IAM decoupling and IAM SDK Phase 1 | Draft | 2026-07-12 |
| [PZEP-0004](./PZEP-0004-solidjs-to-angular-frontend-migration.md) | SolidJS → Angular frontend migration plan | Superseded by ADR-0007 | 2026-07-13 |
| [PZEP-0005](./PZEP-0005-host-federation-migration-to-mf2.md) | Host federation migration to Module Federation 2 (`@module-federation/vite`) | Done (uncommitted) | 2026-07-13 |
| [PZEP-0006](./PZEP-0006-angular-base-mfe-scaffold.md) | Angular base MFE scaffold — shell, onboarding feature area, design system port | Done (uncommitted) | 2026-07-13 |
| [PZEP-0007](./PZEP-0007-angular-design-system-port.md) | Angular design-system port — full `packages/shared/ui` component library | Done (uncommitted) | 2026-07-14 |
| [PZEP-0008](./PZEP-0008-angular-onboarding-backbone-integration.md) | Angular onboarding backbone integration — core infra + workspace/store/handoff | Approved | 2026-07-14 |
| [PZEP-0009](./PZEP-0009-backoffice-least-privilege-app-db-role.md) | Backoffice tenant DB — separate least-privilege app role from the admin/bootstrap role (Phase 1 of MT1) | Done (rolled out to docker dev) | 2026-07-25 |
| [PZEP-0010](./PZEP-0010-backoffice-declarative-collection-spec.md) | Backoffice repository layer — declarative collection spec (closes RQ1) | Done | 2026-07-25 |
| [PZEP-0011](./PZEP-0011-angular-backoffice-minimal-shell.md) | Angular Backoffice minimal shell — store-scoped home page + one protected API call | Done | 2026-07-25 |
| [PZEP-0012](./PZEP-0012-angular-store-collection-screen.md) | Angular store collection screen — first ADR-0008 declarative-spec screen | Done | 2026-07-25 |
| [PZEP-0013](./PZEP-0013-angular-shell-wraps-backoffice-routes.md) | Angular `Shell` wraps Backoffice routes; Stores nav link | Done | 2026-07-25 |
| [PZEP-0014](./PZEP-0014-angular-routed-orders-collection-screen.md) | Angular routed-orders collection screen — second ADR-0008 declarative-spec screen | Done | 2026-07-25 |
| [PZEP-0015](./PZEP-0015-backoffice-per-tenant-db-role-phase-2.md) | Backoffice tenant DB — per-tenant Postgres roles via `SET LOCAL ROLE` (Phase 2 of MT1) | Done (code; not yet rolled out) | 2026-07-25 |
| [PZEP-0016](./PZEP-0016-recovery-backlog-triage-2026-07.md) | Recovery backlog triage — remaining `docs/07-problems` findings | Draft (Waves 1/3/4/5 done, Waves 6/7 not started) | 2026-07-25 |
| [PZEP-0017](./PZEP-0017-multitenancy-correctness-observability.md) | `pkg/pdtenantdb` correctness & observability batch (MT4, MT9, MT10, MT11, MT16) | Done | 2026-07-26 |
| [PZEP-0018](./PZEP-0018-store-authorization-iam-single-authority.md) | Backoffice store authorization — IAM as the single authority (MT5, MT7) | Done | 2026-07-26 |
| [PZEP-0019](./PZEP-0019-staging-k8s-survivability-track-a.md) | Staging Kubernetes survivability, Track A (PS8, PS9, PS10, PS11) | Done | 2026-07-27 |
| [PZEP-0020](./PZEP-0020-frontend-v2-admin-console.md) | frontend-v2 admin console — cross-tenant onboarding review, readiness debug, IAM section | Done (tenant directory dropped — no backend RPC) | 2026-07-27 |
| [PZEP-0021](./PZEP-0021-frontend-v2-workspace-entry.md) | frontend-v2 workspace entry — create first workspace, URL/session tenant sync | Implementing (QA pending) | 2026-12-22 |
| [PZEP-0022](./PZEP-0022-google-sign-in-on-frontend-v2.md) | Google sign-in on frontend-v2 — identity by `sub`, root organization, callback page | Implementing | 2026-12-22 |
| [PZEP-0023](./PZEP-0023-email-verification-and-password-setup.md) | Email verification, password reset, first password for people added by email | Implementing (QA pending) | 2026-12-22 |
| [PZEP-0024](./PZEP-0024-workspace-members-and-store-list.md) | Workspace members screen, and a Backoffice store list that follows IAM (RS19) | Implemented | 2026-12-22 |
| [PZEP-0025](./PZEP-0025-product-and-order-model.md) | Products with variants, orders with lines, one fulfillment order per partner | Implemented | 2026-12-22 |
| [PZEP-0026](./PZEP-0026-mockup-platform.md) | Our own mockup platform — designs, templates, rendering, print files | Implemented | 2026-12-22 |
| [PZEP-0027](./PZEP-0027-fulfillment-operations.md) | Work on a fulfillment order in the browser — partner, production, shipment, issue, costs | Implemented | 2026-12-23 |
| [PZEP-0028](./PZEP-0028-mockup-views-and-design-editor.md) | Views of a product, a Design service, and an editor that guests can try | Implemented | 2026-12-23 |
| [PZEP-0029](./PZEP-0029-staging-manifests-for-all-services.md) | Staging manifests for all services, workers and setup jobs | Implemented (not yet applied to a cluster) | 2026-12-23 |
| [PZEP-0030](./PZEP-0030-move-to-metap.md) | Comparison with metap, and the steps to move onto it | Approved | 2026-12-23 |
| [PZEP-0031](./PZEP-0031-full-move-to-metap-and-stores.md) | Workspaces, stores and the full move to metap | Implemented (not yet applied to a cluster) | 2026-12-23 |
| [PZEP-0032](./PZEP-0032-cancel-change-and-note-orders.md) | Cancel an order, correct its address, and write notes | Implemented | 2026-12-24 |
| [PZEP-0033](./PZEP-0033-hand-over-work-to-partners.md) | Hand work over to a partner | Implemented | 2026-12-24 |
| [PZEP-0034](./PZEP-0034-import-orders-from-a-file.md) | Import orders from a file | Implemented | 2026-12-24 |
| [PZEP-0035](./PZEP-0035-settle-with-partners.md) | Settle with partners | Implemented | 2026-12-24 |
| [PZEP-0036](./PZEP-0036-many-variants-at-once.md) | Many variants at once | Implemented | 2026-12-24 |
| [PZEP-0037](./PZEP-0037-reports.md) | Reports, and a date to ship by | Implemented | 2026-12-24 |
| [PZEP-0038](./PZEP-0038-find-and-repeat-orders.md) | Find an order by its number, and order it again | Implemented | 2026-12-24 |
| [PZEP-0039](./PZEP-0039-import-products-from-a-file.md) | Import products from a file | Implemented | 2026-12-24 |
| [PZEP-0040](./PZEP-0040-tracking-file-for-the-other-shop.md) | Give tracking numbers back to the other shop | Implemented | 2026-12-24 |
| [PZEP-0041](./PZEP-0041-public-page-of-a-store.md) | A public page of a store | Implemented | 2026-12-24 |
| [PZEP-0042](./PZEP-0042-page-for-the-buyer-of-an-order.md) | A page for the buyer of an order | Implemented | 2026-12-24 |
| [PZEP-0043](./PZEP-0043-remove-the-buyer-of-an-order.md) | Remove the buyer of an order | Implemented | 2026-12-24 |
| [PZEP-0044](./PZEP-0044-similar-products.md) | Make similar products | Implemented | 2026-12-24 |
| [PZEP-0045](./PZEP-0045-expected-margins-of-a-product.md) | Expected margins of a product | Implemented | 2026-12-24 |
| [PZEP-0046](./PZEP-0046-approve-many-designs.md) | Approve many designs | Implemented | 2026-12-24 |
| [PZEP-0047](./PZEP-0047-products-for-another-shop.md) | Products for another shop | Implemented | 2026-12-24 |
| [PZEP-0048](./PZEP-0048-architecture-for-high-load.md) | Architecture for high load on metap | Implementing | 2026-12-24 |
| [PZEP-0049](./PZEP-0049-storefront.md) | A storefront of its own | Implemented | 2026-12-24 |
| [PZEP-0050](./PZEP-0050-events-through-kafka.md) | Events through Kafka, and views of products | Implemented | 2026-12-24 |
| [PZEP-0051](./PZEP-0051-cells.md) | Workspaces on several Postgres servers | Implemented | 2026-12-24 |
| [PZEP-0053](./PZEP-0053-checkout.md) | Buyers order and pay, with a mock payment | Implemented. 500 orders/s not shown | 2026-12-24 |
| [PZEP-0052](./PZEP-0052-kubernetes-for-several-nodes.md) | Kubernetes on several nodes, own or in a cloud | Written, not tried on a cluster | 2026-12-24 |
| [PZEP-0054](./PZEP-0054-worker-for-orders.md) | A worker for orders | Implemented | 2026-12-24 |
| [PZEP-0055](./PZEP-0055-jobs-of-a-suspended-workspace.md) | Jobs of a suspended workspace wait | Implemented | 2026-12-24 |
| [PZEP-0056](./PZEP-0056-heavy-pictures-and-a-smooth-editor.md) | Pictures up to 200 MB and a smooth editor | Implemented | 2026-12-24 |
| [PZEP-0057](./PZEP-0057-pixel-loops-in-webassembly.md) | Pixel loops in WebAssembly | Implemented | 2026-12-24 |
| [PZEP-0058](./PZEP-0058-delete-a-workspace.md) | Delete a workspace and its data | Implemented | 2026-12-24 |
| [PZEP-0059](./PZEP-0059-logins-of-postgres.md) | podzone owns nothing in Postgres | Implemented | 2026-12-24 |
| [PZEP-0060](./PZEP-0060-fewer-statements-for-an-order.md) | Fewer statements for an order | Implemented | 2026-12-24 |
| [PZEP-0061](./PZEP-0061-limits-of-a-workspace.md) | Limits of a workspace | Implemented | 2026-12-24 |
| [PZEP-0062](./PZEP-0062-jobs-at-a-time-for-all-workspaces.md) | Jobs at a time for all workspaces, and a limit for connections | Implemented | 2026-12-24 |
| [PZEP-0063](./PZEP-0063-pods-of-a-cell.md) | Pods of a cell | Implemented | 2026-12-24 |
| [PZEP-0064](./PZEP-0064-catalog.md) | The blank products as a program of their own | Implemented | 2026-12-25 |
| [PZEP-0065](./PZEP-0065-smooth-operations.md) | Every operation of the editor is smooth | Implemented | 2026-12-25 |
| [PZEP-0066](./PZEP-0066-ten-phases.md) | Ten phases from what the load showed | Approved | 2026-12-25 |
| [PZEP-0067](./PZEP-0067-see-what-is-wrong.md) | See what is wrong | Implemented | 2026-12-25 |
| [PZEP-0068](./PZEP-0068-data-for-years.md) | Data for years | Implemented | 2026-12-25 |
| [PZEP-0069](./PZEP-0069-many-cells.md) | Many cells | Implemented | 2026-12-25 |
| [PZEP-0070](./PZEP-0070-one-design-for-all-pages.md) | One design for all pages | Implemented | 2026-12-25 |
| [PZEP-0071](./PZEP-0071-page-for-blank-products.md) | A page for blank products | Implemented | 2026-12-25 |
| [PZEP-0072](./PZEP-0072-shared-parts-in-the-core.md) | What is general belongs to the core of the UI | Implemented | 2026-12-25 |
| [PZEP-0073](./PZEP-0073-orders-made-together.md) | Orders that wait are made together | Implemented | 2026-12-25 |
| [PZEP-0074](./PZEP-0074-tests-in-a-browser.md) | The way of an order is tested in a browser | Implemented | 2026-12-25 |
| [PZEP-0075](./PZEP-0075-monitoring-and-gateway.md) | Watching services and infrastructure, Gateway API, no mesh | Accepted, built | 2026-12-25 |
| [PZEP-0076](./PZEP-0076-watching-everything-on-rke2.md) | Watching the whole cluster, each technology and all products, on RKE2 | Accepted, steps 1 to 7 built | 2026-12-26 |
| [PZEP-0077](./PZEP-0077-sms-when-shipped.md) | The buyer gets an SMS when the order is on its way | Implemented | 2026-12-27 |
| [PZEP-0078](./PZEP-0078-pages-before-signing-in.md) | The pages before signing in | Implemented | 2026-12-27 |
| [PZEP-0079](./PZEP-0079-mail-when-ordered.md) | The buyer gets a mail with the link to the order | Implemented | 2026-12-27 |
| [PZEP-0080](./PZEP-0080-mail-when-shipped.md) | The buyer gets a mail when the order is on its way | Implemented | 2026-12-28 |
| [PZEP-0081](./PZEP-0081-mail-when-cancelled.md) | The buyer gets a mail when the order is cancelled | Implemented | 2026-12-28 |
| [PZEP-0082](./PZEP-0082-pay-buyers-back.md) | Know which buyers still get money back | Implemented | 2026-12-28 |
| [PZEP-0083](./PZEP-0083-pay-back-for-an-issue.md) | Money back for a parcel that went wrong | Implemented | 2026-12-28 |
| [PZEP-0084](./PZEP-0084-pay-many-buyers-back.md) | Note many payments to buyers at once | Implemented | 2026-12-29 |
| [PZEP-0085](./PZEP-0085-mail-when-paid-back.md) | The buyer gets a mail when money was paid back | Implemented | 2026-12-29 |
| [PZEP-0086](./PZEP-0086-messages-to-buyers-in-one-place.md) | The messages to buyers in one place | Implemented | 2026-12-30 |
| [PZEP-0087](./PZEP-0087-sign-in-before-choosing-a-workspace.md) | Sign in first, then choose a workspace. One account for all workspaces, with a password or Google | Implemented | 2026-12-31 |
| [PZEP-0088](./PZEP-0088-see-each-component.md) | See each component: a page with all at a glance, one for each program, and the dashboards of who makes each technology | Implemented | 2026-12-31 |
| [PZEP-0089](./PZEP-0089-print-again-and-another-partner.md) | Print again for a buyer, and give work that started to another partner, in the same order | Implemented | 2027-01-02 |
| [PZEP-0090](./PZEP-0090-cancel-some-pieces-and-returns.md) | Cancel some pieces of the work of a partner, and follow parcels that come back | Proposed | 2027-01-02 |

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)

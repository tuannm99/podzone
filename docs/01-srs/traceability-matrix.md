# Traceability Matrix

How each requirement is met today, and what checks it. How the first services met them is in the
[history of this file](https://github.com/tuannm99/podzone/blob/0ef487f/docs/01-srs/traceability-matrix.md).

| Requirement | Met by | Checked by |
|---|---|---|
| [SRS-AUTH-001](./auth/SRS-AUTH-001-authentication.md) | metap: accounts, sessions, verification by email, password reset, second factor | `make dev-check`, browser |
| [SRS-IAM-001](./iam/SRS-IAM-001-centralized-authorization.md) | metap authorizes each request; [roles](../03-architecture-detail-design/services/podzone/README.md#roles) | `internal/podzone/roles`, `make dev-check` |
| [SRS-IAM-002](./iam/SRS-IAM-002-permission-authoring.md) | metap, the pages "Roles" and "Policies" of `web/` | tests of metap and `platform-ui` |
| [SRS-IAM-003](./iam/SRS-IAM-003-platform-vs-organization-administration-surface.md) | Not covered. There are no organizations, and `web/` has no page over all workspaces | none |
| [SRS-IAM-004](./iam/SRS-IAM-004-platform-admin-bootstrap-and-recovery.md) | Not needed: who signs up a workspace is its admin | none |
| [SRS-IAM-005](./iam/SRS-IAM-005-decision-api-scoped-to-dynamic-policy-consumers.md) | Not needed: permissions are checked in the process | none |
| [SRS-ONB-001](./onboarding/SRS-ONB-001-workspace-and-store-entry.md) | A workspace is an address, a store is a record in it | `make dev-check`, browser |
| [SRS-ONB-002](./onboarding/SRS-ONB-002-store-provisioning-workflow.md) | Replaced: a workspace gets its database at signup, a store needs nothing | `make dev-check` |
| [SRS-ONB-003](./onboarding/SRS-ONB-003-placement-source-of-truth.md) | Replaced: the name of the database follows from the id of the workspace | `make dev-check` |
| [SRS-ONB-004](./onboarding/SRS-ONB-004-store-request-manual-approval.md) | Dropped, [PZEP-0031](../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md) choice 2 | none |
| [SRS-BO-001](./backoffice/SRS-BO-001-store-scoped-backoffice.md) | [Records of a store](../03-architecture-detail-design/services/podzone/README.md#records-of-a-store) | `internal/podzone/roles` |
| [SRS-CAT-001](./backoffice/SRS-CAT-001-product-setup-readiness.md) | [Products](../03-architecture-detail-design/services/podzone/README.md#podproducts), [variants](../03-architecture-detail-design/services/podzone/README.md#podvariants) | `internal/podzone/guard`, `internal/podzone/ordering` |
| [SRS-ORDER-001](./backoffice/SRS-ORDER-001-order-operations.md) | [Orders](../03-architecture-detail-design/services/podzone/README.md#podorders) and their [actions](../03-architecture-detail-design/services/podzone/README.md#actions) | `internal/podzone/domain/orders`, `internal/podzone/ordering`, browser |
| [SRS-SETTLEMENT-001](./backoffice/SRS-SETTLEMENT-001-margin-and-settlement-visibility.md) | [Fulfillments](../03-architecture-detail-design/services/podzone/README.md#podfulfillments) | `internal/podzone/domain/orders` |
| [SRS-PARTNER-001](./partner/SRS-PARTNER-001-partner-connection.md) | [Partners](../03-architecture-detail-design/services/podzone/README.md#podpartners) | `internal/podzone/entities` |
| [SRS-MOCKUP-001](./mockup/SRS-MOCKUP-001-designs-mockups-and-print-files.md) | [Designs](../03-architecture-detail-design/services/podzone/README.md#poddesigns), [images](../03-architecture-detail-design/services/podzone/README.md#podimages), [jobs](../03-architecture-detail-design/services/podzone/README.md#jobs), `editor/` | `internal/podzone/domain/design`, `internal/podzone/media`, tests of `editor/`, browser |

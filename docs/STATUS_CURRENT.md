# Current Status

Updated on 2026-12-24.

- The whole product runs on metap: accounts, workspaces, stores, partners, products, orders, the design editor, mockups and
  the trial. The old services, both old web apps and most of `pkg` are gone. What each part does is in the
  [README](../README.md).
- `go.mod` and CI name commits of metap, `tenant-manager`, `platform-ui` and `design-system` that are not released yet.
  Do not delete these branches before a release. Then use the releases.
- The manifests for Kubernetes were not applied to a cluster yet, see [Deployment](./03-architecture-detail-design/10-deployment.md).

## Not carried over

These worked in the old services and are not in the new one:

- the approval of a new store. It works at once ([PZEP-0031](./09-pzep/PZEP-0031-full-move-to-metap-and-stores.md), choice 2);
- organizations above workspaces, and an admin console over all workspaces;
- Google sign-in for everybody. A workspace can set up single sign-on of its own;
- the activity feed;
- data. The databases of the old services are not read.

## Next

A real payment provider: buyers can order in a shop, and the payment is a mock, see [PZEP-0053](./09-pzep/PZEP-0053-checkout.md).
Connections to marketplaces, shipping companies and print partners have no PZEP yet.

How the system gets ready for high load is in [PZEP-0048](./09-pzep/PZEP-0048-architecture-for-high-load.md). Steps 1 to 6
of 8 are done: PgBouncer, `make load` with metrics, podzone goes on when the list of workspaces is away, a storefront answers
buyers from a cache, Kafka has the changes of shops and the views of products, and workspaces can be on several Postgres
servers. For step 7 the files for Kubernetes on several nodes are written, and wait for a test on a cluster. Step 8, the checkout, works. Its target of 500 orders a second is not shown yet.

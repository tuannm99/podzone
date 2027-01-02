# Current Status

Updated on 2026-12-25.

- The whole product runs on metap: accounts, workspaces, stores, partners, products, orders, the design editor, mockups and
  the trial. The old services, both old web apps and most of `pkg` are gone. What each part does is in the
  [README](../README.md).
- `go.mod` and CI name commits on the main branches of metap, `tenant-manager`, `platform-ui` and `design-system`. They are what
  metap 1.3.0, `tenant-manager` 0.1.0, `@metap/ui` 0.2.0 and `@metap/platform-ui` 0.2.0 will be. When these are tagged and
  published, name the versions instead.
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
People pay money back by hand and [note it](./09-pzep/PZEP-0082-pay-buyers-back.md), for a cancelled order and for a [parcel that went wrong](./09-pzep/PZEP-0083-pay-back-for-an-issue.md).
They [print again](./09-pzep/PZEP-0089-print-again-and-another-partner.md) for a buyer in the same order, and give started work to another partner.
Cancelling a part of a line, and parcels that come back, have no step yet.
Connections to marketplaces, shipping companies and print partners have no PZEP yet.

How the system gets ready for high load is in [PZEP-0048](./09-pzep/PZEP-0048-architecture-for-high-load.md). Steps 1 to 6
of 8 are done: PgBouncer, `make load` with metrics, podzone goes on when the list of workspaces is away, a storefront answers
buyers from a cache, Kafka has the changes of shops and the views of products, and workspaces can be on several Postgres
servers. For step 7, `onprem` ran on three nodes in Docker, and lost no paid order when a node went off. It waits for real machines. Step 8, the checkout, works. It needs half of the CPU for an order that it needed
before ([PZEP-0073](./09-pzep/PZEP-0073-orders-made-together.md)). Its target of 500 orders a second is not shown yet: it needs a
larger computer than the one for development, and `make orders-target` is ready for it.

[PZEP-0076](./09-pzep/PZEP-0076-watching-everything-on-rke2.md) plans to watch RKE2, more technologies and all products. Its first seven
steps are built, and are now in [metap-org/watch](https://github.com/metap-org/watch) for all products. Here are only the rules of podzone: the cluster itself, one folder for each technology, now also RabbitMQ and ClickHouse, logs and traces in an S3 of their own,
copies on three nodes with measures for a year, and mockhub in staging, where a job sends an alert every 6 hours and looks whether each channel has it. ClickHouse for lines of requests is there for products with very many of them, and podzone does not use it. metap can send SMS now, and a store can [send the tracking number](./09-pzep/PZEP-0077-sms-when-shipped.md) to its buyers. Who orders in a shop can get a [mail with the link](./09-pzep/PZEP-0079-mail-when-ordered.md) to the order, and [another one](./09-pzep/PZEP-0080-mail-when-shipped.md) with the tracking number, and a [third](./09-pzep/PZEP-0081-mail-when-cancelled.md) when it is cancelled, and a [fourth](./09-pzep/PZEP-0085-mail-when-paid-back.md) when money was paid back.

[PZEP-0075](./09-pzep/PZEP-0075-monitoring-and-gateway.md) plans how services and infrastructure are watched. All seven steps are
built: Gateway API with Envoy Gateway in place of Ingress, tried in k3s in Docker with https and with three nodes, logs in which one
search finds all lines about an order, rules and a dashboard in metap, and measures and
alerts of nodes, Postgres, PgBouncer, Kafka, Valkey, storage, gateway and copies, tried in k3s in Docker. Alerts go to Telegram, Slack, mail and SMS, tried with mockhub in Docker
and not yet with real keys. All logs are in Loki, and an alert leads to those of its program. A trace shows how long an order was in each
program and statement, up to the job that made it. Four promises, such as 99.9 % of paid orders
within a minute, wake somebody before they break. A check from another place, and a heartbeat, tell when the whole cluster is gone. The owner has yet to set up both.

# PZEP-0052: Kubernetes on several nodes, own or in a cloud

## Status

Files are written, 2026-12-24. `onprem` was [rehearsed with three nodes](../03-architecture-detail-design/10-deployment.md#rehearsed-with-three-nodes) in Docker, 2026-12-26, and repaired. The owner tests Kubernetes on real machines. It is step 7 of
[PZEP-0048](./PZEP-0048-architecture-for-high-load.md), whose owner approved it and asked for work without questions. The
choices marked below are the agent's, and each can be changed.

## Requirement sources

- [PZEP-0048](./PZEP-0048-architecture-for-high-load.md): one base with two overlays, autoscaling, replicas, an archive,
  network policies. A node goes away under load, and no order is lost.
- [PZEP-0051](./PZEP-0051-cells.md): a second Postgres in Kubernetes.

## Problem

Staging is one small cluster. Its Postgres is one pod, and its copies are from the last night, so a crash can lose a day. Nothing
grows with the load, every pod may call every other, and there is no TLS.

## Design

| Folder of `deployments/kubernetes` | What |
|---|---|
| `base` | our services, the same everywhere |
| `staging` | the cluster of today, with the same objects as before |
| `onprem` | several own nodes: Postgres, Kafka and files run in the cluster |
| `cloud` | the Postgres and the storage of a cloud, here AWS |
| `components/production` | for the last two: autoscaling, copies on different nodes, network policies, a checked certificate of Postgres |
| `components/cell-b`, `onprem/cells/b` | a second cell, not turned on |
| `postgres`, `pgbouncer`, `kafka` | parts that the environments share |

| When a node goes away | What happens |
|---|---|
| with the primary of Postgres | A replica takes over. A commit had to be on two nodes before anybody got an answer, so no order is lost. Requests fail meanwhile |
| with a broker of Kafka | Nothing. Two of three have each message |
| with copies of our services | Others go on, and new ones start elsewhere |
| with SeaweedFS (`onprem`) | No uploads and no images until it is back. Orders go on, and shops show the photos that a cache has |

| Choice (agent) | Why |
|---|---|
| Staging stays as it is | It works on one node, and its data must not move because of this |
| A write waits for a second node, and stops when there is none (`dataDurability: required`) | An order that got an answer must not be lost. `preferred` would go on with one copy |
| Kafka runs in our cluster also in a cloud | podzone speaks to it without TLS or a login, which managed ones ask for |
| The worker grows with waiting jobs and views (KEDA), the rest with CPU | A worker that waits for Kafka or a slow image shows it in the queue and not in CPU |
| podzone has at most 10 copies | Behind it is one Postgres for each cell. More copies than it can serve only wait |
| One copy of `tenant-manager` and of Valkey | Without the first nobody signs up for a minute. The second is only a cache |
| Files are not copied between nodes (`onprem`) | SeaweedFS with copies is seven or more pods. The copy outside of the cluster protects the files. Look again when uploads matter as much as orders |
| Network policies limit who may call, and for the edge and the storefront also whom they call | Those two talk to strangers and hold no secret. podzone must reach mail and sign-in servers outside |
| The ingress limits requests of one address | The storefront has no limit of its own, and views are counted there |

### Contract

| Setting | Meaning |
|---|---|
| `POSTGRES_OPTIONS` in the config map `podzone-metap` | What comes after `?` in the addresses of Postgres. New and needed: `sslmode=disable` in staging, a checked certificate elsewhere |

No program changed.

## Checked

- Staging gives the same objects as before. What differs: the setting above, how the setup job makes the two databases, and
  PgBouncer reads the address of its server from a second file.
- 180 objects of all environments, and with a second cell, fit the schemas of Kubernetes 1.35, CloudNativePG 1.31, its Barman
  plugin 0.16, Strimzi 1.4, KEDA 2.21 and cert-manager 1.22.
- `make k8s` picks the right objects for each of its three steps.
- In Docker, with the files that came out: PgBouncer reaches a Postgres that only takes TLS and checks its name, the setup job
  makes its databases twice without an error, and a server with another name is refused.

On 2026-12-26 on three nodes: a primary changes under load, the archive can be restored, and the network policies let everything needed
through. **Not checked:** that copies grow, and `cloud`.

## Not in here

- Metrics and alarms. `/metrics` is open to the namespace `monitoring`, but nothing collects it.
- Secrets out of a vault. They are made by hand, as in staging.
- A tag for each version of the images. `make k8s` pushes the name of the environment, so there is no way back to an older one.
- The list of workspaces on a server of its own. It is in the first cell.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | Staging does not change | compared before and after |
| 2 | Every object is valid, also with a second cell | kubeconform |
| 3 | A node goes away under load, and no order is lost | three nodes, 2026-12-26: 78 of 78 paid orders were made, over four times without a node |
| 4 | A database comes back from the archive | three nodes, 2026-12-26: all 101 orders were the same |
| 5 | Copies grow and go | open, on a cluster |

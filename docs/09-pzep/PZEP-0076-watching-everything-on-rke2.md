# PZEP-0076: Watch the whole cluster, each technology and all products, on RKE2

## Status

Accepted, 2026-12-27, with the four [proposals](#to-decide). Steps 1 to 6 are built and tried, step 1 on RKE2 1.35, see
[the cluster itself](../03-architecture-detail-design/10-deployment.md#the-cluster-itself) and [what it runs on](../03-architecture-detail-design/10-deployment.md#what-it-runs-on) and
[where logs and traces are](../03-architecture-detail-design/10-deployment.md#where-logs-and-traces-are),
[watching with three nodes](../03-architecture-detail-design/10-deployment.md#watching-with-three-nodes), [mockhub in staging](../03-architecture-detail-design/10-deployment.md#mockhub-in-staging) and [SMS](../03-architecture-detail-design/10-deployment.md#sms-of-the-products). Until `metap-org/watch` exists, all of it is in `deployments/kubernetes/monitoring` here,
with a folder for each technology that can move as it is.

## Requirement sources

- The owner, 2026-12-26: watching must cover the system, each technology (MongoDB, Postgres, Kafka, RabbitMQ, ClickHouse and others), requests through all services,
  the inside of each service, and a self-made RKE2 cluster. Logs are kept and searched, with cold ones in S3 or SeaweedFS and hot ones in something like
  Elasticsearch or ClickHouse. All of it runs on RKE2. mockhub takes alerts, mail and SMS in dev and staging.
- [PZEP-0075](./PZEP-0075-monitoring-and-gateway.md) built what is there.

## What is there and what is missing

| Wanted | There | Missing |
|---|---|---|
| System | node-exporter and kube-state-metrics: disks, memory, CPU, nodes, pods. The kubelet: volumes, CPU and memory of each container | network and pressure of the nodes, hardware |
| Cluster, before step 1 | alerts for nodes and pods | etcd, API server, scheduler, controller manager, DNS and network plugin. When etcd is slow or its disk full, nobody is told |
| Technologies | Postgres, PgBouncer, Kafka, Valkey, SeaweedFS, Envoy | RabbitMQ and ClickHouse, which waap uses. MongoDB, MySQL and Elasticsearch, which no product uses today |
| Requests through services | OpenTelemetry in metap, Alloy, Tempo, Grafana | waap is on metap 1.2, which has none of it |
| Inside a service | `/metrics` of metap, its rules and dashboard | waap, for the same reason |
| Logs | Loki: search in all lines, 14 days, and from a trace to its lines | on one disk, one copy. A field that is no label is searched by reading the lines, which is slow over many days |
| Cold | nothing. Logs, traces and measures are on local disks | all of it |
| Long time | measures of 30 days, one Prometheus | a year, and a second copy: while the only one starts, nobody is told anything but by the heartbeat |
| mockhub | Docker dev sends Telegram, Slack, mail and SMS of alerts there | staging, there since step 5. metap sends SMS as it sends mail since step 6 |

## Choices of the agent

```mermaid
flowchart LR
    N["nodes, RKE2, technologies, products"] --> P["Prometheus, 2 copies: 30 days"] -->|Thanos| S[("S3: cold")]
    N -->|logs| A["Alloy on each node"] --> L["Loki: search"] --> S
    A -->|"many and wide lines"| C["ClickHouse: 7 days hot"] --> S
    N -->|spans| T["Tempo"] --> S
    P --> M["Alertmanager, 2 copies"] -->|production| H["Telegram, Slack, mail, SMS"]
    M -->|"dev, staging"| K["mockhub"]
```

| Choice | Why |
|---|---|
| **One label for all technologies.** A pod says `watch: rabbitmq` and has a port `metrics`. Built with a small job for each technology in its folder, as each has its own list of measures to keep | today each technology needs a job of its own, and a new product a change in podzone |
| **A folder for each technology:** rules, their tests, a dashboard, and an exporter if the technology has no measures itself. What a cluster does not have stays silent, so all are on | rules for what nobody runs would only be guessed. So RabbitMQ and ClickHouse come now, and MongoDB, MySQL and Elasticsearch with the first product that uses them. It is then half a day for each, tried against a real one |
| **Loki stays for the logs of programs,** with its data in S3 | one line of settings away. It finds words in lines and joins traces with logs, which we use each day |
| **ClickHouse for lines that are many and wide,** such as each request that waap let through or stopped. New parts on a fast disk, older ones moved to S3 by the table itself | waap has it already, and it searches by any field. Hot and cold are one table and one query |
| **Not Elasticsearch** | it needs far more memory and disk for the same lines, and would be one more system beside ClickHouse |
| **Thanos beside Prometheus** for a year of measures in S3, and two copies of Prometheus shown as one | rules and dashboards stay as they are. Mimir does more than one cluster needs |
| **A storage of its own for all this,** a SeaweedFS in `monitoring` or an S3 outside | on the day when the storage of the products is away, its logs are wanted |
| **mockhub in staging in a namespace of its own.** Settings of production that name it are refused at the start | otherwise a real alert could end in the mock, and nobody would notice |

## RKE2 in place of k3s

All of it runs there, and `onprem` too. What differs:

| | RKE2 | To do |
|---|---|---|
| Measures of the control plane | etcd gives none, scheduler and controller manager only to their own node | `etcd-expose-metrics: true` and `bind-address` of the two in `/etc/rancher/rke2/config.yaml` of each server, with a firewall that lets only the cluster in |
| Volumes | brings no storage class | install local-path-provisioner. `onprem` uses that name |
| Address of the gateway | no load balancer by itself | MetalLB, as `onprem` needs already |
| Ingress | brings a controller that we do not use | `disable: rke2-ingress-nginx` |
| DNS | two as soon as there are two nodes, by itself | nothing. With one, a dead node stopped [our rehearsal](../03-architecture-detail-design/10-deployment.md#rehearsed-with-three-nodes) |

## Steps

Each is a change of its own, tried on RKE2 in Docker or virtual machines with the fault caused for real, as in PZEP-0075.

| # | Step | Done when |
|---|---|---|
| 1, done | **RKE2:** its settings, measures of etcd, API server, scheduler, controller manager, DNS and network, with rules and a dashboard | etcd stopped on one node, its disk made slow, a certificate near its end and DNS away each bring an alert |
| 2, done | **Technologies:** the label, the folders, and those we have moved into them. RabbitMQ and ClickHouse new | nothing is lost against today, and a queue that grows and a ClickHouse with too many parts bring an alert |
| 3, done | **Cold:** a storage for it, Loki and Tempo write there | a line of yesterday is found after the pod and its disk are gone. Costs measured |
| 4, done | **Long time and two copies:** Thanos, two of Prometheus and of Alertmanager | one node off, and alerts still come, once and not twice |
| 5, done | **mockhub in staging** for alerts and mail, with a check that a test alert arrived in all four channels | the check fails when a channel is wrong |
| 6, done | **SMS in metap,** as mail is there: a sender by HTTP that is off without its settings, limits against abuse, and mockhub in dev | a product sends an SMS with one call. podzone sends [one](./PZEP-0077-sms-when-shipped.md) |
| 7 | **ClickHouse for wide lines:** table, days on the disk, days in S3, a view in Grafana | a search by any field over 30 days, with its time and cost measured against Loki |
| 8 | **waap** joins: newer metap, the label and the lines. In the session for waap | a request is followed from its edge to its management in one trace |

Steps 1 to 5 do not need each other, but this order brings what hurts most first. Not in here: watching for attacks (SIEM), profiles of programs, and costs of a cloud.

**Size:** about 6 CPUs and 16 GB of memory for all of it with two copies, guessed. Measured in step 4 without anything to watch: 0.2 CPUs and 1.4 GB. Small clusters leave out 4 and 7.

## To decide

| # | Question | Proposal |
|---|---|---|
| 1 | Where does it live? podzone has it now, and waap needs it too | a repository `metap-org/watch`. podzone and waap keep only the rules of their own business. The owner makes the repository |
| 2 | Hot logs | Loki for programs, ClickHouse for wide lines, no Elasticsearch |
| 3 | How long | logs 90 days, traces 14 days, measures 1 year. Lines of waap 7 days hot and 180 days cold. A law or a customer may ask for more |
| 4 | Where is the cold storage | an S3 outside of the cluster if there is one, else a SeaweedFS of its own |

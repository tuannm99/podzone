# PZEP-0075: Watch the services and what they run on, with Gateway API and without a mesh

## Status

Accepted by the owner, 2026-12-25. Step 1, Gateway API, is built and tried in k3s in Docker, not on the owner's cluster. Step 2, logs with
ids, is built, see [what came out](#logs-what-came-out). Step 3, rules and dashboard, and step 4,
[alerts](#alerts-what-came-out) and [infrastructure](#infrastructure-what-came-out), are built too. So is step 5,
[logs in Loki](#loki-what-came-out), and step 6, [traces](#traces-what-came-out). Step 7, [promises and the check from outside](#promises-and-outside-what-came-out), is the last. All of it is built.

## Requirement sources

- The owner, 2026-12-25: plan how services and infrastructure are watched, say whether a service mesh is needed, and put into metap
  what every product can use.
- The owner, 2026-12-25: Gateway API in place of Ingress.
- [PZEP-0067](./PZEP-0067-see-what-is-wrong.md) made measures, rules and a dashboard for our own programs. It left out who gets the
  alerts, traces, a store for logs, and the measures of Postgres, PgBouncer and Kafka.

## What is there and what is missing

| | There | Missing |
|---|---|---|
| Our programs | requests, times, jobs, outboxes, pools, `metap_dependency_up`, 14 rules, one dashboard, `make break` | the version that runs, times of statements |
| Alerts | Prometheus shows them | nobody is told |
| Logs | one id for a request through all programs | JSON, a place to search. Only few lines have the id: metap has 141 calls of `slog` and none passes the context |
| Traces | metap reads and passes on `traceparent` | nobody records a span, so nobody sees which part of a request was slow |
| Infrastructure | nothing | nodes, disks, Postgres, PgBouncer, Kafka, Valkey, storage, gateway, certificates, copies |
| From outside | nothing | a check that buyers can open a shop, from another place than the cluster |

## Service mesh: no

| What a mesh gives | What we have or take instead |
|---|---|
| Who may call whom | NetworkPolicy, written in [PZEP-0052](./PZEP-0052-kubernetes-for-several-nodes.md) |
| Measures of each call | metap has them, with routes and not only addresses. A mesh cannot see jobs, outboxes or SQL, where our time goes |
| Encryption between nodes | WireGuard of the network plugin (Cilium or Calico). Nothing changes for the programs, and Postgres, Kafka and Valkey are in it too |
| Balancing gRPC | `checkout` already does it over DNS |
| Trying again, breaking off | Limits and time-outs are in the programs. A mesh that repeats a payment on its own would be a risk |
| A new version for few users | weights of `HTTPRoute`, see below |

There are about six kinds of calls between our programs. A mesh would be one more system on the way of each of them, for
encryption that the network plugin does with less. In a [test of 2024](https://arxiv.org/abs/2411.02267) mutual TLS made answers
slower by 8 % with Istio Ambient, 33 % with Linkerd, 99 % with Cilium and 166 % with sidecars of Istio.

**Look again when** a customer or a law asks for an identity of each program, when several teams run services that do not trust
each other, or when there are more than about 15 services. Then Istio Ambient, which has no sidecars and is set with the same
Gateway API.

## Gateway API

`ingress-nginx` gets no more fixes, not even for security, [since March 2026](https://kubernetes.io/blog/2025/11/11/ingress-nginx-retirement/).
Our three environments use it. So this comes first.

```mermaid
flowchart LR
    B["Browser"] --> G["Gateway: TLS, limits, size of a body"]
    G -->|"HTTPRoute: *.domain"| E["podzone-edge: pages, paths"]
    G -->|"HTTPRoute: s3.domain"| S[("storage")]
    E --> C["switchyard: cell of the workspace"] --> P["services"]
```

| Choice (agent) | Why |
|---|---|
| Envoy Gateway | It has what we use of nginx today: a limit for each address (`BackendTrafficPolicy`), and OpenTelemetry for the first span of a request. It is the same on our own nodes and in a cloud. Gateway API itself has no limit of requests, so each implementation has its own for that |
| Not Cilium or Traefik as gateway | Good ones, but the first ties it to the network plugin, and with both the limits would be set in another way |
| `podzone-edge` and `switchyard` stay | Which cell has a workspace is in our database. No route of Kubernetes knows it. Pages and the paths of services stay testable in Docker |
| The size of a body moves from annotations into `podzone-edge` | Gateway API has no field for it. The gateway could only do it by keeping whole bodies in memory, which is wrong for files of 200 MB |
| `Gateway` belongs to the platform, `HTTPRoute` to podzone | Who runs the cluster owns addresses and certificates. metap products next to podzone add only a route |

Contract: `Gateway` `podzone` in the namespace `gateway`, with one listener for HTTPS and one for HTTP that only sends to HTTPS. cert-manager
makes the certificate. The network policies name the proxies of Envoy Gateway in place of `ingress-nginx`. All three environments change, and
SonarQube of staging too.

What came out while building it:

- **One HTTPS listener for all names.** The plan had one for each. But a browser uses one connection for all names of a certificate, so a request for the storage
  could come over the connection of the pages, and Envoy looks for its route only in the listener of that connection.
- **The limit is only for IPv4.** With a rule for `::/0`, in a cluster without IPv6, Envoy 1.40 crashed at each start.
- **Envoy sends 1,024 requests at once to a service** and refuses the others. `route.yml` raises that to 10,000.
- **The limit for the storage is gone.** nginx had 100 MB. An upload link of metap is signed for one size, and another size gets 403.

**Moving without a break:** the gateway gets an address of its own beside nginx. Test with the name of a host sent by hand, change DNS, wait a day,
then remove nginx. [Step by step](../03-architecture-detail-design/10-deployment.md#the-gateway).

## How it is watched

```mermaid
flowchart LR
    M["our programs, on metap"] -->|"/metrics"| P["Prometheus"]
    I["nodes, Postgres, Kafka, gateway"] -->|"/metrics"| P
    M -->|"logs, JSON"| A["Alloy on each node"] --> L["Loki"]
    M -->|"spans, OTLP"| A2["Alloy: keeps slow and failed ones"] --> T["Tempo"]
    P --> AM["Alertmanager"] --> H["a person"]
    P --> G["Grafana"]
    L --> G
    T --> G
    O["check from outside"] --> H
```

| Choice (agent) | Why |
|---|---|
| Prometheus, Grafana, Loki, Tempo, Alloy | Prometheus and Grafana are there. The other three use the same Grafana, so a slow request leads to its trace, and from there to its logs. Programs only speak OpenTelemetry and Prometheus, so each part can be replaced |
| Loki and Tempo as one program each, with a volume of their own | Small. Alerts depend on neither of them. Not in the storage of an environment: its lines are wanted when that is away |
| Logs for 14 days, traces for 7, measures for 30 | To begin with |
| Spans of all failed and slow requests, and of 1 % of the others | At 500 orders a second all of them would be more data than anybody reads |
| No measure names a workspace, but logs and spans do | With 100,000 workspaces each measure would be 100,000 rows. "Who makes the load" is a question for the logs |
| A check from outside of the cluster | A cluster that is down tells nobody |

### Infrastructure

| Part | Measures from | An alert when |
|---|---|---|
| Nodes, pods | node-exporter, kube-state-metrics | a disk is full in 4 days, a pod starts again and again, memory ended a program, a node is away |
| Postgres | CloudNativePG, port 9187. In a cloud `postgres_exporter` | a replica is behind, the archive fails, connections over 80 %, numbers of transactions run out |
| Copies | CloudNativePG, and the end of the nightly job | the last good copy is older than 26 hours |
| PgBouncer | `pgbouncer_exporter` | callers wait, or one CPU is full |
| Kafka | Strimzi's exporter | a partition has too few copies, a reader falls behind |
| Valkey, SeaweedFS | `redis_exporter`, its own port | the storage is nearly full |
| Gateway, certificates | Envoy, cert-manager | 5xx that our programs did not send, a certificate ends in 14 days |

Alerts of the infrastructure are warnings, unless data can be lost. A person is woken by what buyers notice:

| Promise, over 30 days | Woken when |
|---|---|
| 99.9 % of the pages of shops without an error | the errors that a month may have are gone in 2 days |
| 99.9 % of orders and payments without an error, 99 % within 2.5 s | the same |
| 99.9 % of paid orders made within a minute | the same, or one fails for good |

## What goes into metap

All of it is off or adds only, so that waap changes nothing. metap is tested with waap in its CI.

| # | In metap | A product then has | Setting |
|---|---|---|---|
| 1 | **Logs with ids by themselves.** A handler of `slog` takes request, trace, workspace and job from the context. The calls in metap pass the context | each line of a request can be found, without a word in the product | `LOG_FORMAT=json`, default `text` |
| 2 | **Traces.** Spans of OpenTelemetry for requests in and out, SQL without values, jobs, outbox and events. The job of a request belongs to the trace of the request | "this order took 1.8 s, of which 1.5 s in one statement" | `OTEL_EXPORTER_OTLP_ENDPOINT`, default none |
| 3 | **More measures.** Version (`metap_build_info`), times of statements, calls to other services, and from a slow bar of the chart to its trace (exemplars) | a chart shows that it began with a new version | none |
| 4 | **`pkg/observe`** for programs that metap does not run. It is `internal/measures` of podzone, with 1 to 3 | storefront and checkout delete theirs. waap can use it too | none |
| 5 | **Rules, their tests and a dashboard** as files of a release, for all that metap measures. 10 of the 14 rules of podzone are not about podzone | a new product is watched on its first day, and writes only rules for its own business | none |
| 6 | **A port of its own for `/metrics`, `/health` and `/ready`** | nothing public can reach them, also when a route is wrong | `INTERNAL_PORT`, default none |

### Logs: what came out

- **`observe` is in `pkg` and not in `pkg/kit`**, as `pkg/kit` may only use the standard library and Prometheus is none of it. The part for logs,
  `pkg/kit/logs`, is there.
- **A job keeps the id of the request that asked for it.** It had only its own before, so a search ended where the job began. Its line also names the
  record it is about.
- **An order has the id of its checkout.** Else a search for the order would not find what happened before there was one. The buyer does not see it.
- **Lines of small programs have the route and not the path**, as the path of a checkout has a key in it that lets anybody see the order.
- **Exemplars came with step 6,** and `INTERNAL_PORT` with step 7.
- **Cost:** 3 µs of a CPU for each request, 0.5 % of a read of one record, measured alone. In `make load`, old and new in
  turns, nine runs gave 2,145 and 2,162 reads a second on average. Two runs of the same version differ by up to 20 %.

### Alerts: what came out

- **Ten rules are in metap** (`pkg/observe/rules`) and four are left here: `OrdersLate`, `OrdersFail`, `ShopsHearNothing` and `ViewsLost`. podzone
  has a copy of those of metap, as Docker and Kubernetes need files, and a test compares it.
- **All four channels**, as the owner wants: Telegram, Slack and mail for all, and SMS for critical ones only. An SMS costs money and wakes people.
- **SMS needs no program of ours.** Alertmanager can send JSON of any shape since 0.32. A provider that only takes forms, such as Twilio, would need one.
- **Docker dev uses mockhub** for all four and the same files as a cluster, so what is tried is what runs.

### Infrastructure: what came out

- **19 rules in `infrastructure.yml`.** metap's rules now only look at targets with the label `service`, or a node would count as a program that is down.
- **Postgres is asked for sums only.** The usual measures have rows for each database, and here that is each workspace. CloudNativePG and
  `postgres-exporter` read the same file of queries.
- **The proxy that serves a certificate says when it ends**, and not cert-manager. So it is also told when cert-manager is away or its certificate is not used.
- **No operator for Prometheus.** One file finds all pods, and the operator would be one more thing to keep.
- **The storage of `onprem` would have stopped at 100 GB of its 200.** SeaweedFS had a fixed number of volumes. Now it takes what the disk has.
- **Tried in k3s in Docker**, with short waiting times. 16 of the 19 were caused there, and all came to mockhub that another alert did not already say. CloudNativePG ran
  with two copies, without its archive. Three have only their tests: `PostgresTransactionIds`, `PgBouncerBusy` and `KafkaCopiesMissing`. The exporter of Strimzi
  and the age of the archive are written after their source code and did not run, as this place cannot load them.


### Loki: what came out

- **The lines are in a volume and not in our storage**, as first planned. One Loki serves all environments, and it must work when the storage of one does not.
- **An alert leads to its lines in two ways:** by a click in the dashboard "Logs", and by a link in the message.
- **The ids are not labels.** Loki makes a file for each label value, so a search for an id reads all lines of the time that is asked for.
- **Alloy leaves out good answers to health checks.** They were most lines of a quiet stack.
- **Tried:** in Docker, stopping a program and following its alert to its lines, and stopping Loki for 40 seconds, after which no line was missing. In k3s, lines from
  before Loki was there and from a job that had ended, and a restart of Alloy, which sent nothing twice.

### Traces: what came out

- **One trace goes from the checkout through podzone to the job that made the order.** It ends where an event begins: what the storefront does with it is
  not in there.
- **The gateway is in it only on request,** with `components/gateway-traces`. Without a ready pod of `traces` Envoy Gateway calls the gateway not accepted, though
  it goes on, and each start of that pod makes it close its connections. Watching must not do that to shops unasked.
- **The gateway wrote whole addresses**, in its spans and in its log, and that of a checkout has a key in it. Alloy takes them out of the spans, and the log
  now has the route.
- **Statements are only sent for work that failed or took 100 ms.** Sending all made reading one record cost about 11 % more CPU.
- **Cost:** two copies of podzone with the same load at the same time, one with traces. Requests a second fell by 1 to 2 %, which keeps the promise of 3 %.
  The CPU of podzone for reading a record rose by 6 %, and by 4 % for a list. Two copies without traces differed by up to 5 %. Placing orders varied too much
  to say.
- **One Alloy chooses**, as it must see all spans of a trace. When that is too much for it, a second row that sends each trace to the same one comes before it.
- **Tried:** all of it in Docker, with an order and the ways from a dot to its trace and from a trace to its log. In k3s the gateway, with and without
  `monitoring`, Tempo and Alloy.

Not in metap: Prometheus, Loki, Tempo, exporters, `Gateway`. Those belong to a cluster and not to a program. podzone keeps its manifests until a
second product runs on the cluster, and then they get a repository of their own.

### Promises and outside, what came out

- **The rules of promises are in metap.** A product records three numbers for each promise, and metap makes the alerts and the dashboard of them. podzone has four promises.
- **2.5 seconds and not 2,** as the histogram of requests has a step there.
- **"Or one fails for good" needs no rule here:** `OrdersFail` already wakes somebody.
- **Orders need a new measure,** `metap_job_age_seconds`: from when a job was asked for until it was done. It has no order that still waits, which `OrdersLate` has.
- **Two signs of life.** `Heartbeat` always fires and goes to `HEARTBEAT_URL`, a service outside. `deployments/outside` asks for a shop and an order from another
  computer, and has a heartbeat of its own.
- **`INTERNAL_PORT` is 4000 in clusters.** Docker dev does without it.

## Steps

Each is one pull request or two, and works without those after it.

| # | What | Where | Done when |
|---|---|---|---|
| 1 | Gateway API in place of Ingress | podzone | all environments render and fit the schemas, and in a local cluster pages, uploads, limits and certificates work |
| 2 | Logs with ids, `observe`, more measures | metap, podzone | one search by the id of an order shows its lines of all programs. `make load` is not slower by more than 3 % |
| 3 | Rules and dashboard in metap | metap, podzone | podzone has four rules left, and `make alerts-check` and `make break ALERTS=1` pass |
| 4 | Infrastructure and Alertmanager | podzone | for each alert somebody caused it once and got the message |
| 5 | Loki with Alloy, also in `make watch` | podzone | Grafana goes from an alert to the logs of that service and time |
| 6 | Traces and Tempo | metap, podzone | one trace from the gateway through checkout and podzone to the job that made the order. `make load` is not slower by more than 3 % |
| 7 | Promises and the check from outside | podzone | stopping the cluster tells somebody |

Steps 1 and 4 need a cluster to be really shown. A cluster of kind or k3d in Docker shows most of it, and the owner's cluster the rest.

## Not in here

- A mesh, and encryption between nodes: a setting of the network plugin, to be made with the cluster.
- Watching browsers of users, and profiles of CPU all the time. Each can come later over the same way.
- Paying a service such as Datadog. Because of OpenTelemetry this stays possible.

## Choices for the owner

1. **Who gets alerts, and where:** Telegram, Slack, mail and SMS, with mockhub in Docker dev, 2026-12-25. The keys of a cluster and a provider for SMS
   are still to be chosen.
2. **Envoy Gateway.** Yes, 2026-12-25.
3. **Loki, Tempo and Alloy** in the cluster. They need about 2 CPUs and 4 GB of memory, an estimate. Yes, traces last, 2026-12-25.
4. **No service mesh.** Yes, 2026-12-25.

## Links Back To Delivery

- [SRS baseline](../01-srs/podzone-srs.md)
- [Traceability matrix](../01-srs/traceability-matrix.md)
- [Status](../STATUS_CURRENT.md)

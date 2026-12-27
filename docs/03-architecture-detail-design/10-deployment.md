# Deployment

Parent index: [03 Architecture Detail Design](./README.md). The programs are described in
[02 Architecture Overall](../02-architecture-overall/README.md).

## Development

`make dev` runs `deployments/docker/metap.yml`: PostgreSQL with PgBouncer, SeaweedFS (S3), Mailpit, `tenant-manager`,
`podzone` twice, `catalog`, `storefront` and `checkout` with Valkey, Kafka, and Caddy on port 8090, which sends requests to the services by path. Vite serves
`web/` and `editor/` outside of Docker.
Ports, databases and keys are for this computer only.

`http://platform.localhost:5180` is the page for blank products. Sign in with `admin@podzone.dev` and `podzone-dev-admin`.

### A second cell

`deployments/docker/metap/cells.yml` adds the cell `b`: a second PostgreSQL with its PgBouncer, and its own `podzone`, workers,
`storefront`, `checkout` and queue. `switchyard` sends each request to the cell of its workspace. New workspaces go to the cell
that has fewer. Give both files to every command, or the services forget the cell:

```bash
C="docker compose -f deployments/docker/metap.yml -f deployments/docker/metap/cells.yml"
$C up -d --build --wait
$C run --rm --build move <id of the workspace> b          # or: default, to take it back
```

[PZEP-0051](../09-pzep/PZEP-0051-cells.md) says what a cell is, [PZEP-0063](../09-pzep/PZEP-0063-pods-of-a-cell.md) how the
programs are divided, and the README of `tenant-manager` what to do when a move breaks
off.

### Rules of access in memory

podzone keeps roles and policies in memory (`POLICY_CACHE_SNAPSHOTS`). Each change of them raises `meta_permission_version` in the
database of the workspace, also a change with plain SQL. The check of the session reads this number with each request
(`PERMISSION_CHANGES_AT_ONCE`), so a changed right applies in all pods with the next request. Only requests with an API key can
have the old one, for up to 45 seconds.

### Load

`make load` puts load on the running dev and prints how it did. The first time, `cmd/podzone-load` signs up 50 workspaces with 20
shops each and gives the first one 100,000 orders, which takes some minutes and 3 GB. Later runs use them again. Each case takes
8 seconds:

| Case | Asks | For |
|---|---|---|
| `read`, `list`, `place`, `page` | podzone | one order, 20 orders, a new order, a new page of a shop |
| `large` | podzone | 20 orders of the workspace with 100,000 |
| `buyer`, `blanks` | the storefront, `catalog` | a page that is kept, the blank products |
| `checkout` | `checkout` | an order with its payment |
| `visits` | the edge | pages of 1,000 shops, of which a tenth gets two thirds |
| `day` | the edge | the same, and in 1,000 requests 50 of teams and 5 orders |
| `peak` | the edge | one shop that all callers open at once, 1 in 100 orders |

A run fails when a request failed, when a paid checkout is no order or is one twice, or when a case has less than 80 % of its
best speed or needs clearly more SQL. It tries such a case a second time first. `LOAD=-accept` takes the new numbers when they are
right. The best ones are kept for each group of settings.

```bash
make load                              # 32 callers
make load LOAD="-callers 96 -only day,peak"
docker compose -f deployments/docker/metap.yml up -d --scale podzone=3 podzone      # then it asks all three
```

| Column | Meaning |
|---|---|
| `best` | requests/s to compare with, from earlier runs with the same settings |
| `SQL each` | statements through PgBouncer for a request, with what follows from it, such as the audit trail |
| `wait ms each` | how long a request waited in podzone for a connection |
| `connections` | the most that Postgres had for databases of workspaces |

After that it says how long the history of records needed to be complete, and what podzone asks the databases while nobody
works. All of it runs on one computer, also the callers. So compare runs with each
other, on the same computer, with nothing else running. The difference between two runs of the same code was up to 10 %.

### 500 orders a second

`make load` waits for an answer before it asks again, so a slow stack only gets less to do. `make orders-target` starts 500 orders in
each second whatever happens, as buyers would, and says whether the stack kept up for five minutes. It takes about 20 minutes:

1. Take a Linux computer with Docker, Compose 2.24.4 or later, Python, 16 CPUs or more, 32 GB of memory and 60 GB free on a fast disk (NVMe). In a cloud, take one
   whose CPUs are not shared with others. Nothing else runs there, also no `make dev`.
2. `git clone` this repository there and run `make orders-target`.
3. The result is on the screen and in `tmp/orders-target`. `make orders-target TARGET=--clean` removes the stack and its data.

It has a stack of its own (`deployments/docker/metap/target.yml`): Postgres with up to 8 CPUs, 3 `podzone`, 2 `podzone-orders`, 2 `checkout`.
Three quarters of the CPUs are for the stack and one quarter for the load, so that they do not disturb each other. It goes
up in steps, 100, 200, 300 and 400 for a minute each, and stops at the first one that is not kept up. So a failed run says how many
orders the stack does take, and which program had no CPU left. The top of `scripts/dev/measure_orders.py` says when a step counts as
kept up.

Orders are spread over 50 workspaces and 1,000 shops. One shop alone gets fewer, as its workspace has two connections to Postgres.
All runs on one computer, so the network between nodes and the second copy of each commit in `onprem` are not in the numbers.

## Watching it

Each of our programs answers `GET /metrics` for Prometheus. In a cluster that, `/health` and `/ready` are on port 4000 (`INTERNAL_PORT`), which no service
and no route has, and the port of the program answers 404 to them. Only the monitoring and the kubelet reach it. No measure names a workspace.

`make watch` starts Prometheus and Grafana beside the running dev: http://localhost:9090/alerts shows what is wrong, and http://localhost:3000 has
dashboards for any program on metap, shops and orders, what they run on, each technology, and the logs. A cluster gets the same from
`deployments/kubernetes/monitoring`, once for all environments, or from [`monitoring-three-nodes`](#watching-with-three-nodes). Their `kustomization.yml` say how. It finds pods of all namespaces.

| Measure | Look at it when |
|---|---|
| `http_request_duration_seconds`, `http_requests_total` | first |
| `metap_dependency_up` | errors appear. 0 is what the program needs and does not reach: `database`, `workspaces` (their databases through PgBouncer), `storage`, `kafka` or `valkey` |
| `metap_db_acquire_wait_seconds_total`, `metap_db_acquire_waits_total` | requests are slow. It grows when a pool in podzone is too small. A wait in PgBouncer is not in it: that is `pgbouncer_pools_client_maxwait_seconds` |
| `metap_db_statement_seconds{pool,does}` | requests are slow and no pool waits. `service` is the database of podzone, `tenant` those of workspaces |
| `metap_call_duration_seconds{to,status}` | storefront or checkout are slow: how long podzone took for them |
| `metap_build_info` | something began to fail: did a new version start then? |
| `metap_db_pools_open{pool="tenant"}` | you want to know how many workspaces are in use |
| `metap_jobs_oldest_wait_seconds`, `metap_jobs_open` | orders or images come late. More than a minute needs more workers |
| `metap_jobs_total{outcome="failed"}` | orders or images are missing |
| `metap_outbox_oldest_seconds` | the history of records is behind, or no job starts. Normal is a few seconds |
| `storefront_answers_total`, `storefront_views_total`, `checkout_requests_total`, `catalog_answers_total` | buyers or guests complain |

Each copy sees the same queue, and may see the same outboxes. So take `max` and not `sum` over the copies for
`metap_jobs_open`, `metap_jobs_oldest_wait_seconds` and `metap_outbox_*`. podzone reads these every
`METRICS_DATABASE_SECONDS`, 15, and only looks at outboxes of workspaces in use.

### What it runs on

| Part | Who tells Prometheus |
|---|---|
| The cluster | its parts themselves, see [the cluster itself](#the-cluster-itself) |
| Nodes, pods, volumes | `node-exporter`, `kube-state-metrics` and the kubelets, in `monitoring/`. Not in Docker dev |
| RabbitMQ, ClickHouse | themselves. podzone has neither, but other products do |
| Postgres | CloudNativePG itself in `onprem`, and `postgres-exporter` elsewhere. Both ask `postgres-measures/queries.yml` |
| PgBouncer, Valkey | a second container in their pods |
| Kafka | an exporter by Strimzi, and `kafka-exporter` in staging |
| Storage | SeaweedFS itself. In a cloud its provider watches it |
| Gateway | its proxies, also when the next certificate ends |
| Copies of the databases | the time of the last good nightly job, or that of the archive |

- **Postgres has no measures for each database**, as every workspace has one. The usual ones made two rows for each of 837 databases in dev. Ask
  `pg_stat_database` about a single one.
- **PgBouncer has two rows for each workspace that was busy in the last hour**, with the name of its database. It has no sum of them.
- **Not watched:** the Postgres and the storage of a cloud beyond what our queries see. Set alarms of the cloud for their disks and copies.
- `kubectl apply -k` of the stores starts PgBouncer again, one copy after the other, and in staging and `onprem` also the storage, which has one copy.
  Nobody can upload for some seconds then.

**Each technology has a folder in `monitoring/`,** with how to find it (`jobs.yml`), its alerts with their tests, and its dashboard. A pod of any product in any
namespace is watched when it has these two, and nothing changes here:

```yaml
metadata: { labels: { watch: rabbitmq } }
spec: { containers: [{ ports: [{ name: metrics, containerPort: 15692 }] }] }
```

| `watch:` | What gives the measures on that port |
|---|---|
| `postgres` | [postgres-exporter](../../deployments/kubernetes/postgres-exporter/postgres-exporter.yml) with our queries. CloudNativePG needs no label, but the queries |
| `pgbouncer` | `pgbouncer-exporter` as a second container |
| `kafka` | `kafka-exporter`. That of Strimzi needs no label |
| `valkey` | `redis_exporter` as a second container, also for Redis |
| `seaweedfs` | itself, with `-metricsPort` |
| `rabbitmq` | itself, with the plugin `rabbitmq_prometheus`, port 15692 |
| `clickhouse` | itself, port 9363, with the lines at the head of its `jobs.yml` in `config.d` |

A network policy must let the namespace `monitoring` in. The proxies of Envoy Gateway and the parts of RKE2 need nothing.

Tried on 2026-12-27 in k3s in Docker, with the stores of staging in one namespace and RabbitMQ and ClickHouse in another: all were found. A queue without a reader,
one with a slow reader, messages in a `.dlq`, RabbitMQ without memory, and ClickHouse with too many parts and with writes that it refused each brought their alert.
`RabbitPeersAway`, `ClickHouseWritesFail`, `ClickHouseReadOnly` and `ClickHouseReplicaBehind` have tests of their rules but were not caused.

### The cluster itself

RKE2 is watched too, by `monitoring/rke2/`: etcd, API server, scheduler, controller manager, DNS, network, certificates and the copies of etcd.
The dashboard is "The cluster itself". Another kind of cluster has none of these parts, so there it says nothing.

**Each server needs some lines in its `/etc/rancher/rke2/config.yaml` for that.** [onprem/rke2.yaml](../../deployments/kubernetes/onprem/rke2.yaml) is a
whole one. Without them `MeasuresMissing` tells about etcd, scheduler and controller manager.

**The firewall of the nodes must let only the nodes and the pods to these ports**, as etcd asks nobody for a password and tells its measures to all:

| Port | Of |
|---|---|
| 2381 | etcd |
| 9091 | network |
| 10257, 10259 | controller manager, scheduler |
| 9345, 10250 | RKE2, kubelet |

**A copy of etcd** is made each 12 hours on the disk of each node. To have them outside too, take the two lines at the end of that file, and make this once:

```bash
kubectl create secret generic etcd-copies -n kube-system --type etcd.rke2.cattle.io/s3-config-secret --from-literal=etcd-s3-endpoint=<host> \
  --from-literal=etcd-s3-bucket=<bucket> --from-literal=etcd-s3-access-key=<key> --from-literal=etcd-s3-secret-key=<secret>
```

`etcd` has all secrets of the cluster, so its copies are as secret as they are. The token of the first node is needed to read one, and must be kept elsewhere.

**When more than half of the servers are lost,** on one that is left:

```bash
kubectl get etcdsnapshotfiles      # before, or look into the bucket. Take the newest
systemctl stop rke2-server
rke2 server --cluster-reset --cluster-reset-restore-path=<name of the copy> --etcd-s3 --etcd-s3-endpoint=<host> --etcd-s3-bucket=<bucket> \
  --etcd-s3-access-key=<key> --etcd-s3-secret-key=<secret>
systemctl start rke2-server        # then on each other one: remove /var/lib/rancher/rke2/server/db and start it
```

This brings back what Kubernetes knows, and not the volumes. For a copy on the disk of that node leave out the lines with `s3`.

**Tried** on 2026-12-27 with three nodes of RKE2 1.35 in Docker:

| What was done | What came |
|---|---|
| All DNS off | `DnsAway` after 1 minute |
| The disk of etcd on one node made slow, 0.8 s for a write | `EtcdSlow` after 5 minutes. Kubernetes went on |
| So slow that etcd did not answer | RKE2 ended itself on that node, another took the lead, then `NodeAway` and `EtcdMemberAway` |
| Certificates for only 10 days | `ClusterCertificateEnds`. After a new start of RKE2 they had a year again |
| Two of three nodes off | `EtcdStopped` after 95 seconds. Pods on the third went on, also Prometheus |
| etcd from its copy in the storage | the API was back after 70 seconds. That the other two join again was not tried |

`DnsAlone`, `DnsFails`, `EtcdFull`, `EtcdChangesLeader`, `EtcdCopyOld`, `ClusterApiFails`, `NetworkFails`, `NodeShortOf` and `ClockWrong` have tests of their rules, or only a
look at their measures, but were not caused.

### Logs

The dashboard "Logs" has the lines of all programs and of what they run on, for 90 days. It filters by environment, cell, program, level and text.
Click an alert in it for the lines of that program. A message about an alert has a link that does the same, if `GRAFANA_URL` is in the secret
`alertmanager`.

- Alloy runs on each node, reads the files of its pods and sends them to Loki. A line has the same `namespace`, `cell` and `service` as the measures of its
  program. In Docker dev it reads from Docker instead.
- Good answers to `/health`, `/ready` and `/metrics` are left out, as they are most of the lines of a quiet program.
- When Loki is away, Alloy waits for it and sends the lines later. After some minutes it gives up, and `LogsLost` tells it. No program waits for Loki.
- Loki takes 4 MB of lines a second at most, so that one broken program cannot fill the disk in a night.
- Loki asks for no password. Only Grafana, Alloy and Prometheus reach it, and the lines have ids of customers, so be careful who gets the password of Grafana.

### Where logs and traces are

Loki and Tempo write to an S3 of their own, and have only the last hour on their own disks. It is not the storage of the shops, whose lines are wanted when it is away.

- **`cold` in `monitoring/` is that S3:** SeaweedFS with one copy, on the disk of one node. When that disk dies, all old lines and traces are gone.
- **An S3 outside of the cluster is better.** Make three buckets and a login for them, put the login in the secret `cold`, and in `kustomization.yml` set the
  literals of `cold` (address without `https://`, `S3_INSECURE=false`, region, buckets) and take `cold.yml` out. The buckets need no rule that deletes: Loki and Tempo do it.
- **When Loki or its node dies with its disk, up to about 75 minutes of lines are lost:** a line goes to the S3 after an hour at the latest, and the index
  that finds it every 15 minutes. For Tempo it is about half an hour. A restart alone loses nothing. With
  [three nodes](#watching-with-three-nodes) no line is lost.
- **Loki, Tempo and what packs old measures do not start while the S3 is away.** Those that run go on.
- **When the S3 is away nothing is lost,** as long as the disks of Loki and Tempo have room. The lines of the last hour can still be searched, and `LogsOnlyHere` tells it.
  **Older lines are then missing in a search without an error,** and come back up to 5 minutes after the S3 does.

Tried on 2026-12-27 in k3s in Docker: Loki and Tempo killed and their volumes deleted, and the S3 away for 16 minutes. A line of six days ago among 400,000 was found in
half a second to a second. Not tried: an S3 outside, and the deletion after 90 and 14 days.

How much room: an order made 17 lines in dev, about 5 KB, which Loki packs to an eighth.

| All day | For 90 days |
|---|---|
| 1 order a second | 5 GB |
| 20 orders a second | 100 GB, the volume of `cold` |
| 500 orders a second | 2.4 TB. Take an S3 outside, or fewer days (`retention_period` in `loki.yml`) |

Nothing is deleted sooner when the disk is full, but `DiskFills` tells it before.

### Watching with three nodes

`monitoring-three-nodes` is `monitoring` with copies on other nodes. Take it when the cluster has three nodes or more:

| Part | Copies | While one node is off |
|---|---|---|
| Prometheus | 2, which each see all | Grafana shows both as one, through Thanos |
| Alertmanager | 2, which agree on who tells it | an alert still comes, and once |
| Loki | 3, which each have all lines | lines come in and are found. Without two of them no line is taken, and Alloy waits |
| Grafana, `kube-state-metrics`, the Alloy for traces | 1 | they start elsewhere, a minute and a half after the node is gone |
| Tempo, `cold` | 1 | no traces and no old lines and measures until their node is back. An S3 outside keeps the last two |

- **Measures stay for a year.** Prometheus has 30 days itself. Beside it Thanos copies them every 2 hours to the bucket `measures`, and Grafana finds them as before.
  All stay as they are: with fewer measures for old times the dashboards were empty, as they ask for the rate of 1 to 5 minutes.
- **Room for them:** about 8 GB a year for 1,000 series with both copies, guessed with 2 bytes for each measure. `count({__name__!=""})` says how many series there are.
- **After two faults within an hour a search can miss lines for a while.** Loki answers when two of three did, and those may be the two that were away. The third
  still has the lines, and they are found again when it wrote them to the S3, after 80 minutes at the latest.
- `MeasuresOnlyHere` and `MeasuresNotPacked` tell when Thanos cannot work, `AlertmanagersApart` when messages would come twice.
- There must be one `thanos-compact` for a bucket. So two clusters need two buckets.

Tried on 2026-12-27 in k3s in Docker with three nodes. The one with a Prometheus, an Alertmanager, a Loki, `cold` and `kube-state-metrics` was killed: no line and no
heartbeat was missing, and `NodeAway` came once, 5 minutes later. Then
a second Loki lost its disk: a third of the lines was not found at first, and all of them were once the third had written. A year of measures of our making was drawn in a quarter of a second. All of it together took 0.2 CPUs
and 1.4 GB of memory, without programs of ours to watch.

### Traces

A trace shows where the time of one request went: each call to another program, each statement, each wait for a connection, and the job that made the
order. Tempo has them for 14 days. The ways to one, all in Grafana:

- a dot in the chart "99 of 100 are faster than" is a slow or failed request. Click it;
- open a line in the dashboard "Logs", then "Trace";
- in "Explore" with Tempo, `{name="job checkout.place" && duration>1s}` finds the slow ones. Each line of a trace leads back to its log.

What to know before you read one:

- **Most traces are not kept.** Alloy waits 10 seconds, then keeps those that failed, those that took 500 ms or longer, and 1 % of the others
  (`KEEP_PERCENT`). It keeps at most 300 spans a second of the failed ones, and as many of the slow ones. A trace is slow too when its job came late.
- `storefront` makes spans of only 5 % of its pages, as it has thousands a second. The gateway has none, unless you add
  `components/gateway-traces`, which says what that costs.
- **The statements of quick work are not there.** A program only sends them when its request or job failed or took 100 ms (`TRACE_PARTS_MS`), as they are most of the
  spans and of the cost. A trace of 600 ms can so have a part of 80 ms without its statements.
- Orders that were made together have the same time in each of their traces. The statements are in the trace that the link of the job leads to.
- A statement has no values, a request has its route and not its path, and a failed statement has its code and not its text.
- What the storefront does with an event of Kafka, and files that go to the storage, are not in a trace.
- When nobody takes the spans, they are lost, and a program says so in its log once a minute. No request waits for them. `TracesLost` tells it when Tempo or
  Alloy refuse some.
- Without `monitoring/`, remove `OTEL_EXPORTER_OTLP_ENDPOINT` from `base/config.yml`. In Docker dev `make watch` sets it, and keeps all traces with all statements.
- There is one Alloy for them, as it must see all spans of a trace. While it starts again, about ten seconds of traces are lost.

### Alerts

`alerts.yml` has the rules about shops and orders, `infrastructure.yml` those about nodes, pods and the watching itself, and each folder those about its technology. Those that every program needs are in metap, and `metap/` has a copy: after a change of
metap in `go.mod`, run `make metap-rules`. A test fails without that. `make alerts-check` tests all.

Alertmanager tells Telegram, Slack and a mailbox about all alerts, and sends an SMS for the critical ones. It says it once for an environment,
again after 2 hours for a critical one and 12 for a warning, and when it is over, but that not by SMS. When a second program fails, the same message comes
again with both, after a minute for a critical one and 5 for a warning.

**In a cluster nobody is told until the secret `alertmanager` is there.** A channel without its settings is off, so it can begin with one:

| Channel | Settings |
|---|---|
| Telegram | `TELEGRAM_BOT_TOKEN` from @BotFather, `TELEGRAM_CHAT_ID` of the person or group. The bot must be in the group |
| Slack | `SLACK_WEBHOOK_URL`, an "incoming webhook" of a channel |
| Mail | `MAIL_TO`, `MAIL_FROM`, `SMTP_ADDRESS` as `host:port`, `SMTP_USER`, `SMTP_PASSWORD` |
| When all of it is gone | `HEARTBEAT_URL`, see [from outside](#from-outside) |
| Link to the logs | `GRAFANA_URL`, such as `https://grafana.example.com`. Without it the messages have no link |
| SMS | `SMS_URL`, `SMS_TO`, `SMS_PAYLOAD` such as `{"to": "TO", "body": "TEXT"}`, and `SMS_TOKEN` or `SMS_USER` with `SMS_PASSWORD`. The provider must take JSON, as Alertmanager cannot send forms, which Twilio wants |

```bash
# alerts.env, which is not for git: one NAME=value in each line, without quotes around the value
kubectl create secret generic alertmanager -n monitoring --from-env-file=alerts.env
kubectl rollout restart -n monitoring statefulset/alertmanager
kubectl logs -n monitoring alertmanager-0 | grep "alerts go to"
```

In Docker dev all four go to [mockhub](https://github.com/tuannm99/mockhub), with the same files as in a cluster. `make alerts-try` sends a
critical alert and a warning and checks what arrives, and http://localhost:8686 shows the messages. The first time it builds mockhub, which takes long.
Without `make alerts-try` before it, mockhub is not there, and `make watch` only shows the alerts.

#### mockhub in staging

`deployments/kubernetes/mockhub` puts mockhub into a staging cluster, in the namespace `mockhub`. The four channels and the mails of podzone end
there, and nothing goes to a real person. The head of its `kustomization.yml` has the commands. The image has to be built once, as nobody publishes one:
`make mockhub-image`.

- **To read what came:** `kubectl port-forward -n mockhub svc/mockhub 8686`, then http://localhost:8686 with any name and the token of the secret
  `mockhub`. All pods can send to it. Only the job below can read, as the mails have links to sign in.
- **Every 6 hours the job `alerts-try`** gives Alertmanager a critical alert and a warning, and looks whether each channel has them once, and the SMS
  only the critical one. Its log says which channel is wrong. When it did not succeed for 7 hours, `AlertsNotSeen` tells it.
  To try it now: `kubectl create job -n mockhub --from=cronjob/alerts-try try`, about a minute.
- **Not in production.** Alertmanager does not start with an address of mockhub where this folder is not applied, so a secret that was copied by mistake is
  noticed. A test fails when the settings of `onprem` or `cloud` name mockhub. For production the real channels have to be tried by hand, as nobody else can
  say that a phone rang: `kubectl exec -n monitoring alertmanager-0 -- amtool --alertmanager.url=http://localhost:9093 alert add Try severity=critical --annotation=summary=try`

Tried on 2026-12-27 in k3s in Docker with two nodes: all four channels got both alerts, with one and with two Alertmanagers. With a wrong setting for
each channel the job failed and named it. It also failed when the two Alertmanagers could not reach each other, and all came twice.

| Alert | What to do |
|---|---|
| `PromiseBreaks`, `PromiseSlips` | [Promises](#promises). Look for what fails with the dashboard "Logs" and the traces, as for `RequestsFail` |
| `SmsFails` | the log of the service has the answer of the provider: no money left, a login that ended, or it is away |
| `SmsLimit` | look in `meta_sms` who sends so many. Somebody abuses a page, or the [limits](#sms-of-the-products) are too low by now |
| `ServiceDown`, `CopyDown` | look why the pods do not run |
| `DependencyDown` | bring back what `name` says. All goes on by itself after that, see [when a part is away](#when-a-part-is-away) |
| `RequestsFail`, `RequestsSlow` | look for "internal error" and "slow query" in the log of the service |
| `OrdersLate` | more copies of `podzone-orders`. If the log says that a database is away, that one first |
| `OrdersFail` | a buyer has paid and gets no order. The job in `meta_queue_jobs` has the reason in `last_error` |
| `JobsLate`, `OutboxLate`, `PoolsWait` | more workers, or larger pools |
| `JobsFail`, `ViewsLost`, `ShopsHearNothing` | the log of the worker, or of the storefront |
| `ChannelFails` | the log of Alertmanager has the answer of that channel. Mostly a key that ended, or an address that changed. `webhook` is SMS or the heartbeat |
| `AlertsNotSeen` | `kubectl logs -n mockhub -l app=alerts-try` says which channel is wrong. Only in [staging](#mockhub-in-staging) |
| `NothingMeasured`, `MeasuresMissing` | Prometheus finds no pods, or cannot reach them: labels, network or rights |
| `NodeAway`, `PodNotReady` | `kubectl describe` of the node or pod. A copy of Postgres or Kafka waits for its node |
| `NodeShortOf` | the node has too little memory, disk or processes left. `kubectl describe node` says for what |
| `ClockWrong` | the time server of the node (`timedatectl`, `chronyc tracking`) |
| `EtcdStopped` | bring back nodes until more than half of them run. If their disks are lost: [from a copy](#the-cluster-itself) |
| `EtcdMemberAway` | `journalctl -u rke2-server` on the node. Do not take another one away before it is back |
| `EtcdSlow`, `EtcdChangesLeader` | something else writes to that disk, or it is too slow. etcd wants an SSD of its own |
| `EtcdFull` | who writes so much into Kubernetes: `kubectl get events -A`, and what operators keep. Then `etcdctl defrag` |
| `EtcdCopyOld` | `kubectl get etcdsnapshotfiles`, and the log of `rke2-server` at the hours 0 and 12 |
| `ClusterApiFails` | the log of `kube-apiserver` in `kube-system`. Often etcd is slow |
| `ClusterCertificateEnds` | start `rke2-server` again on that node, one node after the other. It then makes new ones |
| `DnsAway`, `DnsAlone`, `DnsFails` | the pods `rke2-coredns` in `kube-system` |
| `NetworkFails` | the pod `rke2-canal` of that node |
| `DiskFull`, `DiskFills` | make room or a larger volume. Kubernetes ends pods on a node with less than 10 % left |
| `OutOfMemory`, `PodRestarts` | `kubectl logs --previous`. Then a higher limit, or look for the leak |
| `PostgresArchiveFails` | the storage outside and its key. Until then the log fills its disk, and Postgres stops when that is full |
| `PostgresConnections`, `PgBouncerWaits`, `PgBouncerBusy` | [connections to Postgres](#connections-to-postgres). PgBouncer uses one CPU, so more copies help |
| `PostgresReplicaBehind` | the disk and network of that node. If its log is gone, make the replica again |
| `PostgresTransactionIds` | a transaction that never ends, or a slot that nobody reads, stops vacuum. There are weeks left |
| `CopyOld` | the log of the last job, or the status of the archive (`kubectl describe objectstore`). A run by hand counts too |
| `RabbitTakesNothing` | more memory or disk for RabbitMQ, or empty the queue that is largest. Until then all who send wait |
| `RabbitDeadMessages` | the log of the program that reads the queue says why it failed. Repair it, then move the messages back or delete them |
| `RabbitNobodyReads`, `RabbitReaderBehind` | the program that reads the queue is away or too slow. If nobody needs it any more, delete the queue |
| `RabbitPeersAway` | the network between its servers, or one is away |
| `ClickHouseManyParts`, `ClickHouseRefusesWrites` | write seldom and many rows at once, or turn on `async_insert`. A finer partition than a day makes it worse |
| `ClickHouseWritesFail` | `system.query_log`, `type != 'QueryFinish'` |
| `ClickHouseReadOnly`, `ClickHouseReplicaBehind` | whether Keeper answers, then `system.replicas` |
| `KafkaCopiesMissing`, `KafkaReaderBehind` | a broker is away, or the worker is too slow or down |
| `LogsLost` | see whether Loki runs and has room. Else the dashboard "Logs" shows which program writes so much |
| `AlertmanagersApart` | the network between the nodes, port 9094 with TCP and UDP |
| `MeasuresOnlyHere` | as `LogsOnlyHere`. There is time for 30 days |
| `MeasuresNotPacked` | the log of `thanos-compact-0` says which block is wrong. Move it out of the bucket, then start the pod again |
| `LogsOnlyHere` | whether `cold` runs and has room, or the S3 outside answers and takes the login. There is time until the disks of Loki and Tempo are full |
| `TracesLost` | see whether Tempo and `traces` run, and have room and memory |
| `GatewayDown`, `GatewayFails` | the pods in `envoy-gateway-system`, then those of `podzone-edge`, which has no measures of its own |
| `CertificateEnds` | `kubectl describe certificate -n gateway`. cert-manager should have made a new one two weeks ago |

A service that was taken away on purpose stays in `ServiceDown` for up to 6 hours. Silence it at http://localhost:9093, in a cluster with
`kubectl port-forward -n monitoring svc/alertmanager 9093`.

### Promises

What buyers and sellers may count on, over 30 days. Prometheus keeps no more than that:

| Promise | Kept when |
|---|---|
| `pages` | 99.9 % of what a shop is asked for comes without an error (5xx) |
| `checkouts` | 99.9 % of carts, orders and payments come without an error |
| `quick checkouts` | 99 % of them within 2.5 seconds |
| `orders in a minute` | 99.9 % of paid orders are made within a minute after the payment |

So 1 of 1,000 may be broken. `PromiseBreaks` wakes somebody when the errors of 30 days would be used up in 2 days, and `PromiseSlips` writes when it takes 5. Few errors
in a quiet night say nothing. The dashboard "metap" shows how much is left. When little is left, repair before you build something new.

`RequestsFail` and `OrdersLate` stay, as they tell of a sudden trouble minutes earlier. Each environment and cell counts alone. A cluster that is
away serves nothing and so counts nothing: the check from outside sees that.

### From outside

Nothing in the cluster can say that the cluster is gone. Two things do, and both are off until somebody sets them up:

1. **A heartbeat.** Make a check at a service such as healthchecks.io that expects a request every minute and waits 5 more. Put its address into the
   secret `alertmanager` as `HEARTBEAT_URL`. Alertmanager asks it while it and Prometheus work, and the service tells you when that stops. It takes a request
   with any body.
2. **`deployments/outside`** on a small computer of another provider, with Docker. It asks for the page of a shop, for what that shop sells, and for an order that
   does not exist, which only podzone and its database can know. It has its own alerts and channels, and a heartbeat of its own.

```bash
cd deployments/outside
cp targets.example.yml targets.yml && cp alerts.example.env alerts.env      # fill in both, neither is for git
docker compose up -d
docker compose logs alertmanager | grep "alerts go to"
curl -s 'localhost:9095/api/v1/query?query=probe_success'                   # 1 for each address
```

Tried by stopping all of Docker dev, its Prometheus and Alertmanager too: the heartbeat of the cluster stopped at once, and "ShopAway" came from outside after 2 minutes
and 20 seconds. Not tried yet with a real cluster, a real service for heartbeats or real certificates.

### From a complaint to its statement

Search the dashboard "Logs" for the id of the order. That is also the id of its checkout, so the lines go from the first click of the buyer to the job that
placed the order. Each answer also has the header `X-Request-ID`, and a search for that finds one request.

Without Loki:

```bash
kubectl logs -l 'app in (checkout, podzone, podzone-orders, podzone-worker)' --tail=-1 --prefix | grep <id>
docker compose -f deployments/docker/metap.yml logs | grep <id>      # in Docker dev
```

| Field of a line | |
|---|---|
| `request_id`, `trace_id` | the request, also in the lines of a job that it asked for |
| `tenant_id`, `user_id` | the workspace, and who was signed in |
| `job`, `kind`, `about` | the row in `meta_queue_jobs`, what it does, and the id of the record that it is about |
| `order` | in `checkout` and in calls of it to podzone |

- "slow query" is a statement that took longer than `LOG_SLOW_QUERIES_MS`, 500. The log has no values of it, as they are data of customers.
- Clusters write JSON (`LOG_FORMAT=json`), and Docker dev writes text.
- `storefront` only writes lines for requests that failed (`LOG_REQUESTS=failed`), as it has thousands a second.
- `storefront`, `checkout` and `catalog` write the route and not the path. The path of a checkout has its key in it, and whoever has that sees the order.

## Kubernetes staging

`deployments/kubernetes` has our services once, in `base` and `programs`, and a folder for each environment:

| Folder | For |
|---|---|
| `staging` | one small cluster. This part describes it |
| `onprem`, `cloud` | several nodes, see [below](#several-nodes) |

| Path in `staging/` | Content |
|---|---|
| `config.yml` | addresses, domain, storage, mail. What all environments share is in `base/config.yml` |
| `gateway/` | [the way in](#the-gateway) from outside, applied by hand |
| `route.yml` | `podzone.tuannm.uk` and `*.podzone.tuannm.uk`, both to the edge, and `s3.tuannm.uk` to SeaweedFS |
| `persistent/` | Postgres with PgBouncer and a copy each night, SeaweedFS, Kafka, and a copy of the first two outside of the cluster |
| `cert.yml`, `devops/` | an issuer for certificates, and SonarQube |
| `../mockhub/` | plays the mailbox, Telegram, Slack and SMS, [see there](#mockhub-in-staging) |
| `../secrets.example.env` | every key of the secret `global-secrets` |
| `../offsite.example.env` | the storage outside of the cluster, secret `offsite-backup` |

`base/` has `setup.yml`, a job for databases, migrations, also of each workspace, and the blank products, and one file for
each service that is there once: `tenant-manager`, `catalog` (2) and `podzone-edge` (2). `programs/` has what serves workspaces: `podzone` (2),
`podzone-worker`, `storefront` (2) and `valkey`. With [several cells](#several-nodes), each has its own. Staging adds
`checkout` (2) and `podzone-orders` (2), which only places orders, from `components/checkout`, with a
[mock for payments](../09-pzep/PZEP-0053-checkout.md): everybody can order there without money. `onprem` and `cloud` have no payments yet, so their shops only show products. See what comes
out with `kubectl kustomize deployments/kubernetes/staging`.

`components/catalog-page` is the page for [blank products](../09-pzep/PZEP-0071-page-for-blank-products.md) at
`platform.<base domain>`. It is off everywhere: make its two secrets, which the file names, then take the `#` away in the
`kustomization.yml` of the environment.

```mermaid
flowchart LR
    B["Browser"] --> I["Gateway: Envoy"] --> E["podzone-edge: Caddy with web/ and editor/"]
    E --> SF["storefront"] --> P["podzone"]
    E --> CA["catalog"] --> S3[("storage")]
    SF --> V[("Valkey")]
    P --> K[("Kafka")]
    K <--> SF
    K --> W
    E --> C["checkout, only staging"] -->|"gRPC, port 4003"| P
    C --> V
    E --> P
    E --> T["tenant-manager"]
    P --> PB["PgBouncer (2)"] --> PG["Postgres: one database for each workspace"]
    T --> PG
    W["podzone-worker"] --> PB
    O["podzone-orders, only staging"] --> PB
    P --> S3["SeaweedFS"]
    W --> S3
    B -->|"signed links"| S3
```

The edge, `deployments/edge/Caddyfile`, serves the pages and sends the rest to the services by path. Limits, sign-in
and permissions are in the services.

### The gateway

[Gateway API](../09-pzep/PZEP-0075-monitoring-and-gateway.md#gateway-api) with Envoy Gateway. The folder `gateway/` of an environment has the
address, certificates and who may add routes. It goes into a namespace of its own, `gateway`, and is no part of `make k8s`. Its `route.yml` has the names of
podzone, limits and time-outs, and `make k8s` applies it.

```bash
kubectl apply --server-side -f https://github.com/envoyproxy/gateway/releases/download/v1.10.1/install.yaml
kubectl wait -n envoy-gateway-system --timeout=5m --for=condition=Available deployment/envoy-gateway
kubectl apply -k deployments/kubernetes/staging/gateway
kubectl get gateway -n gateway     # its address, for DNS
```

| Limit | Where | Value |
|---|---|---|
| Requests of one address | `route.yml`, not in staging | 500 in a second and 3,000 in a minute, for each copy of Envoy. More get 429 |
| Size of a body | `deployments/edge/Caddyfile` | 8 MB. Uploads to the storage are signed for one size |
| An answer or body that stands still | `route.yml` | 60 seconds |

**https in staging.** `onprem` and `cloud` always have it. Staging starts without: everybody on the way can read passwords then, and browsers offer no passkeys.

1. Install cert-manager with a `ClusterIssuer` named `letsencrypt` that proves the domain by DNS, or make the secret `podzone-tls` in the namespace `gateway` by hand.
   `gateway/tls/certificate.yml` says how. The certificate is for `podzone.tuannm.uk`, `*.podzone.tuannm.uk` and `s3.tuannm.uk`.
2. Turn on `components: [tls]` in `staging/gateway/kustomization.yml`, and apply the folder. All of podzone goes from http to https now, and nothing answers there until the next step.
3. In `staging/kustomization.yml` put `tls` in place of `http`, then `make k8s`. Who was signed in without TLS signs in again.

A new certificate in the secret is in use at once, without a start.

**From ingress-nginx to it, without a break:**

1. Install Envoy Gateway and the folder `gateway/`. The gateway has an address of its own, and nginx goes on.
2. Allow both for some time: put the namespace `ingress-nginx` back beside that of the gateway in `production/network.yml` and `stores/network.yml`.
3. `make k8s`. It does not remove the old `Ingress`.
4. Ask the new address: `curl --resolve podzone.example.com:443:<address> https://podzone.example.com/`.
5. Change DNS, and wait for a day.
6. `kubectl delete ingress podzone-edge s3-ingress`, in staging also `sonarqube-ingress` in `devops`. On several nodes also the certificate and the secret `podzone-tls` in the
   namespace `podzone`. Remove ingress-nginx, and undo step 2.

Tried in k3s in Docker with the files of `onprem`, a certificate of our own and stand-ins for the services: names, redirect, limits, network policies, an upload
of 150 MB with a signed link, and a new version of Envoy under load, where none of 944 requests failed.

### Logins of Postgres

| Secret | Login | Used by |
|---|---|---|
| `postgres-credentials` | an administrator | the first step of `podzone-setup`, and the copies in staging. `onprem` has none |
| `postgres-owner` | `podzone_owner`: makes databases and tables | `tenant-manager`, `podzone-setup`, moving a workspace |
| `postgres-app` | `podzone_app`: reads and writes rows | podzone, its workers, PgBouncer |

`podzone-setup` makes the last two on the server, with the passwords of the secrets. To change a password, change the secret,
run `make k8s`, and restart PgBouncer and the services. [PZEP-0059](../09-pzep/PZEP-0059-logins-of-postgres.md) says why there are two.

Each has letters and digits only, as it becomes a part of addresses. Keep the names, as PgBouncer and CloudNativePG have them
in their settings:

```bash
for name in owner app; do
  P=$(openssl rand -hex 24)
  kubectl create secret generic postgres-$name --type=kubernetes.io/basic-auth \
    --from-literal=username=podzone_$name --from-literal=password=$P \
    --from-literal=POSTGRES_USER=podzone_$name --from-literal=POSTGRES_PASSWORD=$P
done
```

### Connections to Postgres

podzone and its worker reach the databases of workspaces through PgBouncer. It lends a connection for one transaction, so
more copies of podzone do not need more connections. Straight to Postgres go `tenant-manager`, the job `podzone-setup` and
the copies, as a migration holds a lock for longer than a transaction.

**The databases `podzone` and `tenant_manager` are reached past PgBouncer too**, so there each copy of a program counts:
`pool_max_conns` in its address, times the copies in `production/scaling.yml`. That is 190 at most, with 150 from PgBouncer, and 4 more with the page for blank products.
`max_connections` of the cluster is 360. Count again before you raise the number of copies, see
[PZEP-0062](../09-pzep/PZEP-0062-jobs-at-a-time-for-all-workspaces.md#connections-past-pgbouncer).

| Setting in `pgbouncer/pgbouncer.yml` | Value | Meaning |
|---|---|---|
| `default_pool_size` | 1, so 2 with two copies | the connections of one workspace |
| `reserve_pool_size` | 1, so 2 with two copies | those that it gets on top when a request waits longer than a second |
| `max_user_connections` | 75, so 150 with two copies | the most of all workspaces together |

- **Memory of Postgres:** 150 MB, and 7 MB for each connection, also for those that do not come from PgBouncer. The limit of
  2 GB fits 150 from PgBouncer and about 50 others. Raise the memory before `max_user_connections`.
- **About 75 workspaces can be busy in the same second.** With more, they take connections from each other. A new connection
  costs Postgres 15 ms, as it knows no table yet, and a request with a warm one less than 1 ms. A test with 50 busy workspaces
  and 40 connections had an eighth of the speed. How many workspaces there are does not matter for this.
- **Visits of shops do not count here** while Kafka works: the storefront hears of each change and keeps a page for 5 minutes.
  `storefront_hears_changes` is 0 when it does not, and then each page asks podzone again after 10 seconds.
- **More copies of PgBouncer** need lower limits in each, as each copy counts alone.
- After a change of the settings: `kubectl apply`, then `kubectl rollout restart deployment pgbouncer`. When a copy stops
  under load, requests that run in that moment get 503. In a test these were 34 of 2,008.
- What it does now: `kubectl exec deploy/pgbouncer -- sh -c 'PGPASSWORD=$DB_PASSWORD psql -h 127.0.0.1 -p 6432 -U $DB_USER pgbouncer -c "show pools"'`.
  A number in `cl_waiting` that stays means that the limits are too low.

An environment that ran before the checkout needs `CHECKOUT_TOKEN` in `global-secrets` first, or the new pods of podzone do
not start and the old ones go on:

```bash
kubectl patch secret global-secrets -p "{\"stringData\":{\"CHECKOUT_TOKEN\":\"$(openssl rand -hex 32)\"}}"
```

The secrets `postgres-owner` and `postgres-app` come first too, see [Logins of Postgres](#logins-of-postgres). Its databases
change their owner by themselves.

First time: make those two secrets, and apply [mockhub](#mockhub-in-staging), as a sign-up needs a mail. Or set `SMTP_*` in `config.yml` for a real mail server. Then:

```bash
kubectl create secret generic global-secrets --from-env-file=<your copy of secrets.example.env>
# Only once: it has the first password of Postgres, and would put it back.
kubectl apply -f deployments/kubernetes/staging/persistent/postgres/credentials.yml
kubectl apply -k deployments/kubernetes/staging/persistent
# The keys that sign the sessions.
docker build -t podzone-metap -f deployments/docker/metap/Dockerfile .
for name in podzone tenant-manager; do
  mkdir -p tmp/keys/$name
  docker run --rm --user $(id -u) -v $PWD/tmp/keys/$name:/keys --entrypoint dev-tools podzone-metap gen-jwks-key /keys 1
  kubectl create secret generic $name-keys --from-file=tmp/keys/$name
done
make k8s ENV=staging
```

Then remove `tmp/keys`. For a new version run only the last line. It ends with an error when a new program does not start.

To check it: `scripts/dev/check_metap_path.py` takes the mails from mockhub, signs up, makes a store and a product, orders and pays through
the gateway. Its head says how.

`make k8s` migrates two times. Somebody can sign up while the first time runs, and the old `tenant-manager` makes that workspace
with the old tables. So it is replaced next, with `sleeper`, then everything is migrated again, and only then the other programs are replaced.
Nobody can sign up for some seconds. All else goes on. When you deploy without `make k8s`, keep this order. A workspace that was
left behind answers with 500, and running the job `podzone-setup` again repairs it.

Tried in Docker, from the version of #67 to that of #79, with the old and the new programs next to each other for 10 seconds: 883
requests of buyers and of a signed-in person, and none failed. All 284 written records and all 24 paid orders were there after
it, and people stayed signed in. Workspaces that were made in each step of it work. One of 13 sign-ups got a 502.

### SMS of the products

metap can send SMS since [step 6](../09-pzep/PZEP-0076-watching-everything-on-rke2.md#steps). podzone sends one: the tracking
number to the buyer, for stores that [turn it on](../09-pzep/PZEP-0077-sms-when-shipped.md). A store cannot where SMS is off. In dev and staging they go to mockhub. `onprem` and `cloud` have no settings, and then it is off.

| Setting | Meaning |
|---|---|
| `SMS_URL`, `SMS_PAYLOAD` | the address of the provider and what it wants, with TO and TEXT: `{"to": "TO", "body": "TEXT"}`, or a form as Twilio wants, `To=TO&From=Shop&Body=TEXT` |
| `SMS_COUNTRIES` | beginnings of numbers that may get one, such as `+84`. Needed: the usual fraud lets a page send to expensive numbers far away |
| `SMS_PER_NUMBER`, `SMS_PER_TENANT`, `SMS_PER_DAY` | 5 for a number in an hour, 100 for a workspace and 1,000 for a service in 24 hours |
| `SMS_TOKEN`, or `SMS_USER` with `SMS_PASSWORD` | the login, from a secret |

A message with a `Key` is sent once in 24 hours, so a job may run again. The table `meta_sms` in the database of the service has the numbers of
the last 24 hours, and older ones go with the next message.

### Kafka

podzone makes the topics when it starts. How far the reader of views is behind, in the column `LAG`:

```bash
kubectl exec kafka-0 -- /opt/kafka/bin/kafka-consumer-groups.sh --bootstrap-server localhost:9092 --describe --all-groups
```

Messages in `podzone-shop.views.retry` that stay mean that the database of a workspace is away. The worker says which one in
its log. To run without Kafka, remove `KAFKA_BROKERS` from `config.yml` and set `OUTBOX_EVENTS_UNUSED: 'true'` there.

### Several nodes

`onprem` and `cloud` are for at least three nodes, in the namespace `podzone`. [PZEP-0052](../09-pzep/PZEP-0052-kubernetes-for-several-nodes.md)
says why they are as they are. `onprem` was [rehearsed](#rehearsed-with-three-nodes) with three nodes in Docker. `cloud` and a second cell have not run on a cluster yet.

The cluster needs:

| Operator | For | `onprem` | `cloud` |
|---|---|---|---|
| Envoy Gateway v1.10, which brings Gateway API | the [gateway](#the-gateway) | yes | yes |
| cert-manager with an issuer `letsencrypt` for DNS | TLS | yes | yes |
| AWS Load Balancer Controller | the address of the gateway, and that of each caller | no, MetalLB or the like | yes |
| metrics server, KEDA in the namespace `keda` | more copies under load | yes | yes |
| Strimzi, which must watch the namespace `podzone` | Kafka | yes | yes |
| CloudNativePG in `cnpg-system`, with its Barman Cloud plugin | Postgres and its archive | yes | no, the Postgres of the cloud |

Each of these works with one copy, and **each then stops the cluster from helping itself when its node goes away.** So run two copies on different nodes of
Envoy Gateway, CloudNativePG, its Barman plugin, and the DNS of the cluster. Look with `kubectl get pods -A -o wide`: k3s starts one CoreDNS only, and RKE2 two
as soon as there are two nodes. On RKE2 leave it out of the lines below, which would work against its own.
Without the plugin no standby takes over, and without DNS nothing finds anything.

```bash
for x in "envoy-gateway-system envoy-gateway" "cnpg-system cnpg-controller-manager" "cnpg-system barman-cloud" "kube-system coredns"; do
  set -- $x
  labels=$(kubectl get deployment -n "$1" "$2" -o jsonpath='{.spec.selector.matchLabels}')
  kubectl patch deployment -n "$1" "$2" --type merge -p '{"spec":{"replicas":2,"template":{"spec":{"affinity":{"podAntiAffinity":{
    "requiredDuringSchedulingIgnoredDuringExecution":[{"topologyKey":"kubernetes.io/hostname","labelSelector":{"matchLabels":'"$labels"'}}]}}}}}}'
done
```

A node needs room for the programs of another one. With 4 CPUs each, three nodes were full at 90 % of what the programs ask for, and pods found no place.

1. Replace every `example.com` and `CHANGE-ME` in the folder. The archive of Postgres must go outside of the cluster.
2. Make the secrets, below. In `cloud` also `postgres-ca`, whose `ca.crt` is the certificate of the cloud, and
   `postgres-credentials` with `POSTGRES_USER` and `POSTGRES_PASSWORD` of its administrator, but no `postgres-archive`.
3. `kubectl apply -k deployments/kubernetes/onprem/stores`, and wait until Postgres and Kafka are ready.
4. [The gateway](#the-gateway).
5. `make k8s ENV=onprem BASE_DOMAIN=<your domain>`.

```bash
kubectl create namespace podzone
kubectl config set-context --current --namespace podzone
# postgres-owner and postgres-app: "Logins of Postgres" above. Then P is the password of the app.
P=$(kubectl get secret postgres-app -o jsonpath='{.data.password}' | base64 -d)
# KEDA counts the jobs that wait. In a cloud the host is that of its Postgres.
kubectl create secret generic podzone-queue \
  --from-literal=connection="postgres://podzone_app:$P@pg-rw.podzone.svc:5432/podzone?sslmode=require"
kubectl create secret generic postgres-archive --from-literal=ACCESS_KEY_ID=... --from-literal=SECRET_ACCESS_KEY=...
```

`global-secrets`, `podzone-keys` and `tenant-manager-keys` are as in staging.

**Postgres** (`onprem`) keeps each change on two nodes before it answers, and sends its log to the archive. Going back to a
moment of the last two weeks makes a new cluster next to the old one, see
[Recovery](https://cloudnative-pg.io/documentation/current/recovery/). For one workspace, take its database from there with
`pg_dump` and restore it as below. Try this once before you need it.

**A second cell.** `onprem/cells/b` is a whole cell: `stores` has its Postgres and PgBouncer, `programs` its podzone,
worker, storefront, Valkey and scaling. `switchyard` then sends each request to the cell of its workspace.

1. Set the archive in `onprem/cells/b/stores/kustomization.yml`, and use the line `../cells/b/stores` in
   `onprem/stores/kustomization.yml`. Apply `onprem/stores`, and wait until `pg-b` is ready.
2. Make the secret `podzone-queue-b`, as `podzone-queue` above but with the host `pg-b-rw.podzone.svc`. KEDA counts the jobs of
   the cell with it.
3. Use the lines `../components/switchyard` and `cells/b` in `onprem/kustomization.yml`, and `TENANT_CELLS` and
   `TENANT_NEW_CELLS` in `onprem/config.yml`. Run `make k8s ENV=onprem`. New workspaces then go to the cell that has fewer. For a
   cell of one customer, leave it out of `TENANT_NEW_CELLS`.
4. To move a workspace, set its id in `postgres/move-workspace.yml` (`cloud/move-workspace.yml` in a cloud) and `kubectl create -f` it. Its waiting jobs go along.

A third cell is a copy of the folder with another letter. Then do the same steps for it, and in step 3 name both cells:

```bash
cd deployments/kubernetes/onprem/cells &&     # or cloud/cells
  cp -r b c && find c -type f | xargs sed -i -E \
  's/-b\b/-c/g; s/_B\b/_C/g; s/\bb\.shop/c.shop/g; s/(cell|CELL): b\b/\1: c/; s/"b"/"c"/'
```

To move a workspace there, that file needs the addresses and the certificate of `c` too.

- **Connections:** the programs of a new cell use their own Postgres. They read the list of workspaces through the PgBouncer of
  the first cell, so it needs no more connections for them.
- **Without `switchyard` nobody gets in**, so it has at least 3 copies. When the list of workspaces is away, it goes on for an hour with
  what it knows.

**Selling in cells.** Payments are a mock, so shops do not sell in `onprem` and `cloud` by default. To turn it on, make the entry
`CHECKOUT_TOKEN` in `global-secrets`, then use the line `components/cell-checkout` in `programs/kustomization.yml` of **every** cell, and
`../components/switchyard-checkout` in the `kustomization.yml` of the environment. A cell without the first one answers 503 when a buyer
pays.

In `cloud`, the steps are the same with `cloud` in place of `onprem`, but the Postgres of the cell is another server that you
make in the cloud:

- Write its address in place of `CHANGE-ME-b.rds.amazonaws.com` in `cloud/cells/b` and `cloud/move-workspace.yml`. It needs
  `max_connections` 360, and no archive of ours. Use the line `../cells/b/stores` in `cloud/stores/kustomization.yml` for the
  PgBouncer of the cell.
- Make the secret `postgres-credentials-b` with its administrator. Only the job `podzone-cell-setup-b` uses it, to make our logins
  there. The certificate `postgres-ca` is that of the first server, as a cloud has one for all of a region. For a server in another
  region, put both certificates into its `ca.crt`.

#### Rehearsed with three nodes

On 2026-12-26, with `onprem` in k3s in Docker: three nodes that all run etcd, the real operators, selling turned on, an archive outside of the cluster and an own certificate.
The CPU that `podzone` and `storefront` ask for was cut to 200m. All checks of `make dev-check` passed. "Off" is a node that loses its power while buyers order:

| Tried | Pages of shops | Nobody could order for | Paid orders that were made |
|---|---|---|---|
| Another Postgres becomes the primary, as planned | no error | 9 s | 15 of 15 |
| Node of the primary off, as the files were | errors until the end, after 3.5 minutes | 143 s | 12 of 12 |
| The same after the repairs, with Valkey, the worker and both copies of `podzone-orders` on that node too | 7 s | 81 s | 30 of 30 |
| Node of the primary, the storage and the Barman plugin off, with one copy of the plugin and of DNS | most failed | until the node was back | 5 of 5 |
| The same with two copies of both | no error | 81 s | 31 of 31 |
| The storage away, and all copies of podzone started anew | no error | 0 s | 5 of 5 |
| Postgres from the archive, as a new cluster | | | all 101 orders were the same, after 43 s |

A node that came back was part of all again within half a minute. Pictures of shops that no cache has are missing while the node of the storage is off.

Of the 81 seconds, Kubernetes needs 50 until it calls a silent node away, and Postgres 20 to change. `node-monitor-grace-period` of the controller manager makes the first
shorter, but a node with a slow network is then away more often. Not tried.

It found these, which are repaired:

- **Nobody could set it up:** the job for the databases gave up when its network policy was half a second late, CloudNativePG 1.31 lets our logins into no database that it
  makes, Kafka's exporter had no place on three nodes, and the policy of the storage had forgotten `catalog`.
- **Everybody waited for a dead machine:** connections to it stay open for minutes. Postgres, PgBouncer and `switchyard` now leave them after 10 seconds, and the gateway and
  the edge try another pod.
- **No order without the storage:** a copy of podzone that started while the storage was away ended at once.
- Single programs started on another node after 5 minutes. Now it is half a minute.

A new Postgres cluster has no copy to go back to until the first nightly one. Make one by hand (`kind: Backup`) after making or restoring a cluster. A restored one with another name also needs a
network policy like that of `pg`, or its operator does not reach it.

Not rehearsed: `cloud`, a second cell, moving a workspace between cells, more copies under load, real machines and networks, and a network that splits.

### When a part is away

| Away | What happens |
|---|---|
| The database of `tenant-manager`, so the list of workspaces | Workspaces that a pod knew go on for 15 minutes (`TENANT_REGISTRY_STALE_SECONDS`). One that was suspended in this time stays open as long. A pod that just started knows none, and a workspace that nobody used in the last 15 minutes is forgotten: both answer with errors. Nobody can sign up |
| `tenant-manager` itself | Nobody can sign up. All else goes on |
| A Postgres with workspaces, when there are several | Only its own workspaces, with 503. Their jobs and views come later. If it hangs and does not refuse, their requests wait for up to 15 seconds first |
| podzone, or the database of a workspace | Buyers see shops as they were, for up to a day, if somebody opened that page in the last day. All else fails |
| Valkey | Each copy of the storefront asks podzone itself, and each copy of `checkout` counts its limits alone |
| `checkout` | Nobody orders. All else goes on |
| A node, with several of them | [Measured](#rehearsed-with-three-nodes). With the primary of Postgres nobody orders for about 80 seconds, and shops stay open |
| Kafka | Nobody notices. Changes of shops show within a minute, and views count later. Each copy of the storefront keeps 20,000 of them. After more than a week, metap cleans no event that nobody took, so the outboxes grow |
| The storage | No uploads and new images, and pictures of shops that nobody keeps are missing. Jobs for images wait, for up to a day |
| The worker | No images, paid orders of buyers wait, and views count later, for up to a week |
| A pod that stops | `/ready` says no at once, and it still answers for 5 seconds (`SHUTDOWN_DELAY_SECONDS`), so that nobody sends it requests any more when it goes. `/health` stays ok, or Kubernetes would restart it |
| A pod that crashes | Its last changes may miss in the history, and their images wait. Another pod that uses the workspace finds them within a minute (`OUTBOX_IDLE_POLL_SECONDS`), and else the worker within 5 minutes |

`make break` tries most of these on the running dev, in about 9 minutes. 10 buyers order in each second, with 100 visits, and try
again as people do, while it kills one part after the other or lets it hang. It fails when a confirmed payment has no order or two, when
an order has no history, when a buyer gave up, or when something does not go on by itself. The dev has one copy of each part, so
buyers see errors there that several copies hide. `make break BREAK="postgres kafka-hangs"` tries only these.
`make break ALERTS=1`, next to `make watch`, keeps each part away until its [alert](#alerts) fires. That takes 40 minutes.

**A program takes 500 requests at once** (podzone: `REQUESTS_AT_ONCE`; `switchyard`: 1,000 for each service of each cell, so that one cell takes no place of another), and one more gets a 503 with
`too_busy`. While a database hangs, each request waits for seconds and takes about 60 KB. Without the limit `checkout` had no memory left after a
minute, and the edge died with it.

`/ready` asks no database. If it did, one database that is down would take away all pods at once.

### Copies of the databases

In staging, `persistent/postgres/backup.yml` dumps every database at 19:17 UTC and keeps the last 14 copies. They hold the data of all
workspaces, so guard them like the databases. Make one now, and look at what it says:

```bash
kubectl create job --from=cronjob/postgres-backup postgres-backup-now
kubectl logs -f job/postgres-backup-now
```

A workspace is on the server that `cell` in its row of `tm.tm_tenants` names, and `moved_…` is what a move left behind.
To restore one database, start a pod with `postgres:15` that has the claim `postgres-backup` at `/backup` and the
variables of the job. This replaces the database with the copy, and everything after the copy is lost. The other
workspaces go on, and the services connect again by themselves:

```bash
dropdb --force <database> && pg_restore --create --exit-on-error -d postgres /backup/<copy>/<database>.dump
```

`podzone` and `tenant_manager` are the databases of the services, and each `tenant_...` is a workspace. On an empty server
run `globals.sql` first.

### Old history

The history of records stays in the database of its workspace for 12 full months (`AUDIT_KEEP_MONTHS`, 0 keeps all). Older months are
in the storage, under `audit/` of the workspace. The page of a record says when some of its history may be there.

```bash
H="kubectl exec -n $NAMESPACE deploy/podzone-worker -- podzone history"
$H restore <workspace> 2025-01   # the month is back for 30 days, for everybody who may see the record
$H check <workspace>             # reads all files, and says whether somebody changed one
```

If the history of a workspace is broken, its months stay in the database, and the job `history.archive` fails with the reason. Do not
delete files under `audit/`: nothing else has these months, except the copies of the databases of that time.

### Workspaces that sleep

The program `sleeper` puts the database of a workspace that nobody used for 30 days into the storage, and brings it back with the first
request ([PZEP-0069](../09-pzep/PZEP-0069-many-cells.md)).

| Setting | |
|---|---|
| `TENANT_SLEEP_AFTER_DAYS` | 30 in every environment. 0: none goes to sleep, and those that sleep still wake |
| `TENANT_SLEEP_MAX_MB` | 200. A larger one stays, as somebody would wait too long |

- `tenant-manager wake-tenant <id>` wakes one by hand. `sleep` in `tm.tm_tenants` says which ones sleep.
- **A sleeping workspace is only in the storage**, under `sleep/` in its files. The dumps of Postgres do not have it, so the copy of the
  bucket matters.
- `sleeper` has the tools of one version of Postgres, those of its server: `POSTGRES` in the `Makefile`. With others it puts none to
  sleep and says so.

### Limits of a workspace

```bash
T="kubectl exec -n $NAMESPACE deploy/tenant-manager -- tenant-manager limit-tenant"
$T <id>                                      # shows them
$T <id> stores=100 productsPerStore=10000 pictureGB=50 requestsPerSecond=200
$T <id> stores=                              # the number of everybody again
```

It counts after 30 seconds. 0 is no limit. A wrong name is no error, so copy these. `TENANT_REQUESTS_PER_SECOND` is for each
process, so three pods allow three times as much. The other numbers of everybody are in `internal/podzone/limits`.

### A workspace that was deleted by mistake

- **In the first 30 days** the link in the mail to its admins opens it. Without the mail, run the action `cancelDeletion` on
  its row in `tenant-manager`, as a platform admin.
- **In the 7 days after that** (`TENANT_DROP_AFTER_SECONDS`) its data is still there. In the database `tenant_manager`:

```sql
UPDATE tm.tm_tenants SET state = 'active', deleted = false, "deletionRequestedAt" = NULL,
  "deletionEffectiveAt" = NULL, updated_at = now(), version = version + 1 WHERE id = '<id>';
```

  It fails when somebody took the name or the address meanwhile. Change them first.
- **Later** only the copies have it. Set the row as above first, or the next sweep removes everything again. Then restore the
  database (`dropdb --if-exists --force`) and its folder in `pictures/`. Not tried.

### A copy outside of the cluster

Those copies are on the disk of the cluster, and pictures that people uploaded cannot be made again.
`persistent/offsite.yml` takes both to another storage at 20:17 UTC: any that speaks S3, such as Cloudflare R2, AWS S3 or
Wasabi. Without it, a broken disk loses everything.

1. Make a private bucket at a provider, and a key that only opens this bucket.
2. Fill in a copy of `offsite.example.env` outside of the repository. Then:

```bash
kubectl create secret generic offsite-backup --from-env-file=<your copy of offsite.example.env>
kubectl apply -f deployments/kubernetes/staging/persistent/offsite.yml
kubectl create job --from=cronjob/offsite-backup offsite-backup-now
kubectl logs -f job/offsite-backup-now      # ends with "done"
```

The bucket has `postgres/` and `pictures/` as they are in the cluster. What is gone in the cluster moves to
`removed/<day>/` and stays there for 30 days. A run that fails removes nothing.

To restore, start a pod with `rclone/rclone:1.71`, the variables of the job and the volume `postgres-backup` at `/backup`,
writable. Then restore a database as above:

```bash
rclone copy there:$OFFSITE_BUCKET/postgres /backup
rclone copy there:$OFFSITE_BUCKET/pictures here:$S3_BUCKET
```

Keep copies of `global-secrets` and of the two secrets with keys (`podzone-keys`, `tenant-manager-keys`) in a password
manager. They are in no copy, and `SECRETS_ENCRYPTION_KEYS` cannot be made again.

**Status on 2026-12-26: not applied to the cluster of the owner, but rehearsed from nothing to the end in k3s in Docker,** with one node, all of this part, `make k8s`
and images from a registry:

| Tried | What came out |
|---|---|
| First deployment, then sign-up, designs, a shop, an order and a payment through the gateway | all checks passed |
| A new version under load, with an order every 4 seconds | none of 18,800 requests failed, and all 38 orders were made |
| One workspace from a copy, while buyers came | 2 seconds. Members of that workspace got 7 times 503, and what came after the copy was gone |
| An empty server from a copy | all databases and logins. "role postgres already exists" is no problem |
| The node killed and started again | all answered after 28 seconds |
| Port 4000 with the network policies of `production` | only the namespace `monitoring` reaches it |

It found three mistakes, which are repaired: `tenant-manager` did not start without TLS, `make k8s` left the old `sleeper` running, and `podzone-edge` closed connections
that the gateway still used.

**On the same day a second time, with https, `monitoring/` and buyers all the time.** The certificate was one of our own, and Slack was a program that wrote down what came. The alerts
had their real waiting times:

| Tried | What came out |
|---|---|
| The same check, and `make e2e`, by https | all passed, with a passkey that was added and used to sign in |
| http | goes to https, also for the storage |
| A new certificate in the secret | in use after a second, without a start |
| `storefront` away | `ServiceDown` after 116 seconds |
| `podzone-orders` away as well | in the message after 117 seconds. `podzone-worker` makes the orders meanwhile, so none is late |
| `podzone-orders` and `podzone-worker` away | `OrdersLate` after 147 seconds |
| Postgres away | `DependencyDown` after 97 seconds |
| The gateway away | `GatewayDown` after 122 seconds |
| Kafka away | `DependencyDown` after 81 seconds. Orders go on |
| Prometheus away | the heartbeat to the outside stops 2 minutes later |
| One order in Grafana | its lines in the logs of `checkout`, `podzone` and `podzone-orders`, and a trace through all three when it was slow |
| All paid orders after it | 598 of 598 were made. Nobody could order without the gateway or Postgres, and no paid one was lost |

It found four things, which are repaired: a second program that failed was told after 4 minutes, as it waited for the message about the first. `GatewayFails` called
somebody right after a program was back. `sleeper` ended without its database, and started later and later. And staging had no way to turn https on.

Not rehearsed: certificates from Let's Encrypt, the copy outside of the cluster, real Telegram, Slack, mail and SMS, and `cloud`.

- It needs DNS for every name under `podzone.tuannm.uk`. `/etc/hosts` cannot do that.
- PgBouncer ran with the settings, the user and the stop command of `pgbouncer.yml` in Docker, with two copies and three of
  podzone. The spreading over nodes was not tried.
- A workspace without data takes 19 MB of disk, so the 20 GB of Postgres are for some hundred workspaces.
- Change the password of the administrator, in Postgres and in `postgres-credentials`, before anybody outside can reach the
  cluster.

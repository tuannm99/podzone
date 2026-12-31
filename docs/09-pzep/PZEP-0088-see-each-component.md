# PZEP-0088: See each component

## Status

Implemented, 2026-12-31, in `watch`, `tenant-manager` and podzone. Not tried in a real cluster, see Verification.

## Requirement source

- The owner, 2026-12-31: Grafana does not show enough of each component. For each technology its own state is wanted: the cluster, merges, Keeper, inserts, replication and
  room of ClickHouse, and the same for Kafka, Postgres, Redis, SeaweedFS and the proxies. Known dashboards should be used again, and little made here.

## Problem

Valkey, Kafka, the storage and the gateway had two or three panels each. Nothing showed all at a glance. `podzone-edge` and `sleeper` had no measures at all, so nobody saw how
buyers are served or whether a workspace that sleeps can wake up. In Docker dev half of the panels were empty.

## Decision

1. **Taken from others:** the dashboard of each technology, from who makes it: CloudNativePG, Strimzi, SeaweedFS, RabbitMQ, Envoy Gateway, redis_exporter, Grafana Labs, 14192 for ClickHouse, Node Exporter
   Full. `watch` has a script with the commit of each. Panels are not changed.
2. **Made by us**, as nobody else can: All at a glance, One program, The watching itself, and in podzone Shops and orders with the workspaces that sleep.
3. **New measures:** Caddy and `sleeper`, and in Docker dev the computer and its containers.
4. **Postgres tells of its 50 busiest databases** and not of all, as each workspace has one. A sum over all would jump when a workspace is deleted.
5. The brokers of Kafka export what the dashboards of Strimzi ask for.

## Not taken

- **ClickHouse/clickhouse-mixin**, the newest one for ClickHouse: it has no licence, so it may not be copied.
- **The operators' own queries of CloudNativePG:** a row for each database, login and program.

## Contracts

- `watch: caddy` on `podzone-edge`, port 2019 `metrics`. Port 4000 on `sleeper`. Only the monitoring reaches both.
- Alerts `WorkspaceDoesNotWake` (critical) and `SleeperStands` (warning).

## Verification

- `make check` in `watch`, `make alerts-check` here. The check fails when a dashboard asks for a measure that is not kept.
- Each dashboard opened in Grafana with real servers behind it: the Docker stack of podzone, and ClickHouse 25.8 with two copies and Keeper, RabbitMQ 4, Kafka 4.3 of Strimzi and Envoy 1.35.
- Stopped `accounts`, Valkey, Kafka, PgBouncer, Postgres and the storage: the tile of each turned 0.
- Not tried: a cluster with the operators of CloudNativePG and Strimzi.

# ADR-0009: Mockups are a service of their own, and files live in S3-compatible storage

## Status
Accepted

## Date
2026-12-22

## Related Commit

## Context
Podzone makes mockup images and print files itself
([PZEP-0026](../09-pzep/PZEP-0026-mockup-platform.md)). This needs image processing
that takes seconds and up to 1 GB of memory, and a place for large files. Podzone had
neither.

## Decision
1. `internal/mockup` is a service with its own Postgres database. Its worker is a
   separate process. Backoffice asks it over gRPC and stores only revision ids.
2. Files live in object storage with an S3 API, and never in Postgres. Browsers upload
   and download with signed URLs that expire.
3. Docker dev uses SeaweedFS. The storage of production is chosen when there is a
   production environment.
4. Jobs are rows in the mockup database, claimed with `FOR UPDATE SKIP LOCKED`.

## Alternatives Considered

### Option A: a module inside Backoffice
Pros:
- One service less to run.

Cons:
- Rendering competes with requests, and moving the data out of every tenant schema
  later is expensive.

### Option B: files on a disk or in Postgres
Pros:
- No storage server.

Cons:
- A disk ties the service to one machine. Postgres backups would grow with every
  image, and every download would pass through our services.

### Option C: jobs in Kafka
Pros:
- Already in use for events.

Cons:
- Taking turns between workspaces, retries by hand and showing progress need a table
  anyway.

## Consequences
- Development needs one more database and one more container.
- The storage must be reachable from the browser at the address in
  `mockup.storage.public_endpoint`, because the signature covers the host.
- Backups must cover the bucket together with the mockup database.

## Rule Of Thumb
Large files go to object storage behind the service that owns them. Other services keep
ids, not URLs or copies.

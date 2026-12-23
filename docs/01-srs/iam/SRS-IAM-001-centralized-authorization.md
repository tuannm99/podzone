# SRS-IAM-001 Centralized Authorization

Parent: [Podzone SRS](../podzone-srs.md) · [Traceability Matrix](../traceability-matrix.md)

The system shall authorize every request in the service. Frontend permission checks shall not be treated as security
boundaries.

## Workspace members

- Only an admin of a workspace shall add people, change their role or remove them.
- A person shall hold a role in the whole workspace or in single stores, see
  [roles](../../03-architecture-detail-design/services/podzone/README.md#roles).
- A person shall see exactly the stores that they have a role in, and the records of these stores.
- Removing a person shall end their access on the next request.

Linked docs:

- [PZEP-0031](../../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md)

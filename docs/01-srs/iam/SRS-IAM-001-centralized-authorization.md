# SRS-IAM-001 Centralized Authorization

Parent: [Podzone SRS](../podzone-srs.md) · [Traceability Matrix](../traceability-matrix.md)

The system shall enforce authorization at backend service boundaries using IAM
decisions. Frontend permission checks shall not be treated as security
boundaries.

## Workspace members

- Only a workspace owner shall add people, change their role or remove them.
- A member shall have one of the roles owner, admin, editor or viewer.
- A workspace shall keep at least one active owner, and its creator shall not be
  removed or lose the owner role.
- Removal shall end access on the next request and delete what was granted to the
  person in that workspace.
- A member shall see in Backoffice exactly the stores that IAM lets them read.

Linked docs:

- `../../00-project-vision/13-iam-permission-authoring.md`
- `../../03-architecture-detail-design/11-iam-platform.md`
- `../../09-pzep/PZEP-0024-workspace-members-and-store-list.md`

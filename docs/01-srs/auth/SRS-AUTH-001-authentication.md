# SRS-AUTH-001 Authentication

Parent: [Podzone SRS](../podzone-srs.md) · [Traceability Matrix](../traceability-matrix.md)

The system shall allow users to sign in, maintain sessions, refresh tokens, and
sign out.

A user shall have one account for all workspaces, sign in to it with email and
password or with Google, and choose the workspace after that. A workspace shall
decide by itself who is a member and what they may do.

A user shall be able to prove that they own their email address, and to set or
reset their password through a one-time link sent to it. An address that is not
verified shall not be used to give its account access to a workspace.

Linked docs:

- [PZEP-0087](../../09-pzep/PZEP-0087-sign-in-before-choosing-a-workspace.md)
- `../../00-project-vision/iam-mvp.md`
- [04-data-ownership.md](https://github.com/tuannm99/podzone/blob/0ef487f/docs/02-architecture-overall/04-data-ownership.md)

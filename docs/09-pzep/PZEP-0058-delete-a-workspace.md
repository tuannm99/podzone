# PZEP-0058: Delete a workspace and its data

## Status

Implemented, 2026-12-24. The owner approved it the same day.

## Requirement sources

- The owner, 2026-12-24: delete the data of a deleted workspace, its files and its database, with a time to come back after a
  mistake.
- [PZEP-0056](./PZEP-0056-heavy-pictures-and-a-smooth-editor.md) left this open.

## Problem

- podzone refused to delete a workspace (501), and no page asked for it.
- `tenant-manager` could drop the database of a deleted workspace, but no environment had it on.
- Nobody removed the files. Pictures of up to 200 MB would stay and cost money forever.
- The link in the mail that stops a deletion did not work for podzone. The workspace is suspended while it waits, so its database is
  refused, and the link is in that database.

## Design

| When | What happens | Can it come back? |
|---|---|---|
| At once | The owner types the name and the password, and the code of the second step if there is one. The workspace is `suspended`: nobody signs in, its shops and the pages of orders close within half a minute, and its jobs wait. Every admin gets a mail with a link | Yes, with the link |
| After 30 days | The workspace is `deleted`. Its name and address are free for others | Only by an operator, see below |
| 7 days later (`TENANT_DROP_AFTER_SECONDS`) | `tenant-manager` drops the database, on each server. The worker of podzone removes the files and unfinished uploads. Each looks once an hour | No, only from a copy |

- **Who removes what.** `tenant-manager` owns the databases, podzone owns the storage. Each looks at the row of the workspace, and
  neither waits for the other. After a failure the next sweep goes on.
- **The sweep of files starts from the storage.** It lists the workspaces that have files, asks which of them have been `deleted` for
  long enough, and removes the files of those. No list of files to remove can get lost, and files that came back from a copy
  go again.
- **What it never touches:** files of a workspace without a row, or in any other state, and the templates that all workspaces share.
- **Open orders do not stop a deletion.** The page says to finish them first. For 30 days nothing is lost.
- **An operator can reopen a workspace** in the 30 days with the action `cancelDeletion` of `tenant-manager`, for an owner who has no mail.

### What changed where

| Repository | Change |
|---|---|
| metap | `storage.TenantRemover`. The link names its workspace, is only good for that one, reads the database of a suspended workspace, and is not used up when we fail |
| tenant-manager | `lifecycle.Service.RunRemoveFiles`, the action `cancelDeletion` |
| platform-ui | Workspace → Owner → Delete the workspace, and the page `/cancel-deletion` |
| podzone | Lets the owner ask, the sweep in the worker, the settings |

## What stays

- The row of the workspace in `tenant-manager`, with its name, its address and the dates, and the history of that row.
- Messages in Kafka, for up to 7 days. They have ids and no buyers.
- Copies of the databases: 14 days. The copy outside of the cluster keeps removed files and dumps for 30 days more.
- Empty folders in SeaweedFS. They have no content, but the sweep asks for each of them again.

## Risks

- Turning on `TENANT_DROP_AFTER_SECONDS` also drops the databases that a failed sign-up or a move (`moved_…`,
  [PZEP-0051](./PZEP-0051-cells.md)) left behind, after the same 7 days.
- podzone now writes to the row of the workspace in the database of `tenant-manager`. Since
  [PZEP-0059](./PZEP-0059-logins-of-postgres.md) it may change nothing else there.
- The key for the storage needs the right to list the bucket and its unfinished uploads.

## Acceptance criteria

- AC-1: only the owner can ask, with the name and the password.
- AC-2: within 30 days the link brings everything back, and works once and for this workspace only.
- AC-3: after the last wait there is no database and no file of the workspace, and those of other workspaces are untouched.
- AC-4: a sweep that fails goes on the next time.

## Verification

- AC-1 and AC-2: `make dev-check` against the Docker stack, tests in metap, and the pages in Chromium with the mail.
- AC-3: on the stack with the waits cut short. A workspace with a shop, a design and an order had 7 files and a database; both were
  gone, and the database of every other workspace was still there. In metap, against SeaweedFS 4.59: 1,005 objects and an
  unfinished upload go, and those of another tenant stay.
- AC-4: a test in `tenant-manager`.
- Not checked: AWS S3 and other storages, and a bucket that keeps old versions. There the old versions need a lifecycle rule.

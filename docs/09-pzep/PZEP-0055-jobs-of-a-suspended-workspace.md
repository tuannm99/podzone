# PZEP-0055: Jobs of a suspended workspace

## Status

Implemented, 2026-12-24. The owner approved the fix after the review of the workspaces.

## Requirement sources

- [PZEP-0053](./PZEP-0053-checkout.md): a paid checkout becomes an order.
- [PZEP-0051](./PZEP-0051-cells.md): the jobs of a workspace that moves wait without a try.

## Problem

A job ran also while its workspace was suspended, and failed. Its five tries were over within about a minute, and it could not
write that on the checkout either. When the workspace opened again, the checkout became `stuck`, and a person had to place each
order again. To schedule the deletion of a workspace suspends it, so this also happened to who changed their mind.

A second case had the same end: a worker that started while the list of workspaces was away.

## Design

metap has a new option, `KeepJobsOfClosedTenants`, which podzone sets. It is off for others.

| The workspace | Its jobs |
|---|---|
| Suspended | wait, however long it takes, and that is no try |
| Deleted | end as `failed`. The record that they are about is gone |
| Cannot be looked up | wait for up to a day, as when its database is away |

A waiting job is looked at again after a tenth of its age, at least 15 seconds and at most 15 minutes, because a workspace can
be suspended for weeks with many jobs. So an order can come up to 15 minutes after the workspace opened again.

The jobs count in `metap_jobs_open` while they wait. KEDA does not count them, so they start no workers.

## Not in here

- Checkouts that are `stuck` already stay so. A person places them again.
- A buyer who pays while the workspace is suspended. The mock takes no money. A real provider has to send its message again until
  podzone takes it.

## Checked

In Docker dev, with 668 waiting jobs of one workspace that was suspended for 90 seconds: no try was used. A minute after it opened
again all 667 paid checkouts had their order, and none was `stuck`. Before, all jobs that ran in that time used up their tries.

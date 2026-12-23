# Night of 2026-12-24: plan and decisions

The owner asked for work without questions until 9:00 (UTC+7), with each decision written down here. The plan is
[PZEP-0031](../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md), steps B and C.

## Plan

| # | Work | State |
|---|---|---|
| 1 | Fix the three gaps for workspaces with an address of their own | done, [metap 195](https://github.com/metap-org/metap/pull/195), [platform-ui 44](https://github.com/metap-org/platform-ui/pull/44) |
| 2 | Step C, catalog: products and variants on metap | |
| 3 | Step C, orders: order, lines, routing, exceptions, shipments, settlement as records and actions | |
| 4 | Screens for 2 and 3 in `web/` | |
| 5 | Docs and a report | |

## Decisions

| # | Decision | Why |
|---|---|---|
| 1 | Pull requests in `metap-org` are opened, not merged. No release, no npm publish | Other products use these repositories, and a release cannot be taken back |
| 2 | Pull requests in this repository are merged when all checks pass | The owner did it this way so far |
| 3 | The old services stay for now, also those that step B removes. New code is added next to them | Removing Auth and IAM stops the Backoffice before its replacement is there. The owner can remove them in one go after step C |
| 4 | The link that cancels the deletion of a workspace keeps the common address | The address of a suspended workspace does not resolve |

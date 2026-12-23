# Code review checklist

## Requirement

- Does the change do what was asked, and nothing else?
- Are the docs changed with the behavior or contract?

## Service

- Are the rules in `domain`, without storage and HTTP?
- Does a plain create or change of a record get around a rule? Then `guard` must refuse it.
- Does an action write everything in one transaction, and lock what it depends on?
- Can somebody name a record of another store, or of another workspace? Is there a test for it?
- Does `roles` say who may do it, and is the migration for existing workspaces there?
- Can the job run twice?
- Is something in it general enough for metap?
- [Twelve-factor](../00-governance/twelve-factor.md): no value of one environment in the code, no secret, no state on disk?

## Database

- Was the SQL generated, and did somebody read it?
- Does it work on a database with data, while the old version still runs?
- Are unique fields unique in the store? Is there an index for each new query?

## Web app and editor

- Does the page only put parts together? Does a general part belong into `platform-ui`?
- Are loading, empty, error and refused states shown, and does an entered text survive an error?
- Are the texts in English and Vietnamese?
- Does it work with the keyboard, and on a small screen?
- For the document of a design: do the server and `editor/src/core` agree?

## Checks

- Do tests fail without the change?
- Did all tests pass locally before the push (`make test`, `pnpm test` in `web/` and `editor/`)? CI checks only format, lint
  and builds.
- Is each skipped check named with its reason?

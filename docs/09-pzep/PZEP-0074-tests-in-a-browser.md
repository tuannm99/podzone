# PZEP-0074: The way of an order is tested in a browser

## Status

Implemented, 2026-12-25.

## Requirement sources

- The owner, 2026-12-25, approved tests in a browser that stay in the repository.
- The owner: CI does not run tests. All of them run locally.

## Problem

The tests of Go and of the components each see one part. `make dev-check` sees the APIs together, but not the pages. Whether a
person can bring an order from the shop to the paid invoice was tried by hand, with scripts that nobody kept.

## Decisions

| Question | Decision |
|---|---|
| Tool | Playwright (`@playwright/test`), a dependency for development of `web/` only. It drives a real browser, two people at once (the team and a buyer), uploads and downloads |
| What is tested | One way through all pages that earn money, and no more. Rules and special cases stay in the tests of Go and of the components, which are faster |
| Against what | The real programs of `make dev`. Nothing is mocked except the payment, which is a mock in the product too |
| Data | A new workspace for each run, so a run needs no cleaning and does not see an older one |
| Where it runs | Locally, `make e2e`. Not in CI |

## Found on the first run

- Buttons of shared components, such as those that change a number or close a dialog, had Vietnamese names for a screen reader on
  English pages. `UiTextsProvider` of `@metap/ui` and `LocaleProvider` of `platform-ui` translate them now.
- The results of a batch were no list for a screen reader.

## Verification

```bash
make dev     # in another terminal
make e2e
```

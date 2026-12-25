# PZEP-0072: What is general belongs to the core of the UI

## Status

Implemented, 2026-12-25.

## Requirement sources

- The owner, 2026-12-25: the UI should be one, and a service should have as little code as possible.
- [CLAUDE.md](../../CLAUDE.md): something general that is missing belongs in `platform-ui` or `design-system`.

## Problem

After [PZEP-0070](./PZEP-0070-one-design-for-all-pages.md) all pages looked alike, but podzone still had general parts of its own: a
reader of CSV files, two import pages that were nearly the same, a list with the results of many changes, a chart, a file button, and
all small controls of the design editor. Another app on metap would write them again.

## Decisions

| Question | Decision |
|---|---|
| `design-system` gets | `Slider`, `ColorInput`, `FileButton`, `NativeSelect`, `CommitInput` (an input whose text is taken when somebody has finished), `ColumnChart`; `density="compact"` for `Input` and `Checkbox`; `pressed` for `Button` and `IconButton`; `variant="tile"` for `SelectableItem` |
| `platform-ui` gets | Reading and writing CSV, `useImport` and `ImportPage`, `useBatch` and `BatchResults`, `errorReason`. `formatAmount` writes a dash for an unknown amount |
| An import page in an app | It says how to read and check an item, which columns to show, and how to save one. The rest is in `ImportPage` |
| Other apps | Only additions. No name and no property was changed or removed. One visible change: an amount of money that is absent is a dash and not `null` |
| CSV in `platform-ui` | The export of a list and the files of podzone now use the same code against formulas in a cell |
| Tests in `platform-ui` | It had none. CSV has rules that a type cannot check, so `vitest` is a new development dependency there, the version of podzone |
| Keeping it so | `pnpm lint` in `web/` refuses `<button>`, `<input>`, `<select>`, `<textarea>` and `<table>`. An exception needs a comment with the reason. The only one is the sheet that is printed for a partner |

## What stays in podzone

- The canvas of the editor, its layer list, the dots with the colors of a design, and the bar with the panels on a phone. They exist
  once and depend on the editor.
- Moving the corners of a print area on a photo.
- The pages for buyers, and what an order or a product in a file must have.

## Not in here

- The lint rule for `editor/`. It has three elements of its own, see above.
- waap and other apps do not use the new parts yet.

## Verification

```bash
cd design-system && pnpm test:run && pnpm lint && pnpm build
cd platform-ui && pnpm typecheck && pnpm test && pnpm lint
cd web && pnpm lint && pnpm test && pnpm build      # the same in editor/
```

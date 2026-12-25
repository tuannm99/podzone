# PZEP-0070: One design for all pages

## Status

Implemented, 2026-12-25.

## Requirement sources

- The owner, 2026-12-25: the shared components follow no principle of design, and tables, components and pages are badly arranged.
- The owner, 2026-12-25: the search in a list is not at a fixed place.
- The owner, 2026-12-25: the form of a new product wastes its space. On the page of a store the workflow, the states of the buttons
  and the order of things are confusing.

## Problem

- **The search moved.** It stood between the title and the buttons and took what they left, so each list had it elsewhere.
- **The same thing was at another place on each page.** Pages had three widths, and their titles four sizes.
- **Nothing led the eye.** Primary buttons, charts and badges were equally strong, labels were in capitals, and controls had five
  heights.
- **A form was a narrow column** in the middle of an empty page.
- **The page of a record had the fields last**, after a line of steps, a line of buttons such as `Deactivate (active → inactive)`, and
  two rows of tabs. In the diagram of the workflow, lines and labels covered each other.

## Principles

A page or a part that breaks one of these is wrong, also when it looks good alone.

1. **The same thing is at the same place.** `PageHeader` starts each page: the way back, the title, its status, and the actions at the
   right. A list has its search at the left of the first line of the table, 18 rem wide.
2. **One main button.** Only the next step is filled. All others have an outline. What is rare or destroys something is in a menu.
3. **Color means something.** Blue is for what one can press or has chosen. Green, orange and red are for a status that has a tone in
   `entities/tones.go`. Everything else is black or gray.
4. **What belongs together stands together.** The main part says what a record is. The side has its status and what puts it in its
   place: choices, links, dates. A form asks in the same order.
5. **Numbers can be compared.** They stand at the right, with digits of equal width, and an amount has its currency.
6. **One height for controls**: 36 pixels, and 32 inside of a table or a card.
7. **Everybody can read it.** Text has a contrast of at least 4.5, and no status is told by color alone.

## Decisions

1. **The parts are in `design-system` and `platform-ui`**, so that each app on metap gets them. `web` only fills the slots `overview`,
   `aside` and `actions` of a record.
2. **Each row of a list opens its record** by a click, and has no icons. To delete, one selects rows or opens the record.
3. **The diagram of a workflow computes its place.** Each transition has a line of its own at the state where it ends, with its label on
   it. It cannot be dragged or zoomed any more, as there is no need.
4. **`web` makes the classes of `@metap/ui` itself too.** Otherwise a class of that package for larger screens loses against a plain one
   of `web`, as that comes later.
5. **`lucide-react` draws the icons of the menu**, as in the editor.

## Not in here

- A dark mode for podzone. The colors for it exist and were checked, but there is no switch.
- Tests by picture. The pages were looked at in a browser: 19 at 1440 pixels, 2 at 390 pixels.

## Risks

- Other apps on `platform-ui` look different after an update, and `FieldValue` shows a choice without tones as plain text. Exports and
  props that existed still work.

# PZEP-0033: Hand work over to a partner

## Status

Implemented, 2026-12-24. The project owner asked for work without questions, so the choices here are the agent's. They
are marked, and each can be changed.

## Requirement sources

- "Changing many fulfillments at once" under "Not carried over" in [the current status](../STATUS_CURRENT.md).
- Connections to partners come later, as the owner said. Until then a person sends the work, and needs something to send.

## Problem

The service knows what each partner has to print, but the partner cannot see it. Today a person opens each fulfillment,
copies the address and the lines into a mail, downloads the print files one by one, and presses "start" on each. When the
partner answers with tracking numbers, the same person types them in one by one.

## Goals

- Choose the work of one partner and get it as one file: address, lines, print files.
- Start all of it at once.
- Read the tracking numbers of the partner back from a file.

## Not in here

- Sending the file. A person sends it by mail or uploads it to the partner.
- Accounts for partners, and connections to their systems.

## The sheet

The page "Send to partners" shows the work of one partner that waits, or that is in production. A person chooses rows and
downloads a CSV file or prints it. The file has one row for each line of an order:

`reference`, `ship_by`, `name`, `address1`, `address2`, `city`, `region`, `postal_code`, `country`, `phone`, `sku`,
`product`, `color`, `size`, `quantity`, `print_files`, `carrier`, `tracking_number`, `tracking_url`

| Choice | Why |
|---|---|
| The last three columns are empty. The partner fills them in and sends the file back | One file for both ways. `reference` is the id of the fulfillment |
| It has the phone of the buyer and not the email | A shipping company asks for a phone. Nobody else needs the email |
| `print_files` are links that work for 7 days. Who has the file can open them, without an account | The partner has no account. 7 days is the longest that S3 allows. A new download gives new links |
| A cell that a spreadsheet would run as a formula gets a `'` in front | The name and the address come from strangers |
| The browser writes the file, from an action that answers with the data | The same data makes the page to print |

## Many at once

Starting work and reading tracking numbers call the actions `advance` and `ship` once for each fulfillment. The page shows
which ones were refused and why, and the others go through.

| Choice | Why |
|---|---|
| No action for many records | The rules and the lock are for one order. One refusal must not undo the others |
| A row of the returned file without a tracking number is left alone | The partner sends the file more than once |
| Work that has the same number already is left alone. A different number is refused, and a person changes it on its page | The same file can be read twice, and a delivered parcel does not start again |
| A number like `9.4E+21` is refused | A spreadsheet rounded it. The real number is lost |

## Contract

`POST /api/pod.fulfillments/actions/sheet`, input `ids`, up to 50. The caller needs to update fulfillments and to read
the contact of buyers, in each store that the work is from. The answer:

```json
{"work": [{
  "id": "…", "orderId": "…", "partnerId": "…", "shipBy": null, "customerName": "Alex",
  "address": {"line1": "…", "line2": "", "city": "…", "region": "", "postalCode": "", "country": "US", "phone": ""},
  "lines": [{"sku": "…", "title": "…", "color": "", "size": "", "quantity": 2,
             "files": [{"side": "front", "url": "…"}]}]
}]}
```

409 `rule_refused` for work that is blocked or cancelled, as nobody should make it. 404 for one that is not there.

## Acceptance

| # | Criterion | Test |
|---|---|---|
| 1 | The answer has the corrected address, the lines and the print files of the revision that was ordered | `ordering`, `media` |
| 2 | A viewer, a designer and somebody of another store get nothing | `ordering` |
| 3 | Blocked and cancelled work is refused | `ordering` |
| 4 | Names with commas, quotes, line breaks and formulas come through the file and back | tests of `web/` |
| 5 | Files with `;` between the cells work too, as spreadsheets in many languages write them | tests of `web/` |
| 6 | Choose, download, start, read tracking numbers back | flow in Docker |

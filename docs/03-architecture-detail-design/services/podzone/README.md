# The podzone service

The one service of this repository, on [metap](https://github.com/metap-org/metap). It has stores, partners, products,
designs and orders. Why it is built this way is in [PZEP-0030](../../../09-pzep/PZEP-0030-move-to-metap.md) and
[PZEP-0031](../../../09-pzep/PZEP-0031-full-move-to-metap-and-stores.md).

## Parts

| Path | Content |
|---|---|
| `cmd/podzone` | Start of the service |
| `internal/podzone/entities` | The records. metap makes tables, REST routes, checks and audit from them |
| `internal/podzone/guard` | Rules that a field cannot say |
| `internal/podzone/limits` | How much one workspace may have |
| `internal/podzone/domain/orders`, `domain/money` | The rules of orders, routing and partner work, without storage |
| `internal/podzone/ordering` | The [actions](#actions) of orders: read, apply the rules, write in one transaction |
| `internal/podzone/checkoutapi`, `internal/checkoutpb` | The gRPC port for the program `checkout`, and its contract |
| `internal/podzone/domain/design` | The rules of designs, templates and images, without storage |
| `internal/podzone/media` | The [actions](#actions) of pictures, designs and revisions, their jobs, and the drawing |
| `internal/podzone/roles` | What each role may do |
| `internal/podzone/migrations` | SQL, written by `go run ./cmd/podzone migrate generate <name>` and reviewed |
| `deployments/docker/metap.yml` | Docker dev: PostgreSQL, Caddy, `tenant-manager`, `accounts`, `podzone` twice (requests and jobs), SeaweedFS, mockhub for mails and SMS |

## Workspaces

Each workspace has its own database, `tenant_<id>`. `tenant-manager` makes it with the workspace and runs the migrations of
this service in it. Members, sessions, records and the audit trail of a workspace are all in there.

Each has an address, asked for when it is made: `acme` answers at `acme.localhost:8090` in Docker dev. A browser finds names
under `localhost` by itself. `TENANT_BASE_DOMAIN` of `tenant-manager` sets the part after `acme`.

### Signing in

People have one account for all workspaces, in the program `accounts` at the base address, and choose a workspace after signing in. A workspace sends a person
without a session there and gets a code back, which it exchanges for who they are:

```text
/auth/with/accounts/start  ->  <base address>/oauth/authorize  ->  /auth/with/accounts/callback  ->  the page they wanted
```

- The code is for one workspace, one browser and one use, for 60 seconds.
- Only a member gets a session. An invitation that waits is accepted by it. The member is found by the id of the account, the first time by the email.
- A workspace has no passwords: `POST /auth/login` there answers 403 `use_accounts`.
- Who deletes a workspace signs in once more (403 `sign_in_again` until then).
- Each change of members reaches the list of workspaces by a job, `metap.members`, and all of them each night.
- Signing out of a workspace ends the session at the base address too. Other workspaces that are open stay so.

It is set with `ACCOUNTS_URL`, `ACCOUNTS_INTERNAL_URL` and `ACCOUNTS_CLIENT_SECRET`. See
[PZEP-0087](../../../09-pzep/PZEP-0087-sign-in-before-choosing-a-workspace.md).

### Which workspace a request is for

Until a person is signed in, the workspace is the one in the header `X-Tenant-ID`, or else the one of the address. After
that it is the one in the token, and neither has an effect. A workspace that is unknown, suspended or deleted is
refused.

The owner can delete the workspace (`POST /admin/workspace/deletion`). It closes at once, and a link in a mail opens it
again for 30 days (`POST /auth/workspace-deletion/cancel`). 7 days after that, `TENANT_DROP_AFTER_SECONDS`,
`tenant-manager` drops its database and the worker removes its files. See
[PZEP-0058](../../../09-pzep/PZEP-0058-delete-a-workspace.md).

### Limits

A workspace has at most 50 stores with 5,000 products each, 20 GB of pictures and 50 signed-in requests a second for each
process. Buyers are not counted. An operator can [give one other numbers](../../10-deployment.md#limits-of-a-workspace). See
[PZEP-0061](../../../09-pzep/PZEP-0061-limits-of-a-workspace.md).

## API

All routes come from metap. A signed-in client sends a bearer token, or the session cookie with the CSRF header.

| Route | Use |
|---|---|
| `POST /auth/signup`, `POST /auth/invitations/accept` | At the base address: ask for the mail of a new account, and finish it with its link |
| `POST /auth/login`, `GET /auth/with/google/start` | At the base address: sign in |
| `GET`, `POST /me/workspaces` | At the base address: the workspaces of a person, and a new one. At most 5 in a day |
| `GET /auth/with/accounts/start` | In a workspace: [sign in](#signing-in) with that account |
| `POST /auth/logout` | Sign out |
| `GET`, `POST /api/<entity>` | List and create, for each entity under [records](#records) |
| `GET`, `PATCH`, `DELETE /api/<entity>/{id}` | One record. A change sends the `version` it read |
| `POST /api/<entity>/{id}/transitions/{action}` | Change the status |
| `GET /api/<entity>/{id}/audit-events` | History |
| `POST /api/<entity>/actions/{action}`, `POST /api/<entity>/{id}/actions/{action}` | The [actions](#actions) |
| `GET /public/product-templates`, `GET /public/product-templates/{id}` | The [blank products](#product-templates), without a login. From the program `catalog` |
| `GET /public/workspace` | Whether the address of the request is one of a workspace: its `id`, 404 if not, 503 if nobody can tell now. The web app asks this first |
| `GET /public/shops/{shopAddress}`, `GET /public/shops/{shopAddress}/products/{id}` | The [public page](../../../09-pzep/PZEP-0041-public-page-of-a-store.md) of an active store, without a login. It has no costs and no SKUs. Buyers reach it through the [storefront](../../../09-pzep/PZEP-0049-storefront.md) |
| `GET /public/photos/{store}/{name}` | A photo of an approved design for that page. Its name changes with its content |
| `POST /public/shops/{shopAddress}/products/{id}/views` | Counts a look at a product. Only at the storefront, see [PZEP-0050](../../../09-pzep/PZEP-0050-events-through-kafka.md) |
| `/public/checkouts…`, `/public/payments/…` | Buyers order and pay. Only at the program `checkout`, see [PZEP-0053](../../../09-pzep/PZEP-0053-checkout.md) |
| `GET /public/orders/{shareKey}` | The [page of an order](../../../09-pzep/PZEP-0042-page-for-the-buyer-of-an-order.md) for its buyer, without a login. It says nothing about the buyer. `refund` is `null`, or `status` and `paidOn`, without the sum. Of each parcel `again` says that it has a second print. Work that another partner took over is no parcel |
| `GET`, `POST /admin/users` | Members, for an admin |
| `POST /admin/users/{id}/roles` | Give a role: `role`, and for one store `scopeType` = `store` and `scopeId` |

## Roles

| Role | Held in | Stores | Partners | Products, variants, designs | Orders | Buyer contact, notes, payments back |
|---|---|---|---|---|---|---|
| `admin` | workspace | everything | everything | everything | everything | everything |
| `member` | workspace | nothing | read | nothing | nothing | nothing |
| `store_manager` | a store | read and change its own | nothing | everything | read and work | read, correct or remove the buyer, write notes, note payments |
| `designer` | a store | read its own | nothing | everything | read | nothing |
| `operator` | a store | read its own | nothing | read | read and work | read, correct or remove the buyer, write notes, note payments |
| `viewer` | a store | read its own | nothing | read | read | nothing |

- A role held in the workspace works in all stores. Give a store role with a scope, never without one.
- Everybody who works in a store also needs `member`, to read the partners.
- The declaration is in `internal/podzone/roles`. New workspaces get it from a migration, so a change needs both. The test
  fails when they differ, and when an entity has no line that says what each role may do.

## Records of a store

Products, variants, orders and what belongs to an order are records of a store. `entities.StoreRecord` turns an entity
into one:

- `storeId` is required, and `guard.StoreRecord` refuses to change it.
- Unique fields are unique in the store.
- A role in a store reaches its records only.
- `entities.SameStoreRef` makes a reference that the database keeps inside the store.

`roles.StoreRecords` gives the roles their rights on it.

## Records

All tables are in the schema `pod`. metap adds `id`, `version`, `deleted`, and who created and changed a record when.

### `pod.stores`

| Field | Type | Rule |
|---|---|---|
| `name` | text | Required, up to 200 characters, unique in the workspace |
| `description` | text | Up to 2,000 characters |
| `shopAddress` | text | Up to 60 characters, unique in the workspace. Kept as a to z, digits and dashes. With one, everybody sees the products on sale while the store is active |
| `mailWhenOrdered` | true or false | Who orders in the shop gets a [mail](../../../09-pzep/PZEP-0079-mail-when-ordered.md) with the link to the order. `true` is refused where the service has no mail server |
| `mailWhenShipped` | true or false | The buyer gets a [mail](../../../09-pzep/PZEP-0080-mail-when-shipped.md) with the tracking number. `true` is refused where the service has no mail server |
| `mailWhenCancelled` | true or false | The buyer gets a [mail](../../../09-pzep/PZEP-0081-mail-when-cancelled.md) when the order or a part of it is cancelled. `true` is refused where the service has no mail server |
| `mailWhenPaidBack` | true or false | The buyer gets a [mail](../../../09-pzep/PZEP-0085-mail-when-paid-back.md) when a person notes that money was paid back. `true` is refused where the service has no mail server |
| `smsWhenShipped` | true or false | The buyer gets an [SMS](../../../09-pzep/PZEP-0077-sms-when-shipped.md) with the tracking number. `true` is refused where the service has no SMS settings |
| `shippingPrices` | list of `region`, `currency`, `price` | What a buyer pays for the shipping of an order. A region is a country, `eu`, `uk` or `worldwide`, and the most exact one counts. Without any, buyers cannot order |
| `status` | `draft`, `active`, `inactive` | Starts as `draft`. `activate`, `deactivate`, `reactivate` |

A store is also a scope with the name `store`, for [roles](#roles) in one store only.

### `pod.partners`

| Field | Type | Rule |
|---|---|---|
| `partnerCode` | text | Unique. Made from the name when empty. Cannot change |
| `name` | text | Required, up to 200 characters |
| `partnerType` | `print_on_demand`, `fulfillment`, `dropship_supplier` | Required |
| `contactName`, `contactEmail`, `notes` | text | The email is stored in lower case |
| `supportedProductTypes`, `supportedRegions` | lists of text | Lower case, each once |
| `slaDays`, `routingPriority` | number | 0 or more |
| `baseFulfillmentCost` | money, `numeric(18,4)` | 0 or more |
| `shippingCostRules` | list of `region` and `cost` | Each region once, cost 0 or more |
| `status` | `active`, `inactive` | Starts as `active`. `deactivate`, `activate`. Carries no other field |

The field is not called `code`, because metap has a column of that name and does not make it unique.

### `pod.products`

| Field | Type | Rule |
|---|---|---|
| `storeId` | store | Required, cannot change. So in all tables below |
| `title` | text | Required, up to 200 characters |
| `description` | text | Up to 5,000 characters |
| `productType` | text | Required, up to 64 characters, lower case |
| `currency` | AUD, CAD, EUR, GBP, JPY, NZD, SGD, USD, VND | Required. A change must fit the amounts of the variants |
| `preferredPartnerId` | partner | Active when it is set |
| `status` | `draft`, `active`, `archived` | Starts as `draft`. `activate`, `withdraw`, `archive`, `archiveDraft`, `restore` |

An active product has at least one active variant, and each active variant has a price. Every change that would break
this is refused with 409 `rule_refused`.

### `pod.variants`

| Field | Type | Rule |
|---|---|---|
| `productId` | product of the same store | Required, cannot change. A product has up to 200 variants |
| `sku` | text | Required, up to 64 characters, stored in upper case, unique in the store |
| `color`, `size` | text | Up to 64 characters. The pair is unique in the product, upper and lower case are the same |
| `baseCost`, `retailPrice` | money | 0 or more, with the decimals of the currency. Empty is unknown, not free |
| `status` | `active`, `archived` | Starts as `active`. `archive`, `restore`. A variant that was ordered cannot be deleted |

### `pod.orders`

What one buyer ordered. Written by the [actions](#actions) only, like the three tables below. Nobody can delete an order.

| Field | Type | Rule |
|---|---|---|
| `requestId` | text | Unique in the store, up to 100 characters |
| `shareKey` | text | Opens the page for the buyer. Empty while there is no link |
| `reference` | text | The number of the order in another shop, up to 90 characters. The search of the list finds it. It may be empty, and may be there twice |
| `title`, `pieces` | text, number | Made from the lines |
| `customerName`, `country` | text | The country is an ISO 3166-1 code of two letters |
| `currency`, `subtotal`, `discount`, `shippingCharged`, `tax`, `total` | money | `total` = `subtotal` − `discount` + `shippingCharged` + `tax` |
| `margin` | money | `shippingCharged` and the margins of the fulfillments. Empty while one of these is unknown |
| `refund` | money | What goes back to the buyer: the `total` of the cancelled fulfillments, the `issueRefund` of the others, and the shipping and the tax when all are cancelled |
| `refunded` | money | What was [paid back](#podrefunds). Empty before the first payment |
| `refundStatus` | `owed`, `paid` | `owed` while `refunded` is less than `refund`. Empty when nothing goes back |
| `status` | see below | Follows from the fulfillments |

| Status | When |
|---|---|
| `cancelled` | All fulfillments are cancelled. Otherwise the cancelled ones do not count |
| `needs_attention` | A fulfillment is blocked, or has an issue that is not resolved |
| `shipped` | All are shipped |
| `partially_shipped` | One is shipped |
| `in_production` | One is in production |
| `queued` | None of these |

`paidWith` says how a buyer paid in the shop. `mock` was no real payment. It is empty for orders of the team.
`buyerMail` says what became of the mail with the link: `waiting`, `sent`, `no_address` or `failed`. It is empty when none was to go. `cancelMail` says the same of the [mail about a cancellation](../../../09-pzep/PZEP-0081-mail-when-cancelled.md).

### `pod.refunds`

Money that a person [paid back](../../../09-pzep/PZEP-0082-pay-buyers-back.md) to the buyer of an order. Written by the actions only, with history. Only a store manager
and an operator read them.

| Field | Type | Rule |
|---|---|---|
| `orderId` | order of the same store | |
| `amount`, `currency` | money | All that was open at that time |
| `paidOn` | day | Not in the future and not before the order. A day more on both sides, as shops are not in UTC |
| `reference` | text | The number at the bank, up to 100 characters. It may be empty, and must have no names |
| `status` | `paid`, `taken_back` | One that was taken back does not count |
| `takenBackReason` | text | Up to 2,000 characters |
| `buyerMail` | `waiting`, `sent`, `no_address`, `failed` | What became of the [mail](../../../09-pzep/PZEP-0085-mail-when-paid-back.md) to the buyer. Empty when none was to go |

### `pod.checkouts`

What a buyer ordered in the shop, before there is an order: `status`, `title`, `key`, `requestId`, `country`, `currency`,
`subtotal`, `shipping`, `total`, `lines`, `buyer`, `paidWith`, `payment`, `orderId`, `problem`, `origin` (the address in the mail to
the buyer, empty when none is to go). Store managers and operators
read it. It has no history, and `buyer` is empty once there is an order, or after 7 days without a payment.

| Status | When |
|---|---|
| `open` | Nobody paid yet |
| `paid` | The job `checkout.place` makes the order |
| `placed` | `orderId` is the order. It has the id of the checkout, and its `shareKey` is the `key`. Orders from before 2026-12-26 have an id of their own |
| `stuck` | It is paid, and `problem` says why there is no order |
| `ended` | Nobody paid within 7 days |

### `pod.order_contacts`

Email, phone and address of the buyer, one record for each order: `orderId`, `email`, `phone`, `addressLine1`,
`addressLine2`, `city`, `region`, `postalCode`. It is a table of its own because fewer people may read it than the
order. It has no history, so there is no second copy.

### `pod.order_notes`

What people wrote about an order: `orderId` and `text`, up to 2,000 characters. The author is `createdBy` of the record.
Nobody can change or delete a note, not even an admin. Only a store manager and an operator can read them, as people write
phone numbers and addresses into them.

### `pod.order_lines`

A copy of the variant when it was ordered, so a later change of the product does not change the order: `orderId`,
`fulfillmentId`, `position`, `variantId`, `title`, `productType`, `sku`, `color`, `size`, `quantity`, `unitPrice`,
`unitBaseCost`, `discount`. The discount of the order is divided by the value of the lines, and the last line takes the
rest. `again` is true for a line that is [printed once more](../../../09-pzep/PZEP-0089-print-again-and-another-partner.md) for the buyer: its price is 0, and the pieces of the order
do not count it.

### `pod.fulfillments`

The work of one partner for an order. An order has one for each partner, and one more for the lines that no partner can
make. A second print for the buyer, and work that another partner goes on with, are one more each.

| Field | Type | Rule |
|---|---|---|
| `orderId`, `partnerId` | order, partner | No partner while it is blocked |
| `title`, `customerName`, `country`, `pieces`, `currency`, `total` | copies | `total` is what the buyer paid for its lines |
| `status` | `queued`, `routing_blocked`, `in_production`, `shipped`, `cancelled` | |
| `cancelReason`, `cancelledAt` | text, time | Set when it is cancelled |
| `summary`, `blockCode`, `blockReason` | text | Why this partner, or why nobody |
| `assignee`, `shipBy`, `resolveIssueBy` | text, time | The plan. `shipBy` starts as the day the partner gets the work plus its `slaDays`, or empty when that is 0 or unknown |
| `daysToShip`, `daysLate` | number | Set once, when the work becomes `shipped`: days since the order with one decimal, and days after `shipBy`. `daysLate` is empty for work in time |
| `issueRefund` | money | What the buyer [gets back](../../../09-pzep/PZEP-0083-pay-back-for-an-issue.md) for an issue. A part of `refund` of the order. Empty for work from before |
| `fulfillmentCost`, `shippingCost`, `issueCost`, `margin` | money | `margin` = `total` − the three costs − `issueRefund`. What `issueRefund` has above `total` is taken off the margin of the order instead, up to its shipping. A cancelled one brings nothing in, so it is what it cost |
| `issueType` | `artwork_issue`, `partner_delay`, `address_hold`, `reprint_request` | |
| `issueStatus` | `open`, `escalated`, `resolved` | |
| `issueResolution`, `issueNotes` | `monitor`, `reprint`, `refund`, `carrier_claim`, `address_retry` | |
| `shipmentStatus` | `awaiting_label`, `label_ready`, `in_transit`, `delivered`, `delivery_issue` | |
| `carrier`, `trackingNumber`, `trackingUrl`, `shipmentNotes`, `shippedAt`, `deliveredAt` | text, time | The link is http or https |
| `settlementStatus`, `settlementNotes` | `pending`, `reconciled`, `paid`, `disputed` | |
| `replaces`, `replaceReason` | fulfillment; `printed_again`, `other_partner` | The work that this one follows, and [why](../../../09-pzep/PZEP-0089-print-again-and-another-partner.md). Empty for most |
| `buyerMail` | `waiting`, `sent`, `no_address`, `failed` | What became of the [mail](../../../09-pzep/PZEP-0080-mail-when-shipped.md) to the buyer. Empty when none was asked for |
| `buyerSms` | `waiting`, `sent`, `no_number`, `failed` | What became of the [SMS](../../../09-pzep/PZEP-0077-sms-when-shipped.md) to the buyer. Empty when none was asked for |

### `pod.pictures`

An uploaded PNG. The file never changes, so a design or a revision only names the picture. Written by the
[actions](#actions) and jobs only, like the three tables below.

| Field | Type | Rule |
|---|---|---|
| `name` | text | Required, up to 200 characters |
| `status` | `uploading`, `checking`, `ready`, `rejected` | Only a `ready` one can be used |
| `problem` | text | Why it was rejected |
| `drawn` | yes or no | The editor drew it from several layers. It cannot be a layer itself |
| `revisionId` | revision | The revision that a drawn picture was made for |
| `bytes`, `width`, `height`, `previewWidth`, `previewHeight`, `sha256` | number, text | Up to 200 MB, 100 million pixels and 50,000 for a side, 25 million for an interlaced file |
| `workWidth` | number | Of the work copy. Only a picture with a side of more than 6000 pixels has one |
| `uploadId` | text | Of the storage, until all parts have arrived |

All uploads of a workspace have at most 20 GB, see [limits](#limits). Copies and images do not count.

### `pod.designs`

What people work on: the layers of each side. One for each product.

| Field | Type | Rule |
|---|---|---|
| `productId` | product of the same store | Unique |
| `templateId` | [product template](#product-templates) | One version of it |
| `document` | JSON, up to 900 KB | [The layers](./design-document.md), read strictly by `design.ParseDocument` |
| `revisionId` | revision | The one made of exactly this document, or empty |

### `pod.revisions`

What will be printed. Only its status changes.

| Field | Type | Rule |
|---|---|---|
| `productId`, `title`, `templateId` | product, copies | |
| `placements` | JSON | For each side the `pictureId` and its center, width and rotation in millimeters |
| `status` | `made`, `approved`, `replaced` | A product has at most one `approved` revision |

### `pod.images`

| Field | Type | Rule |
|---|---|---|
| `revisionId` | revision of the same store | |
| `kind` | `mockup`, `print` | A photo of the product, or a file for the printer |
| `side`, `view`, `color` | text | A print file has a side, a mockup has a view and a color |
| `hash` | text | Names the file. Equal images of a store share it |
| `status`, `problem` | `queued`, `done`, `failed` | |

`pod.order_lines` has a `revisionId`: the approved revision when the order was placed. It is empty when the product had
none.

## Product templates

The blank products with their photos, sides and colors are the same for all workspaces. The program `catalog` has them, see
[PZEP-0064](../../../09-pzep/PZEP-0064-catalog.md), and [Product templates](./product-templates.md) explains their folders.
People of the platform can also add one on a [page](../../../09-pzep/PZEP-0071-page-for-blank-products.md).
podzone reads one version by its id from the storage, and keeps it, as it never changes. So it works while `catalog` is away.

`pod.mockup_templates` had them before. `podzone publish-templates` hands its rows to `catalog` at each setup, and nothing else
uses the table.

## Files

The storage has an S3 API. metap puts the id of the workspace before each key.

| Key | Content |
|---|---|
| `pictures/<picture>/original.png` | What the browser sent. Nobody can change it, as an upload in parts ends once |
| `pictures/<picture>/work.png` | A copy with a longest side of 6000 pixels, enough for nearly every print. Only large pictures have it |
| `pictures/<picture>/preview.png` | A copy with a longest side of 2000 pixels, for the editor and most mockups |
| `images/<store>/<hash>.jpg`, `.png` | Mockups and print files |
| `images/<store>/<hash>-small.jpg` | A mockup of 600 pixels for lists. Older mockups have none |
| `templates/<key>/<hash>` | Photos of the templates, under an id of their own in the place of a workspace. Written by `catalog` |
| `catalog/<id>.json` | The versions of the templates. Also there, and by `catalog` |
| `catalog/latest.json`, `catalog/made.json` | The newest ones, from folders and from the page. The page wins |

Browsers read and write with links that end: 6 hours for an upload, one hour for a file, 7 days for a print file in a
work sheet and for a photo in a file for another shop.

## Jobs

They wait in `meta_queue_jobs` of the service database, see `pkg/jobs/queue` of metap. A process does `JOBS_SLOTS` of
them at once, and only the kinds in `JOBS_KINDS` if that is set. Docker dev runs the program three times: `podzone` for
requests, with 0 slots, `podzone-worker` for every kind of job, and `podzone-orders` only for `checkout.place`, so that paid
orders do not wait behind images ([PZEP-0054](../../../09-pzep/PZEP-0054-worker-for-orders.md)).

A job for every workspace at a time of the day is a line in `Schedules` of `ordering` or `history`. It must do all work up to now, as a time can be
skipped. See [PZEP-0062](../../../09-pzep/PZEP-0062-jobs-at-a-time-for-all-workspaces.md).

| Job | What it does |
|---|---|
| `picture.check` | Reads the uploaded file row by row, so its memory does not depend on the file, and makes the copies |
| `picture.expire` | A day after an upload was asked for: removes it if it was not finished or was rejected, or is a drawing of no revision. Also removes the files of a deleted picture |
| `image.render` | Makes one image, or uses an equal one of the store |
| `store.clean` | 30 days after images were asked for: removes those of revisions that were never approved |
| `checkout.place` | Places the order of a paid checkout. Up to 20 of a workspace that wait are done [together](../../../09-pzep/PZEP-0073-orders-made-together.md). It is tried five times, and then the checkout is `stuck` |
| `fulfillment.tell` | Sends the buyer an [SMS](../../../09-pzep/PZEP-0077-sms-when-shipped.md), 2 minutes after the work is shipped and has a tracking number. It is tried five times, and `buyerSms` says how it ended |
| `fulfillment.mail` | The same as `fulfillment.tell`, by [mail](../../../09-pzep/PZEP-0080-mail-when-shipped.md). `buyerMail` of the fulfillment says how it ended |
| `order.cancelled` | Tells the buyer by [mail](../../../09-pzep/PZEP-0081-mail-when-cancelled.md) what was cancelled and how much goes back, 2 minutes after it. It is tried five times, and `cancelMail` of the order says how it ended |
| `refund.mail` | Tells the buyer by [mail](../../../09-pzep/PZEP-0085-mail-when-paid-back.md) that money was paid back, 2 minutes after a person noted it, unless it was taken back. It is tried five times, and `buyerMail` of the payment says how it ended |
| `order.mail` | Sends the buyer a [mail](../../../09-pzep/PZEP-0079-mail-when-ordered.md) with the link, as soon as the order of a checkout is made. It is tried five times, and `buyerMail` says how it ended |
| `checkout.clean` | Ends checkouts that nobody paid for 7 days. Every open workspace gets it each night, by a [schedule](../../../09-pzep/PZEP-0062-jobs-at-a-time-for-all-workspaces.md) |
| `history.archive` | Puts history older than `AUDIT_KEEP_MONTHS`, 12, into the storage, each night. `tenant-manager` removes it from the database then. See [PZEP-0068](../../../09-pzep/PZEP-0068-data-for-years.md) |

A job is tried three times. Then the record says `failed` or `rejected`. While the database, the storage, the mail server or the SMS provider
cannot be reached it waits, for up to a day, and that is no try (`queue.WaitIfAway`).

The jobs of a suspended workspace wait until it opens again, however long that takes, and that is no try. They then start
after up to 15 minutes. The jobs of a deleted workspace end. See
[PZEP-0055](../../../09-pzep/PZEP-0055-jobs-of-a-suspended-workspace.md).

## Actions

The body is `{"input": {...}}`. An unknown field is refused with 400, a wrong value with 422 and the field, and a request
that the present state refuses with 409 `rule_refused`. An amount is a number or a text such as `"12.50"`.

### On `pod.orders`

| Action | Input | Answer |
|---|---|---|
| `place` | `storeId`, `requestId`, `reference`, `customerName`, `email`, `phone`, `addressLine1`, `addressLine2`, `city`, `region`, `postalCode`, `country`, `lines` of `variantId` and `quantity`, `shippingCharged`, `discount`, `tax` | `id`, `status`, `created` |
| `recommend` | `storeId`, `country`, `lines`, `discount` | `currency`, `subtotal`, `summary`, `options`, `parts`. Changes nothing |
| `cancel` on an order | `cancelReason` | `id`, `status`. Cancels all fulfillments. Refused when one is in production or shipped |
| `share` on an order | `open` | `shareKey`, or `null` when the page is closed. See [PZEP-0042](../../../09-pzep/PZEP-0042-page-for-the-buyer-of-an-order.md) |
| `mailAgain` on an order | nothing | `buyerMail`. Sends the [mail with the link](../../../09-pzep/PZEP-0079-mail-when-ordered.md) once more, to the address of now. Refused when the order never had one, one waits, the page is closed, or the store turned it off |
| `payBack` on an order | `amount`, `paidOn`, `reference` | `id` of the payment, `refunded`, `refundStatus`. Notes that all that was open is [paid back](../../../09-pzep/PZEP-0082-pay-buyers-back.md), and moves no money. 409 `refund_changed` when `amount` is not what is open now |
| `payBackMany` on orders | `orders` (up to 100, each `id` and `amount`), `paidOn`, `reference`, `quiet` | `orders`, each `id` and `error`. Does `payBack` for [each](../../../09-pzep/PZEP-0084-pay-many-buyers-back.md) on its own, and `error` says why one was refused. With `quiet` no buyer gets a mail. 422 for none or more than 100 |
| `forgetBuyer` on an order | nothing | `id`, `status`. Only when everything was delivered or cancelled and no issue is open. 409 `refund_owed` while money goes back to the buyer. See [PZEP-0043](../../../09-pzep/PZEP-0043-remove-the-buyer-of-an-order.md) |
| `changeContact` on an order | `customerName`, `email`, `phone`, `addressLine1`, `addressLine2`, `city`, `region`, `postalCode` | `id`, `status`. Replaces all of them, until everything was delivered or cancelled. The country stays, as it decides who makes the order |

- The same `requestId` returns the first order with `created` = `false`. With different content it is refused with 409
  `request_id_reused`.
- An order takes up to 100 lines, each variant once, 1 to 10,000 pieces, one currency, and only active variants of active
  products.
- One partner gets the whole order when it can make it without a loss. Otherwise each line goes to the best partner for
  it. A known profit is better than an unknown margin. The preferred partner wins a tie, then the shorter SLA, the higher
  priority and the name.
- `options` and `parts` have codes for a page to translate: `problem` with `detail` (the product type or the place) for a
  partner that cannot do it, and `blockCode` for lines that nobody makes. `reason`, `blockReason` and `summary` say the same in
  English.
- Costs of a partner are in USD. For an order in another currency they are unknown, because nothing is converted.

### On `pod.checkouts`

| Action | Input | Answer |
|---|---|---|
| `place` on a checkout | nothing | Tries again to place the order of a checkout that is `stuck` |

### On `pod.products`

| Action | Input | Answer |
|---|---|---|
| `margins` on a product | `country` | `currency` and `variants`: for each active variant `variantId`, `partnerId`, `partner`, `fulfillmentCost`, `shippingCost`, `margin` and `blockCode`. Changes nothing. Needs the right to read products, variants and partners. See [PZEP-0045](../../../09-pzep/PZEP-0045-expected-margins-of-a-product.md) |
| `views` on a product | | `today`, `week` and `month`: how often buyers opened it today, in 7 and in 30 days, by UTC. See [PZEP-0050](../../../09-pzep/PZEP-0050-events-through-kafka.md) |

`POST /api/pod.products/actions/photos` belongs to no single product. It takes `ids`, up to 50, and answers `products` with
`id` and `photos` of `color`, `view` and `url`: the photos of the approved design, those of the sides first. The links work
for 7 days without an account, so that another shop can copy the files. See
[PZEP-0047](../../../09-pzep/PZEP-0047-products-for-another-shop.md).

The number of `margins` is the margin of one piece that is sent alone by the best partner, without what the buyer pays
for shipping. It is there for a draft too, and also when it is a loss.

### On `pod.refunds`

| Action | Input | Answer |
|---|---|---|
| `takeBack` | `reason` | As `payBack`. For a payment that was noted by mistake: it stays to be seen, and the order owes the money again. 409 `refund_changed` when it was taken back before |

### On `pod.fulfillments`

Each needs the right to update. The answer is `id`, `status` and `orderStatus`. `id` is the work that goes on: a new one after `printAgain`, and
after `changePartner` of work in production.

| Action | Input | Rule |
|---|---|---|
| `advance` | none | `queued` → `in_production` → `shipped`. Refused while blocked or with an issue that is not resolved |
| `partnerOptions` | `lines` as for `printAgain`, or none for the work as it is | Answers `currency` and `options`. Changes nothing |
| `reroute` | `partnerId` | Only while blocked. Takes a loss, but no partner that cannot make the lines. Sets `shipBy` when it is empty |
| `printAgain` | `lines` with `lineId` and `quantity`, `partnerId`, `newDesign` | Makes [new work](../../../09-pzep/PZEP-0089-print-again-and-another-partner.md) for which the buyer pays nothing, and resolves the issue as `reprint`. Only for shipped work with an issue that is not resolved. `newDesign` prints the approved design instead of the one that was printed, and is refused with 409 without one. 422 `lines` for a line of other work, twice the same, or more pieces than were ordered |
| `changePartner` | `partnerId`, `reason`, `fulfillmentCost` | `queued` work changes in place. Work `in_production` needs a `reason`, ends as `cancelled` with the cost that its partner still asks for, and new work takes its lines, `total`, `issueRefund`, `assignee` and `shipBy`. An open issue goes along, and one about a late partner is resolved. The refund of the order stays, and the buyer gets no mail |
| `openIssue` | `issueType` | One issue at a time |
| `setIssueStatus` | `issueStatus` | A resolved issue stays resolved |
| `handleIssue` | `issueCost`, `issueRefund`, `issueResolution`, `issueNotes` | Needs an issue or a shipment with `delivery_issue`. The resolution `refund` needs an `issueRefund` above 0. 422 when it is more than the `total`, and beyond that more than the shipping and the tax that the whole order has. 409 when it is less than what was paid back, or the buyer was removed |
| `ship` | `shipmentStatus`, `carrier`, `trackingNumber`, `trackingUrl`, `shipmentNotes` | Replaces all of them. `in_transit` and `delivered` need a carrier and make the work `shipped` |
| `settle` | `fulfillmentCost`, `shippingCost`, `settlementStatus`, `settlementNotes`, `from` | Both costs are required. With `from`, it is refused with 409 `settlement_changed` when the settlement has another status now |
| `plan` | `assignee`, `shipBy`, `resolveIssueBy` | Replaces all three. Refused when cancelled |
| `cancel` | `cancelReason`, `fulfillmentCost` | Not when shipped. Work in production needs the cost that the partner asks for. Final: later only `settle` works |

`sheet` belongs to no single fulfillment: `POST /api/pod.fulfillments/actions/sheet` takes `ids`, up to 50, and answers
`work` with what a partner needs: `id`, `orderId`, `partnerId`, `shipBy`, `customerName`, `address` with the phone and
without the email, and `lines` with `sku`, `title`, `color`, `size`, `quantity` and `files` of `side` and `url`. The links
work for 7 days without an account. It is refused with 409 for work that is blocked or cancelled.

One change at a time touches an order, so its status always fits its fulfillments.

### On `pod.pictures`

| Action | Input | Answer |
|---|---|---|
| `upload` | `storeId`, `name`, `bytes`, `drawn` | `id`, `partBytes` and `urls`. Each link takes one `PUT` with the next `partBytes` of the file, the last one with the rest. 409 when the workspace is full |
| `uploaded` on a picture | none | Puts the parts together and starts the check. 409 when a part is missing |
| `remove` on a picture | none | Deletes it and its files. 409 when a saved design or a revision has it |
| `space` | none | `usedBytes` and `maxBytes` of the uploads of the workspace |
| `links` | `ids`, up to 100 | `pictures` with `id`, `name`, `status`, `problem`, `width`, `height`, `previewUrl`, `originalUrl`, `workUrl`, `workWidth` |

### On `pod.designs`

| Action | Input | Answer |
|---|---|---|
| `save` | `productId`, `templateId`, `document`, `version` (0 for the first) | `id`, `version`. An old version is refused with 409 `version_conflict` |
| `publish` on a design | `version`, `drawn`: a drawn picture for each side with more than one plain picture | `revisionId`, `version` |

Each picture needs at least 100 DPI at its size. Sides that share a part of the product cannot both be used.

### On `pod.revisions`

| Action | Input | Answer |
|---|---|---|
| `render` | `colors`, `views` | `asked`: how many images are made now. It always makes the print files and one photo for each side, and one scene when `views` is empty. A store has up to 200 waiting images |
| `images` | none | `images` with `id`, `kind`, `side`, `view`, `color`, `status`, `problem`, `url`, `downloadUrl`, and what an approval still needs: `problems` in English, and `needs` with `code` (`colors`, `print`, `mockup`) and `detail` (colors or a side) for a page to translate |
| `approve` | none | `status`. Refused with 409 while there are problems. The former approved revision becomes `replaced` |

An approval needs the print files and a mockup of each side, in each color that the product is sold in.

## Limits

- Two changes of a product at the same moment can leave it active without a price. `place` checks the price again.
- The lines and the country of an order cannot be changed. Cancel it and place a new one.

- `go.mod` names commits of metap and `tenant-manager` that are not in a release yet. Use the releases once they are out.
- The first history entries of a new workspace can take 30 seconds to appear.

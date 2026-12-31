# Tests in a browser

They follow one order through the pages, as a person would click: the team imports products and chooses what buyers hear, a buyer orders and pays, the partner
gets the work and sends tracking numbers, the buyer gets the mails, and its invoice is checked and paid. Then a product gets a design, and a new order
prints it. One more is cancelled, and its buyer is paid back. The first buyer gets a part back, as the parcel went wrong, and the team marks that with the buttons for many. Why these and no others is in [PZEP-0074](../../docs/09-pzep/PZEP-0074-tests-in-a-browser.md).

```bash
make dev     # in another terminal
make e2e     # about three minutes, as the mail with the tracking number waits two
```

- Each run makes an account and a workspace of its own through the API and leaves them there.
- They start the servers of `web/` and `editor/`, or use those that run on ports 5180 and 5181.
- The first time, get the browser with `pnpm exec playwright install chromium` in `web/`, or name one with `CHROMIUM=/path`.
- `PAGES_URL=https://podzone.example.com MOCKHUB_URL=http://localhost:8053 MOCKHUB_TOKEN=... pnpm e2e` runs them on an environment
  that serves its pages itself, such as staging with its mockhub. Then no servers start here.
- `sign-in.spec.ts` signs somebody up with the pages, makes two workspaces, invites a second person, who joins, and signs out.
- `passkey.spec.ts` adds a passkey and signs in with it. Chromium plays the key.
- After a failure `web/test-results` has a trace: `pnpm exec playwright show-trace <file>`.
- The steps need each other, so run the whole file. An element is found by its role and name, as a screen reader does.

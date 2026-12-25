# Tests in a browser

They follow one order through the pages, as a person would click: the team imports products, a buyer orders and pays, the partner
gets the work and sends tracking numbers, and its invoice is checked and paid. Then a product gets a design, and a new order
prints it. Why these and no others is in [PZEP-0074](../../docs/09-pzep/PZEP-0074-tests-in-a-browser.md).

```bash
make dev     # in another terminal
make e2e     # about half a minute
```

- Each run makes a workspace of its own through the API and leaves it there.
- They start the servers of `web/` and `editor/`, or use those that run on ports 5180 and 5181.
- The first time, get the browser with `pnpm exec playwright install chromium` in `web/`, or name one with `CHROMIUM=/path`.
- After a failure `web/test-results` has a trace: `pnpm exec playwright show-trace <file>`.
- The steps need each other, so run the whole file. An element is found by its role and name, as a screen reader does.

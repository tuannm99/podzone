# Podzone design editor

Draws a design on a photo of the product, in the browser. A project of its own next to [`web/`](../web/README.md), as
people who only sell never load it.

| Address                | For                                                               |
| ---------------------- | ----------------------------------------------------------------- |
| `/editor/products/:id` | the design of a product in a store, its images and their approval |
| `/editor/try`          | everybody, 30 minutes without an account                          |
| `/editor/take-over`    | a workspace that gets a design from such a trial                  |

## Run

Set up `@metap/ui`, `@metap/platform-ui` and the server as [`web/`](../web/README.md) describes. Then, in this directory:

```bash
pnpm install
pnpm dev          # http://localhost:5181/editor/try
```

`web/` passes `/editor` on to this server, so `http://localhost:5180/editor/try` works too. Use that one: a sign-in counts
for one address, and the editor sends people to the sign-in page of `web/`.

### Without a server

```bash
pnpm dev:alone    # http://localhost:5181
```

It needs no Docker and no login, only the packages. The first page links to the trial and to a product of a store for each
blank product. All works there: pictures, saving, images, approval, and giving a trial to a store (any address will do).

- `alone.ts` answers for the blank products, out of `deployments/mockup-templates`.
- `src/alone` is a store in the browser. It answers in place of podzone, and keeps its data in the IndexedDB
  `podzone-alone`. Delete that to start again. Nothing of it is in a build.
- The browser draws the images here. In a real store the server does, so look there before you trust a print file.
- Rights, limits and most refusals of the server are missing.

Change these two with the routes of the server that the editor uses.

Before a commit: `pnpm format:check && pnpm lint && pnpm test && pnpm build`.

## Where things are

| Directory    |                                                                                 |
| ------------ | ------------------------------------------------------------------------------- |
| `src/core`   | the document of a design and how it is drawn. No React, no signals, no requests |
| `src/state`  | what is open, selected, undone and saved, as signals. No React                  |
| `kernels`    | the slowest loops of `src/core` in Rust, for WebAssembly                        |
| `src/worker` | work that would stop the page. `help` runs it in a Web Worker                   |
| `src/ui`     | the screen of the editor. A component calls `useSignals()` first                |
| `src/store`  | a design in a store: requests, images, approval                                 |
| `src/guest`  | the trial and how it gets into a store                                          |
| `src/alone`  | a store in the browser, only for `pnpm dev:alone`                               |

- The settings of a design are read by the server too, in `internal/podzone/domain/design`. Change both.
- The loops over pixels are there twice: `kernels` has them in Rust, and `src/core` in TypeScript for browsers without WebAssembly.
  Change both, run `pnpm kernels`, and commit `src/core/kernels.wasm`. It needs [rustup](https://rustup.rs). CI builds the
  file again and compares it. Nothing else needs Rust.
- A drag changes `editor.dragged` for each frame. The panels read `settled…`, which waits for its end: drawing them again
  for each frame takes longer than the picture.
- With a graphics card `src/core/product-gl.ts` puts the design on the product, and without one `product.ts` does. A change
  of how folds, light or color look belongs into both.
- Another photo of the product shows at once: first the small one that the row of photos has, then the large one.
  `src/state/photos.ts` keeps the last three large ones, and loads one that the pointer rests on. For a graphics card they are
  unpacked beside the page and taken in piece by piece, as an `<img>` would stop the page for each of its dozen pictures.
- The editor asks for data through `Home` in `src/state/home.ts`. A store and a trial are two of them.
- The key of a text is the English sentence, `src/vi.ts` has the Vietnamese one. The compiler finds a missing one.

## Host it

The files are served under `/editor/`, on the address of each workspace and on the base domain. A trial opens a window on
the address of the workspace and sends the design there, so these pages must not have the header
`Cross-Origin-Opener-Policy: same-origin`. The storage of the pictures must allow `GET` and `PUT` from the browser.

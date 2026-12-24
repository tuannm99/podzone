# PZEP-0057: Pixel loops in WebAssembly

## Status

Implemented, 2026-12-24. The owner approved both steps the same day.

## Requirement sources

- The owner, 2026-12-24: how much faster do the pictures of the editor become with WebAssembly? Compare it with Rust.
- [PZEP-0056](./PZEP-0056-heavy-pictures-and-a-smooth-editor.md) moved the heavy work into a Web Worker. The page answers, but a
  person still waits for the subject and for the print.

## Problem

A trial had the same loops in the TypeScript of today, in better TypeScript, and in Rust. Milliseconds in Chromium with 4 cores,
the median, with the copies to WebAssembly and back:

| Loop | Now | Better TypeScript | Rust | Rust with SIMD |
|---|---|---|---|---|
| Subject of a photo | 1329 | 653 | 345 | 235 |
| Blur, 2000 × 2000 | 1048 | 537 | 573 | 157 |
| Bend a layer, 2000 × 2000 | 369 | 188 | 169 | 144 |
| Folds of the fabric, 1000 × 1330 | 74 | 32 | 55 | 36 |
| Colors, 2000 × 2000 | 70 | | 43 | 21 |
| Filter of the PNG, 3600 × 480 | 43 | | 25 | 5 |
| A whole print of 3600 × 4800 with a subject, a shadow, an outline and a bend | 10.0 s | 7.0 s | | 4.9 s |

Rust alone gains little over good TypeScript. SIMD, four numbers at a time, makes the difference, and JavaScript has none.

## Design

### Step 1: better TypeScript

- Averages go over 16 columns at a time. Going down one column at a time reads memory in its worst order.
- No objects and no functions for each pixel in the subject.
- One function takes a color between four pixels, for the bend and for the folds.

### Step 2: three loops in Rust

`editor/kernels` is a crate without dependencies. It has the average that blurs are made of, the subject, and the filter of the PNG.
The rest stays in TypeScript, as it gains less.

- **The TypeScript stays** and is used when WebAssembly with SIMD does not load (Safari before 16.4) or fails, such as when memory is
  full. Tests compare the two.
- **The built file is in git**, `editor/src/core/kernels.wasm`, so only a person who changes the Rust needs Rust. CI builds it again
  and fails when the file differs, so nobody can hide something in it.
- **Both the worker and the page load it.** The page blurs shadows while a slider moves. It draws with the TypeScript until the file
  is there.
- **No threads.** They need the header `Cross-Origin-Opener-Policy: same-origin`, which would break the trial.

## Not in it

- WebGL for the folds. Rust was not faster than good TypeScript there.
- The server. It is written in Go and is not slow for the same reasons.

## Acceptance criteria

- AC-1: the print of the trial takes at most 6 s on the same computer, the subject at most 0.4 s.
- AC-2: Rust and TypeScript give the same picture, but for 1 of 255 in few places.
- AC-3: without WebAssembly everything works as before.
- AC-4: the editor builds without Rust, and CI notices a file that does not belong to the source.

## Verification

- Tests of the editor, which run each of the three loops in both languages
- The measurements above again, with the real build of the editor
- A print and a subject in the browser with WebAssembly turned off

## Measured with the real code

Milliseconds in the same browser, the median of 3 to 5 runs. The code is simpler than that of the trial, and a bit slower.

| What | Before | TypeScript now | With Rust |
|---|---|---|---|
| Subject of a photo | 1300 | 936 | 246 |
| Blur, 2000 × 2000 | 881 | 758 | 282 |
| Bend a layer, 2000 × 2000 | 314 | 192 | stays TypeScript |
| Folds of the fabric, 1000 × 1330 | 73 | 56 | stays TypeScript |
| The whole print | 8114 | 6580 | 4575 |
| Longest frame while the blur of a shadow changes | | 115 | 51 |

The file has 58 KB, 24 KB when it is compressed.

## Decisions while building

| Decision | Why |
|---|---|
| One average for the blur and for the soft edges of a subject | They were two loops that did nearly the same |
| Rust adds with 32 bits, TypeScript with 64 | Twice the speed. The mask of a subject differs by 1 of 255 at most |
| The subject is computed at all pixels | A thin band beside its edge was left out and counted as 0, so the edge was too thin. This changes 0.2 % of the pixels, by up to 28 of 255, also in designs that are already saved |
| After an error the TypeScript takes over until the page is loaded again | The memory of the Rust code may be damaged |

Rust against the TypeScript of now, in the print above with its 17.28 million pixels:

| Difference, of 255 | Pixels |
|---|---|
| None | 99.69 % |
| About 1 | 0.29 % |
| 2 to 20 | 2143 |
| More | 172 |

They are at the soft edge of the subject. The mask differs by 1 there, and the bend, the colors and the canvas each round again, which
makes up to 4 of it. More than that only comes from the outline: it begins where a layer covers half of a pixel, so its edge can move by
a part of a pixel. AC-2 is met but for this.

The photo of these measurements is a simple drawn one. A real photo with hair was not compared.
Phones, Safari and Firefox were not measured.

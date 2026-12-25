# PZEP-0065: Every operation of the editor is smooth

## Status

Implemented, 2026-12-25.

## Requirement sources

- The owner, 2026-12-25: the editor does not feel smooth yet. Review all of its logic and how it draws, operation by operation.
- The owner, the same day: then move everything that can be computed in WebAssembly there.
- [PZEP-0056](./PZEP-0056-heavy-pictures-and-a-smooth-editor.md) and [PZEP-0057](./PZEP-0057-pixel-loops-in-webassembly.md) left
  the graphics card and most of the loops out.

## Problem

Each operation was measured with a mouse of 125 Hz in a build for production. On a computer that is four times slower, most of
them had 7 to 28 pictures in a second. The reasons:

- React drew all panels again for each frame of a drag.
- A move of the view or a zoom drew the photo again and computed the folds again.
- A resize drew the shadow and the outline of a layer again for each frame.
- All layers were drawn again when one of them moved.
- The brush and the eraser showed a plain line, and the result only at the end.

## Design

- **Panels** read what is settled and wait for the end of a drag. Numbers beside the selection show the place, size or angle.
- **A graphics card** puts the design on the product with WebGL 2. The photo stays on the card, so a move of the view changes only
  numbers. A renderer in software is refused, because the loops in Rust are faster. When the card is lost, the canvas takes over.
- **Without a card**, the last picture is moved and stretched while the view moves, and drawn sharply 160 ms after it.
- **Layers that stay** are put together, one picture below and one above those that change.
- **While a layer changes its size**, its last picture with effects is stretched. It is drawn again at the end.
- **Brush, eraser and copy tool** show their result while they draw. A stroke is added to a picture of those before it.
- **All loops over pixels** are in Rust: folds, bend, colors, blur, shadow, outline, wand, healing, and the edge of a subject. The
  TypeScript stays for browsers without WebAssembly, and a test compares both.
- **Smaller things**: a zoom with the wheel or a button glides, Alt and a drag moves a copy, the layer under the pointer has a
  frame, each handle has its own arrow and is larger for a finger, the wheel is right in Firefox, and the small photos are drawn one
  by one and never during a drag.

Not in Rust: the points of a line, snapping and boxes. They are a few hundred numbers, and to copy them takes as long as to
compute them.

## Results

Pictures in a second, without a graphics card:

| Operation | Before, 4 times slower | After, 4 times slower | Before, full speed | After, full speed |
|---|---|---|---|---|
| Move | 20 | 55 | 60 | 60 |
| Resize | 23 | 50 | | |
| Turn | 28 | 57 | | |
| Move the view | 7 | 39 | 60 | 60 |
| Zoom | 7 | 47 | 23 | 60 |
| Resize with a shadow and an outline | 8 | 55 | 49 | 60 |
| Bend | 8 | 22 | 57 | 60 |
| Crop | 16 | 47 | | |
| Arrow keys | 29 | 54 | | |
| Move with a mask | 19 | 58 | | |
| Move one of 12 layers | 9 | 44 | 52 | 60 |
| Move all 12 layers | 9 | 21 | 60 | 60 |
| Move, flat | 19 | 28 | 60 | 60 |
| Move the view, flat | 25 | 25 | 60 | 60 |
| Eraser | 60, a plain line | 21, the result | 60 | 60 |
| Brush | 60, a plain line | 27, the result | 60 | 60 |

Milliseconds for one run, 2000 × 2000 unless a size is given:

| Loop | TypeScript | Rust |
|---|---|---|
| Folds, 1000 × 1330 | 41 | 13 |
| Bend a layer | 149 | 64 |
| Colors | 60 | 16 |
| Blur a layer | 807 | 181 |
| Outline | 131 | 46 |
| Shadow | 221 | 47 |
| Edge of the wand | 54 | 37 |
| Healing, 400 × 400 | 27 | 9 |
| Edge of a subject | 72 | 37 |
| Search for a similar place | 36 | 34 |

## Verification

- After each of 22 operations, the canvas is compared with one that a new painter draws with nothing kept. Without a card they are
  the same but for a rounding of 5 in 255. With WebGL they differ by 0.5 in 255 on average.
- 26 operations with the mouse, the keys and two fingers were tried in Chromium.
- A print of 2438 × 3251 with masks, strokes, colors, a shadow and a copy is the same in every pixel as before the change.
- WebGL ran on a renderer in software. **Its speed on a real graphics card is not measured.** Safari and Firefox were not tried.

## Left out

- The eraser and the brush on a slow computer without a graphics card could compute only the changed part of the folds.

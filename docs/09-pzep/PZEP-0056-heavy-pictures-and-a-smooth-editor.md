# PZEP-0056: Heavy pictures and a smooth editor

## Status

Step 1 is implemented, 2026-12-24. Steps 2 to 4 are proposed and wait for the owner.

## Requirement sources

- The owner, 2026-12-24: files for a good print have 50 to 200 MB. What should the editor do in a Web Worker or WebAssembly, how
  does it keep its state and draw its preview, and where are pictures kept and for how long?
- [PZEP-0028](./PZEP-0028-mockup-views-and-design-editor.md): the editor and its limits.

## Problem

Measured on a computer with 4 cores. The browser had no graphics card, so a real one draws faster.

| What | Now |
|---|---|
| Drag a layer on the photo of the product | 125 to 150 ms for each frame, about 7 frames a second |
| Change the colors of a picture, or its shadow | 131 ms, 53 ms for each step of the slider |
| Cut out the subject | The page stands still for 2 to 2.5 s |
| Draw a print of 3600 × 4800 | 4 to 7 s, and the page stands still for up to 2.4 s of it |
| A file of more than 50 MB | Refused. The print that the browser draws has the same limit, and a noisy photo can reach it: its pixels have 69 MB |
| Check a PNG of 99 million pixels, 178 MB, on the server | 7.5 s and 612 MB of memory, without the program around it. The worker has 768 MB |
| Uploads that nobody finished | Go after a day, but only when somebody asks for images in that store. In a store without images they stay |

## Design

### The rule for heavy files

The editor never draws with the file itself. It draws with a small copy, and the design keeps settings and no pixels. So a file
of 200 MB drags like one of 2 MB. Only the print needs more.

| Copy | Size | Used by |
|---|---|---|
| Original | as uploaded, up to 200 MB and 100 million pixels | a print that needs all of it, and downloads |
| Work copy (new) | longest side 6000 pixels | nearly every print: a shirt is printed with 3600 × 4800 |
| Preview | longest side 2000 pixels | the editor, mockups |

### What runs where

| Work | Where | Why |
|---|---|---|
| Pointer, layers, the preview | the page | It has to answer at once, and drawing is a few milliseconds |
| First preview of a file, subject, wand, heal, blur, the print | a Web Worker | Measured: a preview of the file with 178 MB takes 2.1 s there, and the page never stood still for more than 5 ms. The same for the subject |
| WebAssembly | nowhere yet | The browser unpacks a PNG itself, and packs it with `CompressionStream`. What was slow was the amount of work and its place. A candidate later: blur and subject, if the worker is too slow on phones |
| WebGL for the folds of the fabric | not now | After step 1 a frame costs 13 to 19 ms without a graphics card. It is the next step if phones need it |

### State and preview

This part stays, as it fits heavy files:

- One immutable document of settings in signals. A step of the history is a reference to it, and unchanged layers are shared.
- A drag shows a document that is not a step yet. The end of the drag makes the step, and a second later it is saved.
- Drawn layers are kept by their settings, up to 60 million pixels, and the oldest go first.

New: at most one drawing for each frame of the screen. A slider draws with a quarter of the pixels while it moves, and sharp when
it rests. A worker's answer for settings that changed meanwhile is dropped.

### Upload

1. The browser reads the header and refuses a wrong file at once. A worker makes a preview, so the picture is on the shirt after
   about 2 seconds, before the upload ends.
2. The file goes to the storage in parts of 16 MB, three at a time. A part that fails is sent again, and not the whole file.
3. The server reads the PNG row by row, so its memory does not depend on the file, and makes the work copy and the preview.
   Publishing waits until that is done.

metap needs three additions for it: read a file as a stream, copy a file inside of the storage, and links for an upload in parts.

### Where files are, and until when

All are in S3 under the id of the workspace. The database only has their ids and sizes.

| File | Until when | Change |
|---|---|---|
| Trial without an account | A day after its 30 minutes, only in the browser. It goes when the trial is opened after that | none |
| Upload that was not finished or was refused | 1 day | Every day in each workspace, also without images. The storage drops parts of uploads after 2 days |
| Print drawn for a revision that was never made | 1 day | the same |
| Mockups and print files of a revision that was never approved | 30 days. They can be made again | the same |
| Mockups and print files of an approved revision | kept, as orders print them | none |
| Original, work copy, preview | as long as the picture is in the library | A person can delete a picture that no design uses. Nothing deletes an original by itself |

A workspace gets a limit for all its files, 20 GB at first, and sees how much it uses.

## Steps

| Step | What | Where |
|---|---|---|
| 1, done | A frame computes only the part of the photo where the print is, and keeps the product in its color | editor |
| 2 | The worker: preview, subject, print. One drawing for each frame | editor |
| 3 | Files up to 200 MB: upload in parts, check row by row, work copy | metap, podzone, editor |
| 4 | Daily clean-up, deleting pictures, the limit of a workspace | podzone, editor, web |

## Acceptance criteria

- AC-1: dragging on the photo takes less than 33 ms for a frame on the computer of the measurements.
- AC-2: no work in the editor stops the page for more than 100 ms.
- AC-3: a PNG of 178 MB can be uploaded, placed and printed, and the worker stays below 512 MB of memory.
- AC-4: a connection that breaks during the upload costs at most the parts that were on their way.
- AC-5: an upload that nobody finished is gone after two days, also in a store without images.

## Measured after step 1

Median of 14 frames with 1.4 million pixels, the most that the stage draws, on the T-shirt with four places.

| On the front | Before | After |
|---|---|---|
| 1 picture | 146 ms | 13 ms |
| 5 pictures | 149 ms | 19 ms |
| 5 pictures with a shadow | 124 ms | 18 ms |
| 5 pictures that multiply | 124 ms | 16 ms |

With the same scaler the new pixels differ from the old by 2 of 255 at most, in 0.006 % of the values. The new code also uses the
better scaler of the browser, as the flat view and the print do, so small pictures on the product look a little sharper.

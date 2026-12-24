//! The slow loops of `../src/core`, which has the same ones in TypeScript for browsers without WebAssembly. Change both.
//! `../src/core/kernels.ts` calls them, with pointers into this memory that it got from `take`.

mod average;
mod min_cut;
mod subject;

use std::alloc::{Layout, alloc, dealloc, handle_alloc_error};
use std::slice::{from_raw_parts, from_raw_parts_mut};

// Enough for every type that is used here.
fn room(bytes: usize) -> Layout {
    Layout::from_size_align(bytes.max(1), 16).expect("not too large")
}

#[unsafe(no_mangle)]
pub extern "C" fn take(bytes: usize) -> *mut u8 {
    let layout = room(bytes);
    // SAFETY: the layout is never empty.
    let at = unsafe { alloc(layout) };
    if at.is_null() {
        handle_alloc_error(layout);
    }
    at
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn give(at: *mut u8, bytes: usize) {
    unsafe { dealloc(at, room(bytes)) }
}

/// `averagePlane` of pixels.ts.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn average(
    values: *mut f32,
    width: usize,
    height: usize,
    radius: f64,
    rounds: usize,
    open: bool,
) {
    let values = unsafe { from_raw_parts_mut(values, width * height) };
    average::plane(values, width, height, radius, rounds, open);
}

/// `filterRow` of png.ts for whole rows of `length` bytes. `above` is null for the first row of a picture.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn paeth(rows: *const u8, above: *const u8, length: usize, height: usize, out: *mut u8) {
    const BYTES: usize = 4;
    let rows = unsafe { from_raw_parts(rows, length * height) };
    let out = unsafe { from_raw_parts_mut(out, (length + 1) * height) };
    let first = if above.is_null() {
        vec![0; length]
    } else {
        unsafe { from_raw_parts(above, length) }.to_vec()
    };
    let mut above = &first[..];
    for (row, out) in rows.chunks_exact(length).zip(out.chunks_exact_mut(length + 1)) {
        out[0] = 4;
        let out = &mut out[1..];
        for at in 0..BYTES {
            out[at] = row[at].wrapping_sub(above[at]);
        }
        // Slices of one length, so that the compiler can take many bytes at a time.
        let count = length - BYTES;
        let (left, up, corner) = (&row[..count], &above[BYTES..][..count], &above[..count]);
        let (now, out) = (&row[BYTES..][..count], &mut out[BYTES..][..count]);
        for at in 0..count {
            let (a, b, c) = (left[at] as i16, up[at] as i16, corner[at] as i16);
            let (to_left, to_up, to_corner) = ((b - c).abs(), (a - c).abs(), (a + b - 2 * c).abs());
            let other = if to_up <= to_corner { b } else { c };
            let guess = if (to_left <= to_up) & (to_left <= to_corner) {
                a
            } else {
                other
            };
            out[at] = now[at].wrapping_sub(guess as u8);
        }
        above = row;
    }
}

/// `findSubject` of subject.ts. `out` takes 8 planes: 4 factors, the region and 3 colors.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn find_subject(
    data: *const u8,
    width: usize,
    height: usize,
    left: f64,
    top: f64,
    right: f64,
    bottom: f64,
    out: *mut f32,
) {
    let total = width * height;
    let data = unsafe { from_raw_parts(data, total * 4) };
    let out = unsafe { from_raw_parts_mut(out, total * 8) };
    let planes = subject::find(
        data,
        width,
        height,
        &subject::Area {
            left,
            top,
            right,
            bottom,
        },
    );
    for (out, plane) in out.chunks_exact_mut(total).zip(planes) {
        out.copy_from_slice(&plane);
    }
}

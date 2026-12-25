//! The slow loops of `../src/core`, which has the same ones in TypeScript for browsers without WebAssembly. Change both.
//! `../src/core/kernels.ts` calls them, with pointers into this memory that it got from `take`.

mod average;
mod effects;
mod heal;
mod mask;
mod min_cut;
mod pixels;
mod subject;
mod wand;

use pixels::Picture;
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

unsafe fn picture<'a>(data: *const u8, width: usize, height: usize) -> Picture<'a> {
    let data = unsafe { from_raw_parts(data, width * height * 4) };
    Picture { data, width, height }
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn bend(
    flat: *const u8,
    flat_width: usize,
    flat_height: usize,
    map: *const u8,
    width: usize,
    height: usize,
    shifts: *const f32,
    margin: usize,
    out: *mut u8,
) {
    unsafe {
        let map = from_raw_parts(map, width * height * 4);
        let out = from_raw_parts_mut(out, map.len());
        let flat = picture(flat, flat_width, flat_height);
        pixels::bend(flat, map, width, from_raw_parts(shifts, 256), margin, out);
    }
}

/// `curve` has 256 values, and `matrix` 9.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn adjust(
    data: *mut u8,
    count: usize,
    curve: *const f32,
    matrix: *const f32,
    red: f32,
    green: f32,
    blue: f32,
    amount: f32,
) {
    unsafe {
        let data = from_raw_parts_mut(data, count * 4);
        let (curve, matrix) = (from_raw_parts(curve, 256), from_raw_parts(matrix, 9));
        pixels::adjust(data, curve, matrix, [red, green, blue], amount);
    }
}

/// `nodes` has 4 numbers for each corner of the cells.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn warp(
    from: *const u8,
    from_width: usize,
    from_height: usize,
    nodes: *const f64,
    cells: usize,
    out: *mut u8,
    width: usize,
    height: usize,
) {
    unsafe {
        let nodes = from_raw_parts(nodes, (cells + 1) * (cells + 1) * 4);
        let out = from_raw_parts_mut(out, width * height * 4);
        out.fill(0);
        pixels::warp(picture(from, from_width, from_height), nodes, cells, out, width, height);
    }
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn blur_pixels(data: *mut u8, width: usize, height: usize, sigma: f64) {
    let data = unsafe { from_raw_parts_mut(data, width * height * 4) };
    effects::blur_pixels(data, width, height, sigma);
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn shade(
    alpha: *mut f32,
    width: usize,
    height: usize,
    sigma: f64,
    strength: f64,
    red: u8,
    green: u8,
    blue: u8,
    opacity: f64,
    out: *mut u8,
) {
    let alpha = unsafe { from_raw_parts_mut(alpha, width * height) };
    let out = unsafe { from_raw_parts_mut(out, width * height * 4) };
    effects::shade(alpha, width, height, sigma, strength, [red, green, blue], opacity, out);
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn grow(alpha: *mut f32, width: usize, height: usize, radius: f64) {
    effects::grow(
        unsafe { from_raw_parts_mut(alpha, width * height) },
        width,
        height,
        radius,
    );
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn wand_region(
    data: *const u8,
    width: usize,
    height: usize,
    start: usize,
    tolerance: f64,
    everywhere: bool,
    out: *mut u8,
) {
    let out = unsafe { from_raw_parts_mut(out, width * height) };
    wand::region(
        unsafe { picture(data, width, height) },
        start,
        tolerance,
        everywhere,
        out,
    );
}

/// `color` has 4 bytes, `taken` one for each pixel, and `patch` 4.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn refine_region(
    data: *const u8,
    width: usize,
    height: usize,
    region: *const u8,
    wide: usize,
    high: usize,
    color: u32,
    tolerance: f64,
    taken: *mut u8,
    patch: *mut u8,
) {
    unsafe {
        let region = from_raw_parts(region, wide * high);
        let taken = from_raw_parts_mut(taken, width * height);
        let patch = from_raw_parts_mut(patch, width * height * 4);
        let picture = picture(data, width, height);
        wand::refine(
            picture,
            region,
            wide,
            high,
            color.to_le_bytes(),
            tolerance,
            taken,
            patch,
        );
    }
}

#[unsafe(no_mangle)]
pub unsafe extern "C" fn heal_pixels(
    target: *mut u8,
    source: *const u8,
    mask: *const f32,
    width: usize,
    height: usize,
) {
    let total = width * height;
    unsafe {
        let target = from_raw_parts_mut(target, total * 4);
        let source = from_raw_parts(source, total * 4);
        heal::heal(target, source, from_raw_parts(mask, total), width, height);
    }
}

/// Writes x and y, and returns whether there is such a place.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn similar_place(
    data: *const u8,
    mask: *const f32,
    width: usize,
    height: usize,
    size: f64,
    out: *mut i32,
) -> bool {
    let mask = unsafe { from_raw_parts(mask, width * height) };
    let Some((x, y)) = heal::similar(unsafe { picture(data, width, height) }, mask, size) else {
        return false;
    };
    unsafe { from_raw_parts_mut(out, 2) }.copy_from_slice(&[x, y]);
    true
}

/// `planes` are those of `find_subject`.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn subject_mask(
    data: *const u8,
    width: usize,
    height: usize,
    planes: *const f32,
    wide: usize,
    high: usize,
    taken: *mut u8,
    patch: *mut u8,
) {
    unsafe {
        let planes = from_raw_parts(planes, wide * high * 8);
        let taken = from_raw_parts_mut(taken, width * height);
        let patch = from_raw_parts_mut(patch, width * height * 4);
        mask::subject(picture(data, width, height), planes, wide, high, taken, patch);
    }
}

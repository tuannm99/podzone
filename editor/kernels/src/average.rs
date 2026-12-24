use std::arch::wasm32::*;
use std::cell::Cell;

const LANES: usize = 16;
/// Values of 4 lines, or of 16 beside each other.
type Row<const N: usize> = [v128; N];

fn line<const N: usize>(
    buffer: &mut Vec<Row<N>>,
    length: usize,
    radius: f64,
    open: bool,
    mut put: impl FnMut(usize, Row<N>),
    get: impl Fn(usize) -> Row<N>,
) {
    let zero = f32x4_splat(0.0);
    let whole = radius.floor() as usize;
    let part = (radius - whole as f64) as f32;
    // What is around the line is 0.
    let pad = whole + 1;
    buffer.clear();
    buffer.resize(length + 2 * pad, [zero; N]);
    for (at, row) in buffer[pad..][..length].iter_mut().enumerate() {
        *row = get(at);
    }
    let mut sums = [zero; N];
    for row in &buffer[1..=2 * whole + 1] {
        for (sum, value) in sums.iter_mut().zip(row) {
            *sum = f32x4_add(*sum, *value);
        }
    }
    let partly = f32x4_splat(part);
    let ends = buffer.iter().zip(&buffer[1..]).zip(&buffer[2 * pad..]);
    for (at, ((before, first), after)) in ends.enumerate() {
        let count = if open {
            ((at + whole).min(length - 1) - at.saturating_sub(whole) + 1) as f32 + 2.0 * part
        } else {
            (2.0 * radius + 1.0) as f32
        };
        let share = f32x4_splat(1.0 / count);
        let mut out = [zero; N];
        for n in 0..N {
            let ends = f32x4_mul(partly, f32x4_add(before[n], after[n]));
            out[n] = f32x4_mul(f32x4_add(sums[n], ends), share);
            sums[n] = f32x4_add(sums[n], f32x4_sub(after[n], first[n]));
        }
        put(at, out);
    }
}

/// The first values of a row, and 0 for the rest.
fn load<const N: usize>(values: &[Cell<f32>]) -> Row<N> {
    let mut row = [f32x4_splat(0.0); N];
    if values.len() == N * 4 {
        for (row, four) in row.iter_mut().zip(values.chunks_exact(4)) {
            // SAFETY: there are four values.
            *row = unsafe { v128_load(four.as_ptr().cast()) };
        }
    } else {
        for (row, some) in row.iter_mut().zip(values.chunks(4)) {
            let value = |at: usize| some.get(at).map_or(0.0, Cell::get);
            *row = f32x4(value(0), value(1), value(2), value(3));
        }
    }
    row
}

fn store<const N: usize>(row: &Row<N>, values: &[Cell<f32>]) {
    for (row, some) in row.iter().zip(values.chunks(4)) {
        if some.len() == 4 {
            // SAFETY: there is room for four values, and a Cell allows to write them.
            unsafe { v128_store(some.as_ptr().cast_mut().cast(), *row) };
        } else {
            for (value, to) in lanes(*row).iter().zip(some) {
                to.set(*value);
            }
        }
    }
}

fn lanes(row: v128) -> [f32; 4] {
    [
        f32x4_extract_lane::<0>(row),
        f32x4_extract_lane::<1>(row),
        f32x4_extract_lane::<2>(row),
        f32x4_extract_lane::<3>(row),
    ]
}

/// The average of the square around each value, `rounds` times.
pub fn plane(values: &mut [f32], width: usize, height: usize, radius: f64, rounds: usize, open: bool) {
    let values = Cell::from_mut(values).as_slice_of_cells();
    let (mut rows, mut columns) = (vec![], vec![]);
    for _ in 0..rounds {
        for four in values.chunks(4 * width) {
            let value = |line: usize, x: usize| four.get(line * width + x).map_or(0.0, Cell::get);
            let get = |x: usize| [f32x4(value(0, x), value(1, x), value(2, x), value(3, x))];
            let put = |x: usize, [row]: Row<1>| {
                for (line, value) in lanes(row).into_iter().enumerate() {
                    if let Some(to) = four.get(line * width + x) {
                        to.set(value);
                    }
                }
            };
            line(&mut rows, width, radius, open, put, get);
        }
        for x in (0..width).step_by(LANES) {
            let part = |y: usize| &values[y * width + x..][..LANES.min(width - x)];
            let put = |y: usize, row: Row<4>| store(&row, part(y));
            line(&mut columns, height, radius, open, put, |y| load(part(y)));
        }
    }
}

/// `blurPlane` of pixels.ts.
pub fn blur(values: &mut [f32], width: usize, height: usize, sigma: f64) {
    let radius = ((4.0 * sigma * sigma + 1.0).sqrt() - 1.0) / 2.0;
    plane(values, width, height, radius, 3, false);
}

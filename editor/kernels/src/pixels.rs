use std::arch::wasm32::*;

/// A picture as in ImageData: red, green, blue and alpha, which the colors are not multiplied with.
#[derive(Clone, Copy)]
pub struct Picture<'a> {
    pub data: &'a [u8],
    pub width: usize,
    pub height: usize,
}

const CLEAR: v128 = u32x4(0, 0, 0, 0);

impl Picture<'_> {
    pub fn pixel(&self, at: usize) -> [u8; 4] {
        self.data[at * 4..][..4].try_into().expect("four bytes")
    }

    fn at(&self, column: i32, row: i32) -> [u8; 4] {
        if column < 0 || row < 0 || column >= self.width as i32 || row >= self.height as i32 {
            return [0; 4];
        }
        self.pixel(row as usize * self.width + column as usize)
    }

    /// `sampleInto` of pixels.ts: the color between four pixels, times `light`, and alpha times `cover`. `right` and
    /// `below` are how far it is from the first of them.
    #[inline(always)]
    pub fn between(&self, column: i32, row: i32, right: f32, below: f32, light: f32, cover: f32) -> v128 {
        let inside = (column as u32) < (self.width as u32).wrapping_sub(1).min(i32::MAX as u32)
            && (row as u32) < (self.height as u32).wrapping_sub(1).min(i32::MAX as u32);
        let four = if inside {
            let first = (row as usize * self.width + column as usize) * 4;
            // SAFETY: the pixel to the right and those below are in the picture too.
            unsafe {
                let at = self.data.as_ptr().add(first);
                v128_load64_lane::<1>(v128_load64_zero(at.cast()), at.add(self.width * 4).cast())
            }
        } else {
            let color = |column, row| u32::from_le_bytes(self.at(column, row));
            let (above, under) = (row, row + 1);
            u32x4(
                color(column, above),
                color(column + 1, above),
                color(column, under),
                color(column + 1, under),
            )
        };
        let alphas = u32x4_shr(four, 24);
        if !v128_any_true(alphas) {
            return CLEAR;
        }
        // Clear pixels have no color, so colors count as much as they cover.
        let across = f32x4(1.0 - right, right, 1.0 - right, right);
        let down = f32x4(1.0 - below, 1.0 - below, below, below);
        let shares = f32x4_mul(f32x4_mul(across, down), f32x4_convert_i32x4(alphas));
        let sum = |channel: v128| {
            let all = f32x4_mul(shares, f32x4_convert_i32x4(v128_and(channel, u32x4_splat(255))));
            let two = f32x4_add(all, i32x4_shuffle::<2, 3, 2, 3>(all, all));
            f32x4_add(two, i32x4_shuffle::<1, 1, 1, 1>(two, two))
        };
        let (red, green, blue) = (sum(four), sum(u32x4_shr(four, 8)), sum(u32x4_shr(four, 16)));
        let two = f32x4_add(shares, i32x4_shuffle::<2, 3, 2, 3>(shares, shares));
        let alpha = f32x4_extract_lane::<0>(two) + f32x4_extract_lane::<1>(two);
        let red_green = i32x4_shuffle::<0, 4, 0, 4>(red, green);
        let colors = i32x4_shuffle::<0, 1, 4, 4>(red_green, blue);
        let out = f32x4_mul(colors, f32x4_splat(light / alpha));
        bytes(f32x4_replace_lane::<3>(out, alpha * cover))
    }
}

/// Rounds like a Uint8ClampedArray, and puts the four bytes into the first lane. Nothing may be below 0.
#[inline(always)]
pub fn bytes(values: v128) -> v128 {
    // From 2^23 on a number has no fraction, and its last bits are the whole number.
    const WHOLE: f32 = 8_388_608.0;
    let rounded = f32x4_add(f32x4_pmin(values, f32x4_splat(255.0)), f32x4_splat(WHOLE));
    u8x16_shuffle::<0, 4, 8, 12, 0, 4, 8, 12, 0, 4, 8, 12, 0, 4, 8, 12>(rounded, rounded)
}

pub fn byte(value: f64) -> u8 {
    value.round_ties_even() as u8
}

/// `bend` of bend.ts. A pixel of `map` has the way to the right and down, the light and the mask.
pub fn bend(flat: Picture, map: &[u8], width: usize, shifts: &[f32], margin: usize, out: &mut [u8]) {
    // Everything but these is a whole number, so nothing has to be rounded for each pixel.
    let mut ways = [(0i32, 0f32); 256];
    for (way, shift) in ways.iter_mut().zip(shifts) {
        *way = (shift.floor() as i32 + margin as i32, shift - shift.floor());
    }
    let lines = out.chunks_exact_mut(width * 4).zip(map.chunks_exact(width * 4));
    for (y, (out, map)) in lines.enumerate() {
        for (x, (out, map)) in out.chunks_exact_mut(4).zip(map.chunks_exact(4)).enumerate() {
            if map[3] == 0 {
                out.fill(0);
                continue;
            }
            let ((to_right, right), (down, below)) = (ways[map[0] as usize], ways[map[1] as usize]);
            let (light, cover) = (map[2] as f32 / 255.0, map[3] as f32 / 255.0);
            let color = flat.between(x as i32 + to_right, y as i32 + down, right, below, light, cover);
            // SAFETY: there is room for four bytes.
            unsafe { v128_store32_lane::<0>(color, out.as_mut_ptr().cast()) };
        }
    }
}

/// `adjustPixels` of pixels.ts. The matrix has a row for each channel.
pub fn adjust(data: &mut [u8], curve: &[f32], matrix: &[f32], overlay: [f32; 3], amount: f32) {
    let curve: &[f32; 256] = curve.try_into().expect("one for each byte");
    let column = |at: usize| f32x4(matrix[at], matrix[at + 3], matrix[at + 6], 0.0);
    let columns = [column(0), column(1), column(2)];
    let [red, green, blue] = overlay.map(|value| value * amount);
    let (over, rest) = (f32x4(red, green, blue, 0.0), f32x4_splat(1.0 - amount));
    let (none, full) = (f32x4_splat(0.0), f32x4_splat(255.0));
    for pixel in data.chunks_exact_mut(4) {
        if pixel[3] == 0 {
            continue;
        }
        let mut sum = none;
        for (column, value) in columns.iter().zip(&*pixel) {
            sum = f32x4_add(sum, f32x4_mul(*column, f32x4_splat(curve[*value as usize])));
        }
        let inside = f32x4_pmin(f32x4_pmax(sum, none), full);
        let out = bytes(f32x4_add(f32x4_mul(inside, rest), over));
        pixel[..3].copy_from_slice(&u32x4_extract_lane::<0>(out).to_le_bytes()[..3]);
    }
}

/// `warpPixels` of warp.ts. A node has where it is in `out`, and where in `from`.
pub fn warp(from: Picture, nodes: &[f64], cells: usize, out: &mut [u8], width: usize, height: usize) {
    let size = cells + 1;
    let node = |at: usize| -> [f64; 4] { nodes[at * 4..][..4].try_into().expect("four numbers") };
    for row in 0..cells {
        for column in 0..cells {
            let at = row * size + column;
            triangle(from, [node(at), node(at + 1), node(at + size)], out, width, height);
            triangle(
                from,
                [node(at + 1), node(at + size + 1), node(at + size)],
                out,
                width,
                height,
            );
        }
    }
}

fn triangle(from: Picture, corners: [[f64; 4]; 3], out: &mut [u8], width: usize, height: usize) {
    let [[ax, ay, au, av], [bx, by, bu, bv], [cx, cy, cu, cv]] = corners;
    let area = (bx - ax) * (cy - ay) - (cx - ax) * (by - ay);
    if area.abs() < 1e-9 {
        return;
    }
    let u_across = ((bu - au) * (cy - ay) - (cu - au) * (by - ay)) / area;
    let u_down = ((cu - au) * (bx - ax) - (bu - au) * (cx - ax)) / area;
    let v_across = ((bv - av) * (cy - ay) - (cv - av) * (by - ay)) / area;
    let v_down = ((cv - av) * (bx - ax) - (bv - av) * (cx - ax)) / area;
    let first = (ay.min(by).min(cy) - 0.5).ceil().max(0.0) as i64;
    let last = ((ay.max(by).max(cy) - 0.5).ceil()).min(height as f64 - 1.0) as i64;
    for y in first..=last {
        // The middle of a pixel is half a pixel from its corner.
        let line = y as f64 + 0.5;
        let (mut start, mut end) = (f64::INFINITY, f64::NEG_INFINITY);
        for side in 0..3 {
            let ([x1, y1, ..], [x2, y2, ..]) = (corners[side], corners[(side + 1) % 3]);
            if y1 == y2 || line < y1.min(y2) || line > y1.max(y2) {
                continue;
            }
            let x = x1 + ((line - y1) / (y2 - y1)) * (x2 - x1);
            (start, end) = (start.min(x), end.max(x));
        }
        if start > end {
            continue;
        }
        let left = (start - 0.5 - 1e-6).ceil().max(0.0) as i64;
        let right = ((end - 0.5 + 1e-6).floor()).min(width as f64 - 1.0) as i64;
        // Along the line in 32 bits, as it is short.
        let (dx, dy) = (left as f64 + 0.5 - ax, line - ay);
        let u = au + u_across * dx + u_down * dy - 0.5;
        let v = av + v_across * dx + v_down * dy - 0.5;
        let first = f32x4(u as f32, v as f32, 0.0, 0.0);
        let step = f32x4(u_across as f32, v_across as f32, 0.0, 0.0);
        if left > right {
            continue;
        }
        let to = y as usize * width;
        let pixels = &mut out[(to + left as usize) * 4..(to + right as usize + 1) * 4];
        for (at, pixel) in pixels.chunks_exact_mut(4).enumerate() {
            let place = f32x4_add(first, f32x4_mul(step, f32x4_splat(at as f32)));
            let start = f32x4_floor(place);
            let part = f32x4_sub(place, start);
            // SAFETY: a layer has far fewer than 2^31 pixels in a line, and u and v are numbers.
            let [column, row] = unsafe {
                [f32x4_extract_lane::<0>(start), f32x4_extract_lane::<1>(start)].map(|at| at.to_int_unchecked::<i32>())
            };
            let (right, below) = (f32x4_extract_lane::<0>(part), f32x4_extract_lane::<1>(part));
            let color = from.between(column, row, right, below, 1.0, 1.0);
            // SAFETY: there is room for four bytes.
            unsafe { v128_store32_lane::<0>(color, pixel.as_mut_ptr().cast()) };
        }
    }
}

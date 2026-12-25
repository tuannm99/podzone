use crate::pixels::{Picture, byte};
use std::f64::consts::PI;

struct Plane {
    values: Vec<f32>,
    known: Vec<bool>,
    width: usize,
    height: usize,
}

/// Half the size, only from what is known.
fn smaller(plane: &Plane) -> Plane {
    let (width, height) = (plane.width.div_ceil(2), plane.height.div_ceil(2));
    let mut out = Plane {
        values: vec![0.0; width * height],
        known: vec![false; width * height],
        width,
        height,
    };
    for y in 0..height {
        for x in 0..width {
            let (mut sum, mut count) = (0f64, 0);
            for row in y * 2..(y * 2 + 2).min(plane.height) {
                for at in row * plane.width + x * 2..row * plane.width + (x * 2 + 2).min(plane.width) {
                    if plane.known[at] {
                        sum += plane.values[at] as f64;
                        count += 1;
                    }
                }
            }
            if count > 0 {
                out.values[y * width + x] = (sum / count as f64) as f32;
                out.known[y * width + x] = true;
            }
        }
    }
    out
}

/// Fills what is not known smoothly from its edges.
fn fill(plane: &mut Plane) {
    let (width, height) = (plane.width, plane.height);
    let unknown: Vec<usize> = (0..plane.known.len()).filter(|at| !plane.known[*at]).collect();
    if unknown.is_empty() || unknown.len() == plane.known.len() {
        return;
    }
    if width > 1 || height > 1 {
        let mut coarse = smaller(plane);
        fill(&mut coarse);
        for &at in &unknown {
            // Between the middles of the larger pixels.
            let place = |at: usize, size: usize| ((at as f64 + 0.5) / 2.0 - 0.5).clamp(0.0, (size - 1) as f64);
            let (u, v) = (place(at % width, coarse.width), place(at / width, coarse.height));
            let (left, top) = (u as usize, v as usize);
            let (right, bottom) = ((left + 1).min(coarse.width - 1), (top + 1).min(coarse.height - 1));
            let (across, down) = (u - left as f64, v - top as f64);
            let line = |row: usize| {
                let value = |column: usize| coarse.values[row * coarse.width + column] as f64;
                value(left) * (1.0 - across) + value(right) * across
            };
            plane.values[at] = (line(top) * (1.0 - down) + line(bottom) * down) as f32;
        }
    }
    let values = &mut plane.values;
    for _ in 0..12 {
        for &at in &unknown {
            let x = at % width;
            let (mut sum, mut count) = (0f64, 0);
            let mut add = |at: usize| {
                sum += values[at] as f64;
                count += 1;
            };
            if x > 0 {
                add(at - 1);
            }
            if x < width - 1 {
                add(at + 1);
            }
            if at >= width {
                add(at - width);
            }
            if at + width < width * height {
                add(at + width);
            }
            values[at] = (sum / count as f64) as f32;
        }
    }
}

/// `healPixels` of heal.ts.
pub fn heal(target: &mut [u8], source: &[u8], mask: &[f32], width: usize, height: usize) {
    for channel in 0..3 {
        let pixels = target.chunks_exact(4).zip(source.chunks_exact(4)).zip(mask);
        let (values, known) = pixels
            .map(|((target, source), mask)| {
                let known = *mask <= 0.0 && target[3] >= 128 && source[3] >= 128;
                let away = target[channel] as f32 - source[channel] as f32;
                (if known { away } else { 0.0 }, known)
            })
            .unzip();
        let mut plane = Plane {
            values,
            known,
            width,
            height,
        };
        fill(&mut plane);
        let pixels = target.chunks_exact_mut(4).zip(source.chunks_exact(4));
        for ((target, source), (mask, value)) in pixels.zip(mask.iter().zip(&plane.values)) {
            let share = ((*mask as f64 / 255.0) * source[3] as f64) / 255.0;
            if share == 0.0 {
                continue;
            }
            let healed = source[channel] as f64 + *value as f64;
            target[channel] = byte(target[channel] as f64 * (1.0 - share) + healed * share);
        }
    }
}

/// `similarPlace` of heal.ts.
pub fn similar(sample: Picture, mask: &[f32], size: f64) -> Option<(i32, i32)> {
    let Picture { data, width, height } = sample;
    let (mut left, mut top, mut right, mut bottom) = (width, height, 0, 0);
    for (at, _) in mask.iter().enumerate().filter(|(_, value)| **value != 0.0) {
        let (x, y) = (at % width, at / width);
        (left, right) = (left.min(x), right.max(x));
        (top, bottom) = (top.min(y), bottom.max(y));
    }
    if right < left {
        return None;
    }
    // A ring around the line, and what is in it for how even the other place is.
    let rounded = |value: f64| (value + 0.5).floor();
    let ring = rounded(size * 0.3).max(2.0);
    let (from_x, from_y) = (left.saturating_sub(ring as usize), top.saturating_sub(ring as usize));
    let to_x = (right + ring as usize).min(width - 1);
    let to_y = (bottom + ring as usize).min(height - 1);
    let (mut around, mut inside) = (vec![], vec![]);
    let pixels = (to_x - from_x + 1) * (to_y - from_y + 1);
    let step = ((pixels as f64 / 900.0).sqrt() as usize).max(1);
    for y in (from_y..=to_y).step_by(step) {
        for x in (from_x..=to_x).step_by(step) {
            let at = y * width + x;
            if data[at * 4 + 3] >= 128 {
                if mask[at] > 0.0 { &mut inside } else { &mut around }.push(at);
            }
        }
    }
    if around.is_empty() {
        return None;
    }
    // How different the place is that is this far away. Smaller is better.
    let score_of = |x: i32, y: i32| -> f64 {
        let outside = from_x as i32 + x < 0
            || to_x as i32 + x >= width as i32
            || from_y as i32 + y < 0
            || to_y as i32 + y >= height as i32;
        if outside {
            return f64::INFINITY;
        }
        let moved = |at: usize| (at as i32 + y * width as i32 + x) as usize;
        let usable = |at: &usize| mask[moved(*at)] == 0.0 && data[moved(*at) * 4 + 3] >= 128;
        if !inside.iter().all(usable) || !around.iter().all(usable) {
            return f64::INFINITY;
        }
        let (mut sums, mut difference) = ([0i64; 3], 0i64);
        for &at in &around {
            for (channel, sum) in sums.iter_mut().enumerate() {
                let value = data[moved(at) * 4 + channel] as i64 - data[at * 4 + channel] as i64;
                *sum += value;
                difference += value * value;
            }
        }
        // Another light counts less than another pattern, because healing takes the light away.
        let count = around.len() as f64;
        let light: f64 = sums.iter().map(|sum| (sum * sum) as f64 / count).sum();
        (difference as f64 - light * 0.8) / count
    };

    let mut best = None;
    let mut least = f64::INFINITY;
    let mut attempt = |best: &mut Option<(i32, i32)>, x: i32, y: i32| {
        let score = score_of(x, y);
        if score < least {
            (*best, least) = (Some((x, y)), score);
        }
    };
    let reach = |length: usize| (length as f64).min(size * 3.0) + ring;
    let (wide, high) = (reach(right - left + 1), reach(bottom - top + 1));
    for turn in 0..32 {
        let angle = (turn as f64 / 32.0) * 2.0 * PI;
        for far in [1.1, 1.4, 1.9, 2.6, 3.5] {
            let (x, y) = (rounded(angle.cos() * far * wide), rounded(angle.sin() * far * high));
            attempt(&mut best, x as i32, y as i32);
        }
    }
    // Then closer, so that lines go on where they were.
    let mut by = rounded(size / 4.0).max(1.0) as i32;
    while by > 0 {
        let (x, y) = best?;
        for row in -2..=2 {
            for column in -2..=2 {
                attempt(&mut best, x + column * by, y + row * by);
            }
        }
        by >>= 1;
    }
    best
}

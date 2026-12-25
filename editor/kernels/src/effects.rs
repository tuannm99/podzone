use crate::average::blur;
use crate::pixels::byte;

const LEAST_BLUR: f64 = 0.05;

fn soft(plane: &mut [f32], width: usize, height: usize, sigma: f64) {
    if sigma > LEAST_BLUR {
        blur(plane, width, height, sigma);
    }
}

/// `blurPixels` of pixels.ts.
pub fn blur_pixels(data: &mut [u8], width: usize, height: usize, sigma: f64) {
    let alpha: Vec<f32> = data.chunks_exact(4).map(|pixel| pixel[3] as f32).collect();
    let mut plane = vec![0f32; alpha.len()];
    let mut soft_alpha = alpha.clone();
    soft(&mut soft_alpha, width, height, sigma);
    for channel in 0..3 {
        // Multiplied with alpha, or the color of empty pixels would show.
        for ((value, pixel), alpha) in plane.iter_mut().zip(data.chunks_exact(4)).zip(&alpha) {
            *value = pixel[channel] as f32 * alpha / 255.0;
        }
        soft(&mut plane, width, height, sigma);
        for ((value, pixel), alpha) in plane.iter().zip(data.chunks_exact_mut(4)).zip(&soft_alpha) {
            let share = if *alpha > 0.0 { 255.0 / alpha } else { 0.0 };
            pixel[channel] = (value * share).round_ties_even() as u8;
        }
    }
    for (pixel, alpha) in data.chunks_exact_mut(4).zip(&soft_alpha) {
        pixel[3] = alpha.round_ties_even() as u8;
    }
}

/// `shade` of pixels.ts: a soft shape in one color.
pub fn shade(
    alpha: &mut [f32],
    width: usize,
    height: usize,
    sigma: f64,
    strength: f64,
    [red, green, blue]: [u8; 3],
    opacity: f64,
    out: &mut [u8],
) {
    soft(alpha, width, height, sigma);
    for (alpha, pixel) in alpha.iter().zip(out.chunks_exact_mut(4)) {
        let alpha = (*alpha as f64 * strength).min(255.0) * opacity;
        pixel.copy_from_slice(&[red, green, blue, byte(alpha)]);
    }
}

/// `grow` of pixels.ts, by Felzenszwalb and Huttenlocher.
pub fn grow(alpha: &mut [f32], width: usize, height: usize, radius: f64) {
    const FAR: f32 = 1e10;
    let mut squares = vec![0f32; alpha.len()];
    let mut distance = vec![FAR; width];
    for y in 0..height {
        let line = y * width..(y + 1) * width;
        for ((square, alpha), distance) in squares[line.clone()].iter_mut().zip(&alpha[line]).zip(&mut distance) {
            *distance = if *alpha >= 128.0 { 0.0 } else { *distance + 1.0 };
            *square = *distance;
        }
    }
    distance.fill(FAR);
    for y in (0..height).rev() {
        let line = y * width..(y + 1) * width;
        for ((square, alpha), distance) in squares[line.clone()].iter_mut().zip(&alpha[line]).zip(&mut distance) {
            *distance = if *alpha >= 128.0 { 0.0 } else { *distance + 1.0 };
            let least = square.min(*distance);
            *square = least * least;
        }
    }
    // The parabolas that are the lowest somewhere, and where each of them begins to be.
    let mut lowest = vec![0usize; width];
    let mut starts = vec![0f64; width + 1];
    for (row, alpha) in squares.chunks_exact(width).zip(alpha.chunks_exact_mut(width)) {
        let mut count = 0;
        lowest[0] = 0;
        starts[0] = f64::NEG_INFINITY;
        for x in 1..width {
            let meet = |other: usize| {
                let own = row[x] as f64 + (x * x) as f64;
                (own - row[other] as f64 - (other * other) as f64) / (2 * (x - other)) as f64
            };
            let mut at = meet(lowest[count]);
            while at <= starts[count] {
                count -= 1;
                at = meet(lowest[count]);
            }
            count += 1;
            lowest[count] = x;
            starts[count] = at;
        }
        starts[count + 1] = f64::INFINITY;
        let mut at = 0;
        for (x, alpha) in alpha.iter_mut().enumerate() {
            while starts[at + 1] < x as f64 {
                at += 1;
            }
            let away = x as f64 - lowest[at] as f64;
            let distance = (away * away + row[lowest[at]] as f64).sqrt();
            *alpha = alpha.max(((radius + 0.5 - distance).clamp(0.0, 1.0) * 255.0) as f32);
        }
    }
}

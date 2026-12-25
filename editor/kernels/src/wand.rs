use crate::pixels::{Picture, byte};

/// How different two colors are, from 0 to 100. What cannot be seen has no color.
fn difference(one: [u8; 4], seed: [u8; 4]) -> f64 {
    let away = |channel: usize| one[channel].abs_diff(seed[channel]);
    let colors = away(0).max(away(1)).max(away(2)) as f64;
    let least = one[3].min(seed[3]) as f64;
    (((colors * least) / 255.0).max(away(3) as f64) / 255.0) * 100.0
}

/// `wandRegion` of pixels.ts, from the pixel `start` on.
pub fn region(sample: Picture, start: usize, tolerance: f64, everywhere: bool, region: &mut [u8]) {
    let color = sample.pixel(start);
    let alike = |at: usize| difference(sample.pixel(at), color) <= tolerance;
    if everywhere {
        for (at, taken) in region.iter_mut().enumerate() {
            *taken = alike(at) as u8;
        }
        return;
    }
    region.fill(0);
    region[start] = 1;
    let width = sample.width;
    let mut waiting = vec![start];
    while let Some(at) = waiting.pop() {
        let x = at % width;
        let next = [
            (x > 0).then(|| at - 1),
            (x + 1 < width).then_some(at + 1),
            at.checked_sub(width),
            Some(at + width),
        ];
        for next in next.into_iter().flatten() {
            if next < region.len() && region[next] == 0 && alike(next) {
                region[next] = 1;
                waiting.push(next);
            }
        }
    }
}

const EDGE: usize = 2;

/// `refineRegion` of pixels.ts. `region` is one of a sample with `wide` x `high` pixels.
pub fn refine(
    picture: Picture,
    region: &[u8],
    wide: usize,
    high: usize,
    color: [u8; 4],
    tolerance: f64,
    edges: &mut [u8],
    patch: &mut [u8],
) {
    let Picture { width, height, .. } = picture;
    // Which pixels of the copy have only taken neighbors (2), or at least one (1).
    let mut near = vec![0u8; region.len()];
    for y in 0..high {
        for x in 0..wide {
            let (mut count, mut all) = (0, 0);
            for row in y.saturating_sub(1)..=(y + 1).min(high - 1) {
                for column in x.saturating_sub(1)..=(x + 1).min(wide - 1) {
                    count += region[row * wide + column];
                    all += 1;
                }
            }
            near[y * wide + x] = if count == all { 2 } else { (count > 0) as u8 };
        }
    }
    let place = |at: usize, small: usize, large: usize| {
        let place = ((at as f64 + 0.5) * small as f64) / large as f64;
        (place as usize).min(small - 1)
    };
    let columns: Vec<usize> = (0..width).map(|x| place(x, wide, width)).collect();
    let mut taken = vec![false; width * height];
    for y in 0..height {
        let row = &near[place(y, high, height) * wide..][..wide];
        for (x, column) in columns.iter().enumerate() {
            let at = y * width + x;
            taken[at] = match row[*column] {
                2 => true,
                1 => difference(picture.pixel(at), color) <= tolerance,
                _ => false,
            };
        }
    }
    patch.fill(0);
    for y in 0..height {
        let (top, bottom) = (y.saturating_sub(EDGE), (y + EDGE).min(height - 1));
        for x in 0..width {
            let at = y * width + x;
            edges[at] = taken[at] as u8 * 255;
            if taken[at] {
                continue;
            }
            let (left, right) = (x.saturating_sub(EDGE), (x + EDGE).min(width - 1));
            if !(taken[at - x + left] || taken[at - x + right] || taken[top * width + x] || taken[bottom * width + x]) {
                continue;
            }
            // The most different neighbor is what the object looks like.
            let (mut most, mut object) = (0.0, at);
            for row in top..=bottom {
                for other in row * width + left..=row * width + right {
                    if !taken[other] {
                        let unlike = difference(picture.pixel(other), color);
                        if unlike > most {
                            (most, object) = (unlike, other);
                        }
                    }
                }
            }
            let own = difference(picture.pixel(at), color);
            let share = if most > 0.0 { (own / most).clamp(0.0, 1.0) } else { 1.0 };
            if share >= 0.97 {
                continue;
            }
            edges[at] = byte((1.0 - share) * 255.0);
            let [red, green, blue, _] = picture.pixel(object);
            patch[at * 4..][..4].copy_from_slice(&[red, green, blue, 255]);
        }
    }
}

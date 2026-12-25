use crate::pixels::Picture;

/// A place between the pixels of a line.
#[derive(Clone, Copy)]
struct Between {
    from: usize,
    to: usize,
    share: f32,
    near: usize,
}

fn places(large: usize, small: usize) -> Vec<Between> {
    let last = (small - 1) as f64;
    (0..large)
        .map(|at| {
            let place = ((at as f64 + 0.5) * small as f64) / large as f64 - 0.5;
            let inside = place.clamp(0.0, last);
            let from = inside as usize;
            Between {
                from,
                to: (from + 1).min(small - 1),
                share: (inside - from as f64) as f32,
                near: (place + 0.5).floor().clamp(0.0, last) as usize,
            }
        })
        .collect()
}

/// `subjectMask` of subject.ts. `planes` are 4 factors, the region and 3 colors.
pub fn subject(picture: Picture, planes: &[f32], wide: usize, high: usize, taken: &mut [u8], patch: &mut [u8]) {
    let planes: Vec<&[f32]> = planes.chunks_exact(wide * high).collect();
    let (factors, region, colors) = (&planes[..4], planes[4], &planes[5..]);
    let columns = places(picture.width, wide);
    patch.fill(0);
    for (y, row) in places(picture.height, high).into_iter().enumerate() {
        for (x, column) in columns.iter().enumerate() {
            let at = y * picture.width + x;
            let near = row.near * wide + column.near;
            if region[near] != 0.5 {
                taken[at] = (region[near] * 255.0) as u8;
                continue;
            }
            let value = |plane: &[f32]| {
                let line = |row: usize| {
                    let line = &plane[row * wide..][..wide];
                    line[column.from] * (1.0 - column.share) + line[column.to] * column.share
                };
                line(row.from) * (1.0 - row.share) + line(row.to) * row.share
            };
            let own = picture.pixel(at);
            let mut share = value(factors[3]);
            for channel in 0..3 {
                share += value(factors[channel]) * own[channel] as f32 / 255.0;
            }
            // Almost nothing and almost everything are noise.
            let share = ((share - 0.15) / 0.7).clamp(0.0, 1.0);
            taken[at] = (share * 255.0).round_ties_even() as u8;
            if !(0.02..=0.98).contains(&share) || colors[0][near] < 0.0 {
                continue;
            }
            // Less of the background in the color, the less there is of the subject.
            let patch = &mut patch[at * 4..][..4];
            for channel in 0..3 {
                let color = own[channel] as f32 * share + colors[channel][near] * (1.0 - share);
                patch[channel] = color.round_ties_even() as u8;
            }
            patch[3] = 255;
        }
    }
}

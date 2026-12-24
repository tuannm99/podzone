//! `findSubject` of subject.ts, which explains it.

use crate::average;
use crate::min_cut::{NEIGHBORS, min_cut};

const MODELS: usize = 5;
const GAMMA: f64 = 50.0;

#[derive(Clone)]
struct Cloud {
    share: f64,
    mean: [f64; 3],
    inverse: [f64; 6],
    determinant: f64,
}

fn invert([a, b, c, d, e, f]: [f64; 6]) -> ([f64; 6], f64) {
    let (x, y, z) = (d * f - e * e, c * e - b * f, b * e - c * d);
    let det = a * x + b * y + c * z;
    (
        [x, y, z, a * f - c * c, b * c - a * e, a * d - b * b].map(|v| v / det),
        det,
    )
}
type Colors = [[f32; 3]];

fn cloud_of(colors: &Colors, members: &[u32], total: usize) -> Cloud {
    let mut mean = [0f64; 3];
    for &at in members {
        for c in 0..3 {
            mean[c] += colors[at as usize][c] as f64;
        }
    }
    let n = members.len() as f64;
    mean = mean.map(|v| v / n);
    let mut s = [0f64; 6];
    for &at in members {
        let p = colors[at as usize];
        let (r, g, b) = (p[0] as f64 - mean[0], p[1] as f64 - mean[1], p[2] as f64 - mean[2]);
        for (s, v) in s.iter_mut().zip([r * r, r * g, r * b, g * g, g * b, b * b]) {
            *s += v;
        }
    }
    s = s.map(|v| v / n);
    let (inverse, determinant) = invert([s[0] + 4.0, s[1], s[2], s[3] + 4.0, s[4], s[5] + 4.0]);
    Cloud {
        share: n / total as f64,
        mean,
        inverse,
        determinant,
    }
}
fn nearest(clouds: &[Cloud], p: [f32; 3]) -> (usize, f64) {
    let (mut best, mut least) = (0, f64::INFINITY);
    for (i, c) in clouds.iter().enumerate() {
        let (r, g, b) = (
            p[0] as f64 - c.mean[0],
            p[1] as f64 - c.mean[1],
            p[2] as f64 - c.mean[2],
        );
        let [a, ab, ac, bb, bc, cc] = c.inverse;
        let d = a * r * r + bb * g * g + cc * b * b + 2.0 * (ab * r * g + ac * r * b + bc * g * b);
        let v = -c.share.ln() + 0.5 * (c.determinant.ln() + d);
        if v < least {
            (best, least) = (i, v);
        }
    }
    (best, least)
}
fn learn(colors: &Colors, members: &[u32], groups: impl Fn(usize) -> usize) -> Vec<Cloud> {
    let mut lists = vec![vec![]; MODELS];
    for &at in members {
        lists[groups(at as usize)].push(at);
    }
    lists
        .iter()
        .filter(|l| !l.is_empty())
        .map(|l| cloud_of(colors, l, members.len()))
        .collect()
}
fn first_clouds(colors: &Colors, members: &[u32]) -> Vec<Cloud> {
    let away = |at: usize, c: &[f64; 3]| (0..3).map(|i| (colors[at][i] as f64 - c[i]).powi(2)).sum::<f64>();
    let mut centers = vec![cloud_of(colors, members, members.len()).mean];
    while centers.len() < MODELS {
        let (mut far, mut most) = (members[0], -1.0);
        for &at in members.iter().step_by(7) {
            let d = centers
                .iter()
                .map(|c| away(at as usize, c))
                .fold(f64::INFINITY, f64::min);
            if d > most {
                (far, most) = (at, d);
            }
        }
        centers.push(colors[far as usize].map(|v| v as f64));
    }
    let closest = |centers: &[[f64; 3]], at: usize| {
        let (mut best, mut least) = (0, f64::INFINITY);
        for (i, c) in centers.iter().enumerate() {
            let d = away(at, c);
            if d < least {
                (best, least) = (i, d);
            }
        }
        best
    };
    for _ in 0..6 {
        let mut sums = [[0f64; 4]; MODELS];
        for &at in members {
            let s = &mut sums[closest(&centers, at as usize)];
            for c in 0..3 {
                s[c] += colors[at as usize][c] as f64;
            }
            s[3] += 1.0;
        }
        for (c, s) in centers.iter_mut().zip(sums) {
            if s[3] > 0.0 {
                *c = [s[0] / s[3], s[1] / s[3], s[2] / s[3]];
            }
        }
    }
    learn(colors, members, |at| closest(&centers, at))
}

fn links_of(colors: &Colors, w: usize, h: usize) -> Vec<f32> {
    let mut links = vec![0f32; w * h * 8];
    let each = |visit: &mut dyn FnMut(usize, f64, f64)| {
        for y in 0..h as i32 {
            for x in 0..w as i32 {
                for (i, (dx, dy)) in NEIGHBORS.iter().enumerate() {
                    let (cx, cy) = (x + dx, y + dy);
                    if cx < 0 || cy < 0 || cx >= w as i32 || cy >= h as i32 {
                        continue;
                    }
                    let (at, o) = (y as usize * w + x as usize, cy as usize * w + cx as usize);
                    let d = (0..3)
                        .map(|c| (colors[at][c] as f64 - colors[o][c] as f64).powi(2))
                        .sum();
                    visit(at * 8 + i, d, ((dx * dx + dy * dy) as f64).sqrt());
                }
            }
        }
    };
    let (mut sum, mut count) = (0.0, 0.0);
    each(&mut |_, d, _| {
        sum += d;
        count += 1.0;
    });
    let beta = if sum > 0.0 { count / (2.0 * sum) } else { 0.0 };
    each(&mut |at, d, l| links[at] = ((GAMMA / l) * (-beta * d).exp()) as f32);
    links
}

fn clean(region: &mut [u8], w: usize, h: usize) {
    let mut seen = vec![false; region.len()];
    let mut parts: Vec<(u8, Vec<usize>)> = vec![];
    for start in 0..region.len() {
        if seen[start] {
            continue;
        }
        let value = region[start];
        let mut m = vec![start];
        seen[start] = true;
        let mut i = 0;
        while i < m.len() {
            let at = m[i];
            i += 1;
            let x = at % w;
            let none = usize::MAX;
            for o in [
                if x > 0 { at - 1 } else { none },
                if x < w - 1 { at + 1 } else { none },
                at.wrapping_sub(w),
                at + w,
            ] {
                if o >= region.len() || seen[o] || region[o] != value {
                    continue;
                }
                seen[o] = true;
                m.push(o);
            }
        }
        parts.push((value, m));
    }
    let largest = parts.iter().filter(|p| p.0 == 1).map(|p| p.1.len()).max().unwrap_or(0) as f64;
    for (value, m) in parts {
        let least = if value == 1 {
            largest * 0.05
        } else {
            (w * h) as f64 * 0.0008
        };
        if (m.len() as f64) < least {
            for at in m {
                region[at] = 1 - value;
            }
        }
    }
}

fn between(p: &[f32], w: usize, h: usize, x: f64, y: f64) -> f64 {
    let (u, v) = (x.max(0.0).min(w as f64 - 1.0), y.max(0.0).min(h as f64 - 1.0));
    let (l, t) = (u as usize, v as usize);
    let (r, b) = (
        if l + 1 < w { l + 1 } else { l },
        (if t + 1 < h { t + 1 } else { t }) * w,
    );
    let (a, d, t) = (u - l as f64, v - t as f64, t * w);
    let g = |i: usize| p[i] as f64;
    (g(t + l) * (1.0 - a) + g(t + r) * a) * (1.0 - d) + (g(b + l) * (1.0 - a) + g(b + r) * a) * d
}

pub struct Area {
    pub left: f64,
    pub top: f64,
    pub right: f64,
    pub bottom: f64,
}

/// 4 factors, the region and 3 colors.
pub fn find(data: &[u8], w: usize, h: usize, area: &Area) -> Vec<Vec<f32>> {
    let total = w * h;
    // Smaller.
    let scale = (240.0 / w.max(h) as f64).min(1.0);
    let size = |n: usize| ((n as f64 * scale + 0.5).floor() as usize).max(1);
    let (sw, sh) = (size(w), size(h));
    let mut colors = vec![[0f32; 3]; sw * sh];
    let mut alpha = vec![0f32; sw * sh];
    for y in 0..sh {
        for x in 0..sw {
            let (top, bottom, left, right) = (
                y * h / sh,
                ((y + 1) * h).div_ceil(sh),
                x * w / sw,
                ((x + 1) * w).div_ceil(sw),
            );
            let mut sum = [0u32; 4];
            for row in top..bottom {
                for p in data[(row * w + left) * 4..(row * w + right) * 4].chunks_exact(4) {
                    for c in 0..4 {
                        sum[c] += p[c] as u32;
                    }
                }
            }
            let n = ((bottom - top) * (right - left)) as f64;
            for c in 0..3 {
                colors[y * sw + x][c] = (sum[c] as f64 / n) as f32;
            }
            alpha[y * sw + x] = (sum[3] as f64 / n) as f32;
        }
    }
    // Cut.
    let small = sw * sh;
    let outside: Vec<bool> = (0..small)
        .map(|at| {
            let (x, y) = (
                ((at % sw) as f64 + 0.5) / sw as f64,
                ((at / sw) as f64 + 0.5) / sh as f64,
            );
            !(x >= area.left && y >= area.top && x <= area.right && y <= area.bottom && alpha[at] >= 16.0)
        })
        .collect();
    let mut region: Vec<u8> = outside.iter().map(|o| !o as u8).collect();
    let members = |region: &[u8], v: u8| {
        (0..small as u32)
            .filter(|at| region[*at as usize] == v)
            .collect::<Vec<u32>>()
    };
    let (ones, zeros) = (members(&region, 1), members(&region, 0));
    if ones.len() >= MODELS && zeros.len() >= MODELS {
        let mut sides = [first_clouds(&colors, &ones), first_clouds(&colors, &zeros)];
        let links = links_of(&colors, sw, sh);
        for _ in 0..3 {
            let terminal = (0..small)
                .map(|at| {
                    if outside[at] {
                        (-10.0 * GAMMA) as f32
                    } else {
                        (nearest(&sides[1], colors[at]).1 - nearest(&sides[0], colors[at]).1) as f32
                    }
                })
                .collect();
            region = min_cut(sw, sh, terminal, links.clone());
            let counts = [members(&region, 1), members(&region, 0)];
            if counts.iter().any(|m| m.len() < MODELS) {
                break;
            }
            sides = [0, 1].map(|s| learn(&colors, &counts[s], |at| nearest(&sides[s], colors[at]).0));
        }
        clean(&mut region, sw, sh);
    }
    // Soft edges.
    let coarse: Vec<f32> = region.iter().map(|v| *v as f32).collect();
    let mut rough = vec![0f32; total];
    for y in 0..h {
        for x in 0..w {
            rough[y * w + x] = between(
                &coarse,
                sw,
                sh,
                (x as f64 + 0.5) * sw as f64 / w as f64 - 0.5,
                (y as f64 + 0.5) * sh as f64 / h as f64 - 0.5,
            ) as f32;
        }
    }
    let radius = (((w as f64 / sw as f64).max(1.0) * 2.0 + 0.5).floor() as usize).max(2);
    let avg = |mut p: Vec<f32>| {
        average::plane(&mut p, w, h, radius as f64, 1, true);
        p
    };
    let wide = avg(rough.clone());
    let region: Vec<f32> = wide
        .iter()
        .map(|v| {
            if *v as f64 > 0.995 {
                1.0
            } else if (*v as f64) < 0.005 {
                0.0
            } else {
                0.5
            }
        })
        .collect();
    let light: Vec<Vec<f32>> = (0..3)
        .map(|c| data.chunks_exact(4).map(|p| (p[c] as f64 / 255.0) as f32).collect())
        .collect();
    let product = |a: &[f32], b: &[f32]| avg(a.iter().zip(b).map(|(a, b)| a * b).collect());
    let means: Vec<Vec<f32>> = light.iter().map(|p| avg(p.clone())).collect();
    let both: Vec<Vec<f32>> = light.iter().map(|p| product(p, &rough)).collect();
    const PAIRS: [(usize, usize); 6] = [(0, 0), (0, 1), (0, 2), (1, 1), (1, 2), (2, 2)];
    let pairs = PAIRS.map(|(a, b)| product(&light[a], &light[b]));
    let mut factors = vec![vec![0f32; total]; 4];
    for at in 0..total {
        let m = [0, 1, 2].map(|c| means[c][at] as f64);
        let mut s = [0f64; 6];
        for (i, (a, b)) in PAIRS.iter().enumerate() {
            s[i] = pairs[i][at] as f64 - m[*a] * m[*b] + if a == b { 2e-4 } else { 0.0 };
        }
        let ([rr, rg, rb, gg, gb, bb], _) = invert(s);
        let [r, g, b] = [0, 1, 2].map(|c| both[c][at] as f64 - m[c] * wide[at] as f64);
        let own = [
            rr * r + rg * g + rb * b,
            rg * r + gg * g + gb * b,
            rb * r + gb * g + bb * b,
        ];
        let mut rest = wide[at] as f64;
        for c in 0..3 {
            factors[c][at] = own[c] as f32;
            rest -= own[c] * m[c];
        }
        factors[3][at] = rest as f32;
    }
    let mut planes: Vec<Vec<f32>> = factors.into_iter().map(avg).collect();
    let sure: Vec<f32> = region.iter().map(|v| (*v == 1.0) as u8 as f32).collect();
    let mut weight = sure.clone();
    average::blur(&mut weight, w, h, radius as f64);
    planes.push(region);
    for plane in &light {
        let mut p: Vec<f32> = plane.iter().zip(&sure).map(|(a, b)| a * b).collect();
        average::blur(&mut p, w, h, radius as f64);
        for (value, weight) in p.iter_mut().zip(&weight) {
            *value = if *weight > 1e-4 { *value / *weight * 255.0 } else { -1.0 };
        }
        planes.push(p);
    }
    planes
}

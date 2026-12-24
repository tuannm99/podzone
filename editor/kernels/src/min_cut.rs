//! `minCut` of min-cut.ts, which explains it.

pub const NEIGHBORS: [(i32, i32); 8] = [(1, 0), (-1, 0), (0, 1), (0, -1), (1, 1), (-1, -1), (-1, 1), (1, -1)];
const NONE: i32 = -1;
const ROOT: i32 = -2;
const ORPHAN: i32 = -3;

struct Cut {
    w: i32,
    total: i32,
    steps: [i32; 8],
    tree: Vec<u8>,
    parent: Vec<i32>,
    stamp: Vec<i32>,
    distance: Vec<i32>,
    active: Vec<i32>,
    waiting: Vec<bool>,
    time: i32,
    terminal: Vec<f32>,
    links: Vec<f32>,
    orphans: Vec<i32>,
}

impl Cut {
    fn activate(&mut self, n: i32) {
        if !self.waiting[n as usize] {
            self.waiting[n as usize] = true;
            self.active.push(n);
        }
    }
    #[inline(always)]
    fn neighbor(&self, n: i32, at: usize) -> i32 {
        let x = n % self.w + NEIGHBORS[at].0;
        let o = n + self.steps[at];
        if x < 0 || x >= self.w || o < 0 || o >= self.total {
            NONE
        } else {
            o
        }
    }
    #[inline(always)]
    fn along(&self, n: i32, at: usize, o: i32, side: u8) -> f32 {
        if side == 1 {
            self.links[n as usize * 8 + at]
        } else {
            self.links[o as usize * 8 + (at ^ 1)]
        }
    }
    fn orphan(&mut self, n: i32) {
        self.parent[n as usize] = ORPHAN;
        self.orphans.push(n);
    }
    fn reach(&mut self, n: i32) -> i32 {
        let (mut count, mut at) = (0, n);
        loop {
            let i = at as usize;
            if self.stamp[i] == self.time {
                return count + self.distance[i];
            }
            count += 1;
            let next = self.parent[i];
            if next == ROOT {
                self.stamp[i] = self.time;
                self.distance[i] = 1;
                return count;
            }
            if next < 0 {
                return 0;
            }
            at += self.steps[next as usize];
        }
    }
    fn adopt(&mut self) {
        while !self.orphans.is_empty() {
            for n in std::mem::take(&mut self.orphans) {
                let side = self.tree[n as usize];
                let (mut best, mut least) = (NONE, i32::MAX);
                for at in 0..8 {
                    let o = self.neighbor(n, at);
                    if o == NONE || self.tree[o as usize] != side || self.along(o, at ^ 1, n, side) <= 0.0 {
                        continue;
                    }
                    let far = self.reach(o);
                    if far == 0 {
                        continue;
                    }
                    if far < least {
                        (best, least) = (at as i32, far);
                    }
                    let (mut step, mut left) = (o, far);
                    while self.stamp[step as usize] != self.time {
                        self.stamp[step as usize] = self.time;
                        self.distance[step as usize] = left;
                        step += self.steps[self.parent[step as usize] as usize];
                        left -= 1;
                    }
                }
                self.parent[n as usize] = best;
                if best != NONE {
                    self.stamp[n as usize] = self.time;
                    self.distance[n as usize] = least + 1;
                    continue;
                }
                for at in 0..8 {
                    let o = self.neighbor(n, at);
                    if o == NONE || self.tree[o as usize] != side {
                        continue;
                    }
                    if self.along(o, at ^ 1, n, side) > 0.0 {
                        self.activate(o);
                    }
                    let p = self.parent[o as usize];
                    if p >= 0 && o + self.steps[p as usize] == n {
                        self.orphan(o);
                    }
                }
                self.tree[n as usize] = 0;
            }
        }
    }
    fn link(&self, n: i32, side: u8) -> (usize, usize) {
        let p = self.parent[n as usize];
        let above = (n + self.steps[p as usize]) as usize * 8 + (p as usize ^ 1);
        let own = n as usize * 8 + p as usize;
        if side == 1 { (above, own) } else { (own, above) }
    }
    fn most_along(&self, start: i32, side: u8) -> f32 {
        let (mut most, mut n) = (f32::INFINITY, start);
        while self.parent[n as usize] != ROOT {
            most = most.min(self.links[self.link(n, side).0]);
            n += self.steps[self.parent[n as usize] as usize];
        }
        most.min(self.terminal[n as usize].abs())
    }
    fn send(&mut self, start: i32, side: u8, amount: f32) {
        let mut n = start;
        while self.parent[n as usize] != ROOT {
            let above = n + self.steps[self.parent[n as usize] as usize];
            let (to, back) = self.link(n, side);
            self.links[back] += amount;
            self.links[to] -= amount;
            if self.links[to] as f64 <= 1e-6 {
                self.links[to] = 0.0;
                self.orphan(n);
            }
            n = above;
        }
        self.terminal[n as usize] += if side == 1 { -amount } else { amount };
        if self.terminal[n as usize].abs() as f64 <= 1e-6 {
            self.terminal[n as usize] = 0.0;
            self.orphan(n);
        }
    }
    fn augment(&mut self, from: i32, at: usize, to: i32) {
        let (a, b) = (from as usize * 8 + at, to as usize * 8 + (at ^ 1));
        let most = self.links[a].min(self.most_along(from, 1)).min(self.most_along(to, 2));
        self.links[a] -= most;
        self.links[b] += most;
        self.send(from, 1, most);
        self.send(to, 2, most);
    }
}

/// Returns 1 for the pixels of the first side.
pub fn min_cut(w: usize, h: usize, terminal: Vec<f32>, links: Vec<f32>) -> Vec<u8> {
    let total = w * h;
    let mut c = Cut {
        w: w as i32,
        total: total as i32,
        steps: NEIGHBORS.map(|(x, y)| y * w as i32 + x),
        tree: vec![0; total],
        parent: vec![NONE; total],
        stamp: vec![0; total],
        distance: vec![0; total],
        active: vec![],
        waiting: vec![false; total],
        time: 0,
        terminal,
        links,
        orphans: vec![],
    };
    for n in 0..total {
        if c.terminal[n] == 0.0 {
            continue;
        }
        c.tree[n] = if c.terminal[n] > 0.0 { 1 } else { 2 };
        c.parent[n] = ROOT;
        c.distance[n] = 1;
        c.activate(n as i32);
    }
    let mut first = 0;
    while first < c.active.len() {
        let n = c.active[first];
        c.waiting[n as usize] = false;
        first += 1;
        let mut at = 0;
        while c.tree[n as usize] != 0 && at < 8 {
            let side = c.tree[n as usize];
            let o = c.neighbor(n, at);
            if o == NONE || c.along(n, at, o, side) <= 0.0 {
                at += 1;
                continue;
            }
            let other = c.tree[o as usize];
            if other == 0 {
                c.tree[o as usize] = side;
                c.parent[o as usize] = (at ^ 1) as i32;
                c.stamp[o as usize] = c.stamp[n as usize];
                c.distance[o as usize] = c.distance[n as usize] + 1;
                c.activate(o);
                at += 1;
            } else if other != side {
                c.time += 1;
                if side == 1 {
                    c.augment(n, at, o)
                } else {
                    c.augment(o, at ^ 1, n)
                }
                c.adopt();
            } else {
                at += 1;
            }
        }
    }
    c.tree.iter().map(|s| (*s == 1) as u8).collect()
}

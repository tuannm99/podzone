// The cheapest cut of a picture into two parts (Boykov and Kolmogorov, 2004): two trees grow from
// both sides until they meet, and what can flow between them is taken away.

// The neighbors of a pixel. The opposite of `at` is `at ^ 1`.
export const NEIGHBORS = [
  [1, 0],
  [-1, 0],
  [0, 1],
  [0, -1],
  [1, 1],
  [-1, -1],
  [-1, 1],
  [1, -1],
] as const;
const COUNT = NEIGHBORS.length;
const NONE = -1;
// The parent is the side itself.
const ROOT = -2;
const ORPHAN = -3;

// `terminal` is what a pixel prefers: more than 0 for the first side. `links` has the cost to
// separate a pixel from each of its neighbors, and is used up. Returns 1 for the first side.
export function minCut(
  width: number,
  height: number,
  terminal: Float32Array,
  links: Float32Array,
): Uint8Array {
  const total = width * height;
  const steps = NEIGHBORS.map(([x, y]) => y * width + x);
  // 0 is in no tree, 1 in that of the first side and 2 in that of the second one.
  const tree = new Uint8Array(total);
  const parent = new Int32Array(total).fill(NONE);
  const stamp = new Int32Array(total);
  const distance = new Int32Array(total);
  const active: number[] = [];
  const waiting = new Uint8Array(total);
  let time = 0;

  const activate = (node: number) => {
    if (waiting[node]) return;
    waiting[node] = 1;
    active.push(node);
  };
  const neighbor = (node: number, at: number): number => {
    const x = (node % width) + NEIGHBORS[at][0];
    const other = node + steps[at];
    return x < 0 || x >= width || other < 0 || other >= total ? NONE : other;
  };
  // What can flow along the tree from the parent side.
  const along = (node: number, at: number, other: number, side: number) =>
    side === 1 ? links[node * COUNT + at] : links[other * COUNT + (at ^ 1)];

  for (let node = 0; node < total; node++) {
    if (terminal[node] === 0) continue;
    tree[node] = terminal[node] > 0 ? 1 : 2;
    parent[node] = ROOT;
    distance[node] = 1;
    activate(node);
  }

  let orphans: number[] = [];
  const orphan = (node: number) => {
    parent[node] = ORPHAN;
    orphans.push(node);
  };

  // The way to the root of the tree, or 0 when there is none.
  const reach = (node: number): number => {
    let count = 0;
    for (let at = node; ;) {
      if (stamp[at] === time) return count + distance[at];
      count++;
      const next = parent[at];
      if (next === ROOT) {
        stamp[at] = time;
        distance[at] = 1;
        return count;
      }
      if (next < 0) return 0;
      at += steps[next];
    }
  };

  const adopt = () => {
    while (orphans.length > 0) {
      const list = orphans;
      orphans = [];
      for (const node of list) {
        const side = tree[node];
        let best: number = NONE;
        let least = Infinity;
        for (let at = 0; at < COUNT; at++) {
          const other = neighbor(node, at);
          if (other === NONE || tree[other] !== side) continue;
          if (along(other, at ^ 1, node, side) <= 0) continue;
          const far = reach(other);
          if (far === 0) continue;
          if (far < least) [best, least] = [at, far];
          for (let step = other, left = far; stamp[step] !== time; left--) {
            stamp[step] = time;
            distance[step] = left;
            step += steps[parent[step]];
          }
        }
        parent[node] = best;
        if (best !== NONE) {
          stamp[node] = time;
          distance[node] = least + 1;
          continue;
        }
        for (let at = 0; at < COUNT; at++) {
          const other = neighbor(node, at);
          if (other === NONE || tree[other] !== side) continue;
          if (along(other, at ^ 1, node, side) > 0) activate(other);
          if (parent[other] >= 0 && other + steps[parent[other]] === node) orphan(other);
        }
        tree[node] = 0;
      }
    }
  };

  // The link that leads to a pixel from the one above it in its tree, in the direction of the flow.
  const linkTo = (node: number, side: number) =>
    side === 1
      ? (node + steps[parent[node]]) * COUNT + (parent[node] ^ 1)
      : node * COUNT + parent[node];
  const linkBack = (node: number, side: number) =>
    side === 1
      ? node * COUNT + parent[node]
      : (node + steps[parent[node]]) * COUNT + (parent[node] ^ 1);

  const mostAlong = (start: number, side: number) => {
    let most = Infinity;
    let node = start;
    for (; parent[node] !== ROOT; node += steps[parent[node]]) {
      const left = links[linkTo(node, side)];
      if (left < most) most = left;
    }
    return Math.min(most, Math.abs(terminal[node]));
  };

  const send = (start: number, side: number, amount: number) => {
    let node = start;
    while (parent[node] !== ROOT) {
      const above = node + steps[parent[node]];
      const link = linkTo(node, side);
      links[linkBack(node, side)] += amount;
      links[link] -= amount;
      if (links[link] <= 1e-6) {
        links[link] = 0;
        orphan(node);
      }
      node = above;
    }
    terminal[node] += side === 1 ? -amount : amount;
    if (Math.abs(terminal[node]) <= 1e-6) {
      terminal[node] = 0;
      orphan(node);
    }
  };

  // Sends as much as possible from the first side through `from` and `to` to the second one.
  const augment = (from: number, at: number, to: number) => {
    const most = Math.min(links[from * COUNT + at], mostAlong(from, 1), mostAlong(to, 2));
    links[from * COUNT + at] -= most;
    links[to * COUNT + (at ^ 1)] += most;
    send(from, 1, most);
    send(to, 2, most);
  };

  for (let first = 0; first < active.length; first++) {
    const node = active[first];
    waiting[node] = 0;
    // The list only grows, so its used part is thrown away now and then.
    if (first > 1_000_000) {
      active.splice(0, first + 1);
      first = -1;
    }
    for (let at = 0; tree[node] !== 0 && at < COUNT;) {
      const side = tree[node];
      const other = neighbor(node, at);
      if (other === NONE || along(node, at, other, side) <= 0) {
        at++;
        continue;
      }
      if (tree[other] === 0) {
        tree[other] = side;
        parent[other] = at ^ 1;
        stamp[other] = stamp[node];
        distance[other] = distance[node] + 1;
        activate(other);
        at++;
      } else if (tree[other] !== side) {
        time++;
        if (side === 1) augment(node, at, other);
        else augment(other, at ^ 1, node);
        adopt();
        // The same neighbor again, as more may flow there.
      } else {
        at++;
      }
    }
  }
  return tree.map((side) => (side === 1 ? 1 : 0));
}

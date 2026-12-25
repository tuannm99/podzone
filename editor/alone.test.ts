import path from "node:path";
import { deflateSync, inflateSync } from "node:zlib";
import { expect, test } from "vitest";
import { alphaFromGray, readBlanks } from "./alone.ts";

const folder = path.resolve(import.meta.dirname, "../deployments/mockup-templates");

test("every blank product has its links", () => {
  const blanks = readBlanks(folder);
  expect(blanks.length).toBeGreaterThan(3);
  for (const { id, sides, views } of blanks) {
    expect(views.map((view) => view.name)).toContain(sides[0]!.view);
    for (const view of views) {
      expect(view.base).toMatch(new RegExp(`^/alone/${id}/[\\w-]+\\.jpg$`));
      expect(view.mask).toMatch(/\.png\?alpha$/);
      expect(view.width).toBe(2000);
    }
  }
});

const png = (header: number[], rows: number[]) => {
  const part = (kind: string, body: Buffer) => {
    const length = Buffer.alloc(4);
    length.writeUInt32BE(body.length);
    return Buffer.concat([length, Buffer.from(kind), body, Buffer.alloc(4)]);
  };
  return Buffer.concat([
    Buffer.alloc(8),
    part("IHDR", Buffer.from(header)),
    part("IDAT", deflateSync(Buffer.from(rows))),
    part("IEND", Buffer.alloc(0)),
  ]);
};

test("white becomes opaque, with every filter of PNG", () => {
  const size = [0, 0, 0, 3, 0, 0, 0, 5, 8, 0, 0, 0, 0];
  // Each row is 10, 20, 250, written with another filter.
  const rows = [
    [0, 10, 20, 250],
    [1, 10, 10, 230],
    [2, 0, 0, 0],
    [3, 5, 5, 115],
    [4, 0, 0, 0],
  ];
  const out = alphaFromGray(png(size, rows.flat()));
  expect(out[25]).toBe(4);
  const length = out.readUInt32BE(33);
  const row = [0, 255, 10, 255, 20, 255, 250];
  expect([...inflateSync(out.subarray(41, 41 + length))]).toEqual(Array(5).fill(row).flat());
  expect(() => alphaFromGray(png([...size.slice(0, 9), 2, 0, 0, 0], []))).toThrow("8 bits of gray");
});

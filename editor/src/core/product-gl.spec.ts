import { expect, it } from "vitest";
import { stillGood } from "./product-gl";

it("uses a drawn design again only where it has enough pixels", () => {
  const drawn = { rect: { x: 0, y: 0, width: 100, height: 100 }, scale: 2 };
  const seen = { x: 10, y: 10, width: 50, height: 50 };
  expect(stillGood(drawn, seen, 2)).toBe(true);
  expect(stillGood(drawn, { ...seen, x: 60 }, 2)).toBe(false);
  expect(stillGood(drawn, seen, 2 * 8)).toBe(false);
  expect(stillGood(drawn, seen, 2 / 8)).toBe(false);
});

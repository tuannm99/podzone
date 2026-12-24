import { expect, test } from "vitest";
import { waitingRevisions } from "./waiting";

const revision = (id: string, productId: string, minute: number) => ({
  id,
  createdAt: `2026-12-24T10:${String(minute).padStart(2, "0")}:00Z`,
  data: { title: id, productId },
});

test("only the last revision of a product waits", () => {
  const made = [
    revision("tee 2", "tee", 9),
    revision("mug", "mug", 8),
    revision("tee 1", "tee", 7),
  ];
  expect(waitingRevisions(made, []).map((one) => one.id)).toEqual(["tee 2", "mug"]);
});

test("one that is older than the approved one was given up", () => {
  const made = [revision("tee 3", "tee", 9), revision("mug 1", "mug", 5)];
  const approved = [revision("tee 2", "tee", 8), revision("mug 2", "mug", 6)];
  expect(waitingRevisions(made, approved).map((one) => one.id)).toEqual(["tee 3"]);
});

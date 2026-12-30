import { ApiError } from "@metap/platform-ui";
import { expect, test } from "vitest";
import { cannotSend } from "./messages";

test("only a refusal of the field means that the server cannot send", () => {
  const refused = new ApiError(422, "validation_failed", "Not valid", {
    smsWhenShipped: ["SMS is not set up on this server"],
  });
  expect(cannotSend(refused, "smsWhenShipped")).toBe(true);
  expect(cannotSend(refused, "mailWhenShipped")).toBe(false);
  expect(cannotSend(new ApiError(409, "conflict", "Changed"), "smsWhenShipped")).toBe(false);
  expect(cannotSend(new Error("offline"), "smsWhenShipped")).toBe(false);
});

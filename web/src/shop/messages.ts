import { ApiError } from "@metap/platform-ui";

/** What a store can send to its buyers, in the order in which they get it. */
export const MESSAGES = [
  { field: "mailWhenOrdered", title: "tellOrdered", hint: "tellOrderedHint" },
  { field: "mailWhenShipped", title: "tellShipped", hint: "tellShippedHint" },
  { field: "smsWhenShipped", title: "textShipped", hint: "textShippedHint" },
  { field: "mailWhenCancelled", title: "tellCancelled", hint: "tellCancelledHint" },
  { field: "mailWhenPaidBack", title: "tellPaidBack", hint: "tellPaidBackHint" },
] as const;

export type Message = (typeof MESSAGES)[number]["field"];
export type Messages = Partial<Record<Message, boolean | null>>;

/** Whether the server refused to turn this on as it has no mail server or no SMS provider. */
export const cannotSend = (failure: unknown, field: Message) =>
  failure instanceof ApiError && failure.fieldErrors?.[field] !== undefined;

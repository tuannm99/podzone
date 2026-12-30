import {
  errorReason,
  updateRecord,
  useInvalidateRecords,
  useRecord,
  type ApiRecord,
} from "@metap/platform-ui";
import { Checkbox, SectionCard, toast } from "@metap/ui";
import { useState } from "react";
import { useText } from "../useText";
import { cannotSend, MESSAGES, type Message, type Messages } from "./messages";

/** What the buyers of a store hear from it. Each is turned on and off here at once. */
export function BuyerMessages({ store: id }: { store: string }) {
  const { data: store } = useRecord<Messages>("pod.stores", id);
  if (!store) return null;
  return <Choices store={store} />;
}

function Choices({ store }: { store: ApiRecord<Messages> }) {
  const text = useText();
  const invalidateRecords = useInvalidateRecords();
  // The answer to the last change, until the page has read the store again.
  const [saved, setSaved] = useState(store);
  const [busy, setBusy] = useState<Message>();
  const [problem, setProblem] = useState<{ field: Message; why: string }>();
  const { version, data } = saved.version > store.version ? saved : store;

  async function turn(field: Message, on: boolean) {
    setBusy(field);
    setProblem(undefined);
    try {
      const { data: changed } = await updateRecord<Messages>("pod.stores", store.id, version, {
        [field]: on,
      });
      setSaved(changed);
      toast(text("saved"));
    } catch (failure) {
      const why = cannotSend(failure, field)
        ? text(field === "smsWhenShipped" ? "noTextsHere" : "noMailsHere")
        : (errorReason(failure) ?? text("failed"));
      setProblem({ field, why });
    }
    // Also after a refusal: somebody else may have changed the store.
    invalidateRecords();
    setBusy(undefined);
  }

  return (
    <SectionCard title={text("buyerMessages")} description={text("buyerMessagesHint")}>
      <ul className="flex flex-col gap-4">
        {MESSAGES.map(({ field, title, hint }) => (
          <li key={field}>
            <Checkbox
              label={text(title)}
              checked={busy === field ? !data[field] : Boolean(data[field])}
              disabled={busy !== undefined || !store.capabilities.canUpdate}
              onCheckedChange={(on) => void turn(field, on)}
            />
            <p className="ml-7 mt-0.5 text-sm text-muted-foreground">{text(hint)}</p>
            {problem?.field === field ? (
              <p role="alert" className="ml-7 mt-0.5 text-sm text-destructive">
                {problem.why}
              </p>
            ) : null}
          </li>
        ))}
      </ul>
    </SectionCard>
  );
}

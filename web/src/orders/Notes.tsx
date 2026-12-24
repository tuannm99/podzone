import {
  ApiError,
  createRecord,
  formatDateTime,
  useCanAccessEntity,
  useInvalidateRecords,
  useLocale,
  useRecords,
  useTenantUsers,
  type ApiRecord,
} from "@metap/platform-ui";
import { Alert, Button, SectionCard, Textarea } from "@metap/ui";
import { useState } from "react";
import { useText } from "../useText";

const NOTES = "pod.order_notes";

/** What people wrote about an order. Only those who work on orders may read it. */
export function Notes({ order }: { order: ApiRecord }) {
  const text = useText();
  const { locale } = useLocale();
  const mayRead = useCanAccessEntity(NOTES);
  const mayWrite = useCanAccessEntity(NOTES, "create");
  const people = useTenantUsers(mayRead);
  const { data: notes = [] } = useRecords<{ text: string }>(
    NOTES,
    { orderId: order.id },
    100,
    mayRead,
    { sort: "-createdAt" },
  );
  if (!mayRead) return null;
  const nameOf = (id?: string) => people.find((person) => person.id === id)?.email;
  return (
    <SectionCard title={text("notes")}>
      <div className="flex flex-col gap-4">
        {mayWrite ? <NewNote order={order} /> : null}
        {notes.length === 0 ? (
          <p className="text-sm text-muted-foreground">{text("noNotes")}</p>
        ) : (
          <ul className="flex flex-col divide-y divide-border">
            {notes.map((note) => (
              <li key={note.id} className="py-3 text-sm">
                <p className="text-xs text-muted-foreground">
                  {[nameOf(note.createdBy), formatDateTime(note.createdAt, locale)]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
                <p className="mt-1 whitespace-pre-line break-words">{note.data.text}</p>
              </li>
            ))}
          </ul>
        )}
      </div>
    </SectionCard>
  );
}

function NewNote({ order }: { order: ApiRecord }) {
  const text = useText();
  const invalidateRecords = useInvalidateRecords();
  const [written, setWritten] = useState("");
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);

  async function add() {
    setBusy(true);
    setError(null);
    try {
      await createRecord(NOTES, {
        storeId: order.data.storeId,
        orderId: order.id,
        text: written.trim(),
      });
      setWritten("");
      invalidateRecords();
    } catch (failure) {
      setError(failure);
    }
    setBusy(false);
  }

  return (
    <form
      className="flex flex-col items-end gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        void add();
      }}
    >
      {error ? (
        <Alert variant="destructive" className="w-full">
          {error instanceof ApiError ? error.message : text("failed")}
        </Alert>
      ) : null}
      <div className="w-full">
        <Textarea
          aria-label={text("writeNote")}
          placeholder={text("writeNote")}
          maxLength={2000}
          value={written}
          onChange={(event) => setWritten(event.currentTarget.value)}
        />
      </div>
      <Button type="submit" size="sm" loading={busy} disabled={written.trim() === ""}>
        {text("addNote")}
      </Button>
    </form>
  );
}

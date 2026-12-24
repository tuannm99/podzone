import { useAsyncAction, useInvalidateRecords, useNavigationAdapter } from "@metap/platform-ui";
import { SectionCard } from "@metap/ui";
import { useState } from "react";
import { reasonOf } from "./reason";
import { useText } from "./useText";

/** One change for each of many records, and a list of how they ended. */

export const ID = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

export const nameOf = (work: { title: string; customerName: string }) =>
  `${work.title} · ${work.customerName}`;

/** How one of many changes ended. */
export type Result = { id: string; name: string; message: string; failed: boolean };

export function useMany() {
  const text = useText();
  const { busy, run } = useAsyncAction();
  const invalidateRecords = useInvalidateRecords();
  const [results, setResults] = useState<Result[]>([]);

  /** Changes one after the other, as two changes of an order wait for each other anyway. */
  const each = async <T extends { id: string }>(
    items: T[],
    change: (item: T) => Promise<string | { id: string; message: string } | undefined>,
    label: (item: T) => string,
  ) => {
    const ended: Result[] = [];
    for (const item of items) {
      const result = { id: item.id, name: label(item) };
      try {
        const answer = await change(item);
        // A change that made a record names it, for the link in the list.
        const made = typeof answer === "object" ? answer : { message: answer ?? text("done") };
        ended.push({ ...result, ...made, failed: false });
      } catch (failure) {
        ended.push({ ...result, message: reasonOf(failure) ?? text("failed"), failed: true });
      }
      setResults([...ended]);
    }
    invalidateRecords();
  };

  return { busy, run, each, results, clear: () => setResults([]) };
}

/** What happened to each of many. Those that were refused come first. */
export function Results({ entity, results }: { entity: string; results: Result[] }) {
  const text = useText();
  const nav = useNavigationAdapter();
  if (results.length === 0) return null;
  const failed = results.filter((one) => one.failed);
  return (
    <SectionCard title={text("results")}>
      <ul role="status" className="flex flex-col divide-y divide-border text-sm">
        {[...failed, ...results.filter((one) => !one.failed)].map((one) => (
          <li key={one.id} className="flex items-center justify-between gap-4 py-2">
            {ID.test(one.id) ? (
              <nav.Link to={nav.toRecordDetail(entity, one.id)} className="hover:underline">
                {one.name}
              </nav.Link>
            ) : (
              one.name
            )}
            <span className={one.failed ? "text-destructive" : "text-muted-foreground"}>
              {one.message}
            </span>
          </li>
        ))}
      </ul>
    </SectionCard>
  );
}

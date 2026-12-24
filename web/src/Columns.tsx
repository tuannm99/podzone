import { useState } from "react";

/** A column of a chart: `name` says what it is, and `shown` is its value as a person reads it. */
export type Column = { key: string; name: string; value: number; shown: string };

/** Values over time. A column shows its name and value when it is pointed at or focused. */
export function Columns({
  columns,
  label,
  format,
}: {
  columns: Column[];
  label: string;
  format: (value: number) => string;
}) {
  const [shown, setShown] = useState<number | null>(null);
  const most = Math.max(1, ...columns.map((column) => column.value));
  const current = shown === null ? undefined : columns[shown];
  return (
    <figure aria-label={label}>
      <p className="h-5 text-right text-xs tabular-nums text-muted-foreground">
        {current ? `${current.name}: ${current.shown}` : null}
      </p>
      <div className="flex gap-2">
        <div className="flex h-36 min-w-6 flex-col justify-between text-right text-xs tabular-nums text-muted-foreground">
          <span>{format(most)}</span>
          <span>{format(0)}</span>
        </div>
        <div className="flex-1">
          <ol
            className="flex h-36 items-end border-b border-border"
            onMouseLeave={() => setShown(null)}
          >
            {columns.map((column, index) => (
              <li key={column.key} className="h-full flex-1">
                <button
                  type="button"
                  aria-label={`${column.name}: ${column.shown}`}
                  className="flex h-full w-full items-end justify-center px-px focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
                  onMouseEnter={() => setShown(index)}
                  onFocus={() => setShown(index)}
                  onBlur={() => setShown(null)}
                >
                  <span
                    className={`block w-full max-w-10 rounded-t bg-[hsl(var(--chart-1))] ${
                      shown === null || shown === index ? "" : "opacity-50"
                    }`}
                    style={{ height: `${(Math.max(0, column.value) / most) * 100}%` }}
                  />
                </button>
              </li>
            ))}
          </ol>
          <div className="mt-1 flex justify-between text-xs text-muted-foreground">
            <span>{columns[0]?.name}</span>
            <span>{columns.length > 1 ? columns.at(-1)?.name : null}</span>
          </div>
        </div>
      </div>
    </figure>
  );
}

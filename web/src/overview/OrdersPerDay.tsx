import { useState } from "react";
import type { Day } from "./figures";

/** Orders of each day as columns. A column shows its day and number when it is pointed at or focused. */
export function OrdersPerDay({
  days,
  label,
  locale,
}: {
  days: Day[];
  label: string;
  locale: string;
}) {
  const [shown, setShown] = useState<number | null>(null);
  const most = Math.max(1, ...days.map((day) => day.orders));
  const nameOf = (day: string) =>
    new Date(`${day}T00:00:00Z`).toLocaleDateString(locale, {
      day: "numeric",
      month: "short",
      timeZone: "UTC",
    });
  const current = shown === null ? undefined : days[shown];
  return (
    <figure aria-label={label}>
      <p className="h-5 text-right text-xs tabular-nums text-muted-foreground">
        {current ? `${nameOf(current.day)}: ${current.orders}` : null}
      </p>
      <div className="flex gap-2">
        <div className="flex h-36 w-6 flex-col justify-between text-right text-xs tabular-nums text-muted-foreground">
          <span>{most}</span>
          <span>0</span>
        </div>
        <ol
          className="flex h-36 flex-1 items-end border-b border-border"
          onMouseLeave={() => setShown(null)}
        >
          {days.map((day, index) => (
            <li key={day.day} className="h-full flex-1">
              <button
                type="button"
                aria-label={`${nameOf(day.day)}: ${day.orders}`}
                className="flex h-full w-full items-end justify-center px-px focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
                onMouseEnter={() => setShown(index)}
                onFocus={() => setShown(index)}
                onBlur={() => setShown(null)}
              >
                <span
                  className={`block w-full max-w-6 rounded-t bg-[hsl(var(--chart-1))] ${
                    shown === null || shown === index ? "" : "opacity-50"
                  }`}
                  style={{ height: `${(day.orders / most) * 100}%` }}
                />
              </button>
            </li>
          ))}
        </ol>
      </div>
      <div className="ml-8 mt-1 flex justify-between text-xs text-muted-foreground">
        <span>{days[0] ? nameOf(days[0].day) : null}</span>
        <span>{days.length > 0 ? nameOf(days[days.length - 1]!.day) : null}</span>
      </div>
    </figure>
  );
}

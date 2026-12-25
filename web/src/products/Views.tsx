import { invokeAction, useLocale } from "@metap/platform-ui";
import { SectionCard } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useText } from "../useText";

type Answer = { today: number; week: number; month: number };

/** How often buyers opened the product. Shows nothing until somebody did. */
export function Views({ product }: { product: string }) {
  const text = useText();
  const { locale } = useLocale();
  const { data } = useQuery({
    queryKey: ["views", product],
    queryFn: () => invokeAction<Answer>("pod.products", "views", { id: product }),
  });
  if (!data?.month) return null;
  const counts = [
    ["viewsToday", data.today],
    ["viewsWeek", data.week],
    ["viewsMonth", data.month],
  ] as const;
  return (
    <SectionCard title={text("views")} description={text("viewsHint")}>
      <dl className="grid grid-cols-3 gap-4">
        {counts.map(([label, count]) => (
          <div key={label}>
            <dt className="text-xs text-muted-foreground">{text(label)}</dt>
            <dd className="mt-0.5 text-lg font-semibold tabular-nums">
              {count.toLocaleString(locale)}
            </dd>
          </div>
        ))}
      </dl>
    </SectionCard>
  );
}

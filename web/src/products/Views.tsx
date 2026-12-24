import { invokeAction, useLocale } from "@metap/platform-ui";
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
    <p className="mb-4 flex flex-wrap gap-x-4 gap-y-1 text-sm" title={text("viewsHint")}>
      <span className="text-muted-foreground">{text("views")}</span>
      {counts.map(([label, count]) => (
        <span key={label}>
          {text(label)} <strong>{count.toLocaleString(locale)}</strong>
        </span>
      ))}
    </p>
  );
}

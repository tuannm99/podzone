import { useRecord } from "@metap/platform-ui";
import { buttonVariants, SectionCard } from "@metap/ui";
import { Link } from "react-router-dom";
import { useText } from "../useText";

/** Says on the page of a store whether everybody can see its products, and where. */
export function ShopLink({ store }: { store: string }) {
  const text = useText();
  const { data } = useRecord<{ shopAddress?: string | null; status: string }>("pod.stores", store);
  if (!data) return null;
  const { shopAddress, status } = data.data;
  const open = shopAddress && status === "active";
  return (
    <SectionCard title={text("publicShop")}>
      <p className="text-sm text-muted-foreground">
        {text(open ? "shopOpen" : shopAddress ? "shopWaits" : "shopClosed")}
      </p>
      {open ? (
        <Link
          to={`/shop/${shopAddress}`}
          target="_blank"
          title={`${window.location.origin}/shop/${shopAddress}`}
          className={buttonVariants({ variant: "outline", size: "sm", className: "mt-3" })}
        >
          {text("openShop")}
        </Link>
      ) : null}
    </SectionCard>
  );
}

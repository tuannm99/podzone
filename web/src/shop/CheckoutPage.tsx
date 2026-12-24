import { apiFetch, useLocale } from "@metap/platform-ui";
import { Alert, Button, SectionCard } from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Link, Navigate, useParams } from "react-router-dom";
import { Loading } from "../Loading";
import { formatMoney } from "../orders/money";
import { reasonOf } from "../reason";
import { useText } from "../useText";
import { saveCart } from "./cart";
import { Closed, Frame, useTitle } from "./public";

type Checkout = {
  status: "open" | "paid" | "placed" | "ended";
  /** Empty when the shop is closed. */
  shop: string;
  currency: string;
  total: string;
};

/** Where the payment sends the buyer back to. It waits for the order and then shows that. */
export function CheckoutPage() {
  const text = useText();
  const { locale } = useLocale();
  const { key = "" } = useParams();
  const path = `/public/checkouts/${encodeURIComponent(key)}`;
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const { data: checkout, error: failure } = useQuery({
    queryKey: ["checkout", key],
    queryFn: async () => (await apiFetch<{ data: Checkout }>(path)).data,
    staleTime: 0,
    // The order follows the payment within seconds. It may take longer when many buy at once.
    refetchInterval: ({ state }) =>
      state.data?.status === "paid" ? (state.dataUpdateCount < 20 ? 1000 : 5000) : false,
  });
  const bought = checkout?.status === "paid" || checkout?.status === "placed";
  const shop = checkout?.shop;
  useEffect(() => {
    if (bought && shop) saveCart(shop, []);
  }, [bought, shop]);
  useTitle(text("yourOrder"));
  if (failure && !checkout) return <Closed error={failure} unknown={text("noOrder")} />;
  if (!checkout) return <Loading />;
  if (checkout.status === "placed") return <Navigate to={`/order/${key}`} replace />;

  async function pay() {
    setBusy(true);
    setError(null);
    try {
      const { data } = await apiFetch<{ data: { paymentUrl: string } }>(`${path}/payment`, {
        method: "POST",
      });
      window.location.assign(data.paymentUrl);
    } catch (reason) {
      setError(reason);
      setBusy(false);
    }
  }

  const title = { open: "notPaid", paid: "paymentArrived", ended: "checkoutEnded" } as const;
  const hint = {
    open: "notPaidHint",
    paid: "paymentArrivedHint",
    ended: "checkoutEndedHint",
  } as const;
  return (
    <Frame narrow>
      <SectionCard title={text(title[checkout.status])}>
        <div className="flex flex-col gap-4" aria-live="polite">
          <p className="text-muted-foreground">{text(hint[checkout.status])}</p>
          <p className="text-xl font-semibold tabular-nums">
            {formatMoney(checkout.total, checkout.currency, locale)}
          </p>
          {error ? <Alert variant="destructive">{reasonOf(error) ?? text("failed")}</Alert> : null}
          {checkout.status === "open" ? (
            <Button
              className="self-start"
              loading={busy}
              disabled={busy}
              onClick={() => void pay()}
            >
              {text("payNow")}
            </Button>
          ) : null}
          {shop && checkout.status !== "paid" ? (
            <Link to={`/shop/${shop}`} className="text-sm hover:underline">
              ← {text("backToShop")}
            </Link>
          ) : null}
        </div>
      </SectionCard>
    </Frame>
  );
}

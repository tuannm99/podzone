import {
  updateRecord,
  useInvalidateRecords,
  useLocale,
  useRecord,
  type ApiRecord,
  formatAmount,
  errorReason,
} from "@metap/platform-ui";
import { Alert, Button, Input, SectionCard, Select, toast } from "@metap/ui";
import { useState } from "react";
import { countryName } from "../orders/draft";
import { useText } from "../useText";

/** As in internal/podzone/domain/money. */
const CURRENCIES = ["USD", "EUR", "GBP", "CAD", "AUD", "NZD", "SGD", "JPY", "VND"];

type Price = { region: string; currency: string; price: string };
type Store = { shippingPrices?: { region: string; currency: string; price: number | string }[] };

/** What buyers pay for shipping. A store without any price only shows its products. */
export function ShippingPrices({ store: id }: { store: string }) {
  const { data: store } = useRecord<Store>("pod.stores", id);
  if (!store) return null;
  // Other prices start the form afresh. Another change of the store keeps what somebody types here.
  return <Prices key={JSON.stringify(store.data.shippingPrices)} store={store} />;
}

function Prices({ store }: { store: ApiRecord<Store> }) {
  const text = useText();
  const { locale } = useLocale();
  const invalidateRecords = useInvalidateRecords();
  const kept = store.data.shippingPrices ?? [];
  const [prices, setPrices] = useState<Price[]>();
  const [error, setError] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const nameOf = (region: string) => {
    if (region === "worldwide") return text("worldwide");
    if (region === "eu") return text("europeanUnion");
    return countryName(region === "uk" ? "GB" : region.toUpperCase(), locale);
  };

  async function save(form: Price[]) {
    setBusy(true);
    setError(null);
    try {
      await updateRecord("pod.stores", store.id, store.version, {
        shippingPrices: form.map((one) => ({ ...one, price: one.price.trim() })),
      });
      toast(text("saved"));
      setPrices(undefined);
      invalidateRecords();
    } catch (failure) {
      setError(failure);
    }
    setBusy(false);
  }

  const change = (index: number, part: Partial<Price>) =>
    setPrices((before) => before?.map((one, at) => (at === index ? { ...one, ...part } : one)));
  return (
    <SectionCard
      title={text("shippingPrices")}
      description={text("shippingPricesHint")}
      actions={
        store.capabilities.canUpdate && !prices ? (
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              setPrices(
                kept.length > 0
                  ? kept.map((one) => ({ ...one, price: String(one.price) }))
                  : [{ region: "worldwide", currency: "USD", price: "" }],
              )
            }
          >
            {text(kept.length > 0 ? "edit" : "startSelling")}
          </Button>
        ) : null
      }
    >
      {prices ? (
        <form
          className="flex flex-col gap-3"
          onSubmit={(event) => {
            event.preventDefault();
            void save(prices);
          }}
        >
          {prices.map((one, index) => (
            <div key={index} className="flex flex-wrap items-end gap-3">
              <Input
                label={text("shipsTo")}
                placeholder="us, eu, uk, worldwide"
                required
                value={one.region}
                onChange={(event) => change(index, { region: event.currentTarget.value })}
              />
              <Input
                label={text("price")}
                inputMode="decimal"
                required
                value={one.price}
                onChange={(event) => change(index, { price: event.currentTarget.value })}
              />
              <Select
                aria-label={text("currency")}
                options={CURRENCIES.map((value) => ({ value, label: value }))}
                value={one.currency}
                onValueChange={(currency) => currency && change(index, { currency })}
              />
              <Button
                type="button"
                variant="ghost"
                onClick={() => setPrices(prices.filter((_, at) => at !== index))}
              >
                {text("remove")}
              </Button>
            </div>
          ))}
          {error ? (
            <Alert variant="destructive">{errorReason(error) ?? text("failed")}</Alert>
          ) : null}
          <div className="flex gap-2">
            <Button type="submit" loading={busy} disabled={busy}>
              {text("save")}
            </Button>
            <Button
              type="button"
              variant="outline"
              onClick={() =>
                setPrices([
                  ...prices,
                  { region: "", currency: prices.at(-1)?.currency ?? "USD", price: "" },
                ])
              }
            >
              {text("addPrice")}
            </Button>
            <Button type="button" variant="ghost" onClick={() => setPrices(undefined)}>
              {text("cancel")}
            </Button>
          </div>
        </form>
      ) : kept.length > 0 ? (
        <ul className="flex flex-wrap gap-x-6 gap-y-1 text-sm">
          {kept.map((one) => (
            <li key={one.region + one.currency}>
              {nameOf(one.region)}: {formatAmount(one.price, locale, one.currency)}
            </li>
          ))}
        </ul>
      ) : (
        <p className="text-sm text-muted-foreground">{text("sellsNothing")}</p>
      )}
    </SectionCard>
  );
}

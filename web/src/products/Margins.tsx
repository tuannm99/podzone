import {
  ApiErrorMessage,
  invokeAction,
  useCanAccessEntity,
  useEntityLabels,
  useLocale,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  SectionCard,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@metap/ui";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Loading } from "../Loading";
import { formatMoney, type Amount } from "../orders/money";
import { CountryPicker } from "../orders/PlaceOrderPage";
import { useText } from "../useText";
import { nameOfPair } from "./variants";

const PRODUCTS = "pod.products";
const COUNTRY = "podzone.margins.country";

type Answer = {
  currency: string;
  variants: {
    variantId: string;
    partner: string | null;
    fulfillmentCost: Amount;
    shippingCost: Amount;
    margin: Amount;
    blockCode: string | null;
  }[];
};
type Variant = {
  sku: string;
  color?: string | null;
  size?: string | null;
  retailPrice?: Amount;
};

/** What each variant would earn with the partners of today. The server chooses the partner, as for an order. */
export function Margins({
  product,
  variants,
}: {
  product: string;
  variants: ApiRecord<Variant>[];
}) {
  const text = useText();
  const { locale } = useLocale();
  const { fieldLabel, valueLabel } = useEntityLabels("pod.fulfillments");
  const mayReadPartners = useCanAccessEntity("pod.partners", "read");
  const [country, setCountry] = useState(() => localStorage.getItem(COUNTRY) ?? "US");
  const { data, error } = useQuery({
    // Under "records", so that a saved price counts at once.
    queryKey: ["records", PRODUCTS, "margins", product, country],
    enabled: mayReadPartners,
    queryFn: () => invokeAction<Answer>(PRODUCTS, "margins", { id: product, input: { country } }),
  });
  if (!mayReadPartners) return null;

  const money = (amount: Amount) => formatMoney(amount, data?.currency ?? "USD", locale);
  const variantOf = (id: string) => variants.find((one) => one.id === id)?.data;
  return (
    <SectionCard title={text("expectedMargins")}>
      <div className="mb-4 flex flex-wrap items-end justify-between gap-4">
        <p className="max-w-xl text-sm text-muted-foreground">{text("expectedMarginsHint")}</p>
        <div className="w-full sm:w-64">
          <CountryPicker
            label={text("buyerCountry")}
            value={country}
            onChange={(code) => {
              if (!code) return;
              localStorage.setItem(COUNTRY, code);
              setCountry(code);
            }}
          />
        </div>
      </div>
      {error ? <ApiErrorMessage error={error} /> : null}
      {!data && !error ? <Loading /> : null}
      {data ? (
        <div className="overflow-x-auto">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>SKU</TableHead>
                <TableHead>{text("variant")}</TableHead>
                <TableHead>{text("partner")}</TableHead>
                <TableHead className="text-right">{text("price")}</TableHead>
                <TableHead className="text-right">
                  {fieldLabel("fulfillmentCost", "Fulfillment cost")}
                </TableHead>
                <TableHead className="text-right">
                  {fieldLabel("shippingCost", "Shipping cost")}
                </TableHead>
                <TableHead className="text-right">{fieldLabel("margin", "Margin")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {data.variants.map((one) => {
                const variant = variantOf(one.variantId);
                if (!variant) return null;
                const pair = { color: variant.color ?? "", size: variant.size ?? "" };
                const price = Number(variant.retailPrice ?? NaN);
                const known = one.margin !== null && one.margin !== undefined;
                const loss = known && Number(one.margin) < 0;
                return (
                  <TableRow key={one.variantId}>
                    <TableCell className="font-medium">{variant.sku}</TableCell>
                    <TableCell>{nameOfPair(pair) || "—"}</TableCell>
                    {one.blockCode ? (
                      <TableCell colSpan={5} className="text-muted-foreground">
                        {valueLabel("blockCode", one.blockCode)}
                      </TableCell>
                    ) : (
                      <>
                        <TableCell>{one.partner}</TableCell>
                        <TableCell className="text-right">{money(variant.retailPrice)}</TableCell>
                        <TableCell className="text-right">{money(one.fulfillmentCost)}</TableCell>
                        <TableCell className="text-right">{money(one.shippingCost)}</TableCell>
                        <TableCell
                          className={`text-right font-medium ${loss ? "text-destructive" : ""}`}
                        >
                          {money(one.margin)}
                          {known ? null : (
                            <span className="block text-xs font-normal text-muted-foreground">
                              {text(price >= 0 ? "marginUnknown" : "problemNoPrice")}
                            </span>
                          )}
                          {known && price > 0 ? (
                            <span className="block text-xs font-normal text-muted-foreground">
                              {(Number(one.margin) / price).toLocaleString(locale, {
                                style: "percent",
                                maximumFractionDigits: 1,
                              })}
                            </span>
                          ) : null}
                        </TableCell>
                      </>
                    )}
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      ) : null}
    </SectionCard>
  );
}

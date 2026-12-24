import {
  FieldValue,
  useEntity,
  useEntityLabels,
  useLocale,
  useNavigationAdapter,
  useRecords,
  type ApiRecord,
} from "@metap/platform-ui";
import {
  Button,
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@metap/ui";
import { useState, type ReactNode } from "react";
import { DesignImages } from "../designs/images";
import { useText } from "../useText";
import { formatMoney, type Amount } from "./money";

/** Fields of a record as pairs of label and value. An amount is in the currency of the record. */
export function Facts({
  entity: name,
  record,
  fields,
  custom = {},
}: {
  entity: string;
  record: ApiRecord;
  fields: string[];
  custom?: Record<string, ReactNode>;
}) {
  const { data: entity } = useEntity(name);
  const { fieldLabel } = useEntityLabels(name);
  const { locale } = useLocale();
  const currency = String(record.data.currency ?? "USD");
  return (
    <dl className="grid grid-cols-1 gap-x-8 gap-y-4 sm:grid-cols-2">
      {fields.map((fieldName) => {
        const field = entity?.fields.find((one) => one.name === fieldName);
        if (!field) return null;
        const value = record.data[fieldName];
        return (
          <div key={fieldName}>
            <dt className="text-xs text-muted-foreground">{fieldLabel(fieldName, field.label)}</dt>
            <dd className="mt-1 whitespace-pre-line break-words text-sm">
              {custom[fieldName] ??
                (field.kind === "money" ? (
                  formatMoney(value as Amount, currency, locale)
                ) : (
                  <FieldValue
                    field={field}
                    value={value}
                    entityName={name}
                    fieldDisplayHints={entity?.fieldDisplayHints}
                  />
                ))}
            </dd>
          </div>
        );
      })}
    </dl>
  );
}

/** One value of a record, as a list shows it. */
export function Value({
  entity: name,
  record,
  field: fieldName,
}: {
  entity: string;
  record: ApiRecord;
  field: string;
}) {
  const { data: entity } = useEntity(name);
  const field = entity?.fields.find((one) => one.name === fieldName);
  if (!field) return null;
  return (
    <FieldValue
      field={field}
      value={record.data[fieldName]}
      relatedDisplay={record.relatedDisplay}
      entityName={name}
      fieldDisplayHints={entity?.fieldDisplayHints}
    />
  );
}

type Line = {
  title: string;
  sku: string;
  color?: string | null;
  size?: string | null;
  quantity: number;
  unitPrice: Amount;
  discount: Amount;
  /** The design that was approved when the order came in. */
  revisionId?: string | null;
};

/** The lines of an order, or those of one fulfillment. */
export function Lines({ by, id, currency }: { by: string; id: string; currency: string }) {
  const text = useText();
  const { fieldLabel } = useEntityLabels("pod.order_lines");
  const { locale } = useLocale();
  const { data: lines = [] } = useRecords<Line>("pod.order_lines", { [by]: id }, 100, true, {
    sort: "position",
  });
  const money = (amount: Amount) => formatMoney(amount, currency, locale);
  return (
    <div className="overflow-x-auto">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{fieldLabel("title", "Product")}</TableHead>
            <TableHead>{fieldLabel("sku", "SKU")}</TableHead>
            <TableHead className="text-right">{fieldLabel("quantity", "Quantity")}</TableHead>
            <TableHead className="text-right">{fieldLabel("unitPrice", "Price")}</TableHead>
            <TableHead className="text-right">{fieldLabel("discount", "Discount")}</TableHead>
            <TableHead className="text-right">{text("sum")}</TableHead>
            <TableHead>{text("design")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {lines.map(({ id: line, data }) => (
            <TableRow key={line}>
              <TableCell>
                {data.title}
                <span className="block text-xs text-muted-foreground">
                  {[data.color, data.size].filter(Boolean).join(" / ")}
                </span>
              </TableCell>
              <TableCell>{data.sku}</TableCell>
              <TableCell className="text-right">{data.quantity}</TableCell>
              <TableCell className="text-right">{money(data.unitPrice)}</TableCell>
              <TableCell className="text-right">{money(data.discount)}</TableCell>
              <TableCell className="text-right">
                {money(data.quantity * Number(data.unitPrice) - Number(data.discount))}
              </TableCell>
              <TableCell>
                <LineDesign line={data} />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

/** Opens what to print for a line. */
function LineDesign({ line }: { line: Line }) {
  const text = useText();
  const [open, setOpen] = useState(false);
  if (!line.revisionId) return <>—</>;
  return (
    <>
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        {text("printThis")}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent
          aria-describedby={undefined}
          className="max-h-[90vh] max-w-3xl overflow-y-auto"
        >
          <DialogHeader>
            <DialogTitle>
              {[line.title, line.color, line.size].filter(Boolean).join(" / ")}
            </DialogTitle>
          </DialogHeader>
          <div className="pt-2">
            <DesignImages revision={line.revisionId} color={line.color} />
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}

export function BackLink({ to, children }: { to: string; children: ReactNode }) {
  const { Link } = useNavigationAdapter();
  return (
    <Link to={to} className="text-sm text-muted-foreground hover:text-foreground">
      ← {children}
    </Link>
  );
}

export type PartnerOption = {
  partnerId: string;
  partner: string;
  eligible: boolean;
  /** A block code, and what it is about. Both are null when the partner can do it. */
  problem: string | null;
  detail: string | null;
  slaDays: number;
  routingPriority: number;
  fulfillmentCost: Amount;
  shippingCost: Amount;
  margin: Amount;
};

const PROBLEMS: Record<string, "makesNo" | "shipsNotTo" | "isInactive"> = {
  unsupported_product: "makesNo",
  unsupported_region: "shipsNotTo",
  inactive_partner: "isInactive",
};

/** Partners side by side: what each costs, and why one cannot do it. */
export function PartnerOptions({
  options,
  currency,
  action,
}: {
  options: PartnerOption[];
  currency: string;
  action?: (option: PartnerOption) => ReactNode;
}) {
  const text = useText();
  const { fieldLabel } = useEntityLabels("pod.fulfillments");
  const { locale } = useLocale();
  if (options.length === 0) {
    return <p className="text-sm text-muted-foreground">{text("noPartner")}</p>;
  }
  return (
    <ul className="flex flex-col divide-y divide-border">
      {options.map((option) => (
        <li key={option.partnerId} className="flex items-start justify-between gap-3 py-3 text-sm">
          <div className={option.eligible ? "" : "text-muted-foreground"}>
            <p className="font-medium">{option.partner}</p>
            <p className="text-xs text-muted-foreground">
              {option.problem
                ? text(PROBLEMS[option.problem] ?? "cannotMake", { detail: option.detail ?? "" })
                : text("promises", {
                    days: String(option.slaDays),
                    priority: String(option.routingPriority),
                  })}
            </p>
            {option.eligible ? (
              <p className="mt-1 text-xs">
                {fieldLabel("fulfillmentCost", "Fulfillment cost")}{" "}
                {formatMoney(option.fulfillmentCost, currency, locale)} ·{" "}
                {fieldLabel("shippingCost", "Shipping cost")}{" "}
                {formatMoney(option.shippingCost, currency, locale)} ·{" "}
                {fieldLabel("margin", "Margin")} {formatMoney(option.margin, currency, locale)}
              </p>
            ) : null}
          </div>
          {action?.(option)}
        </li>
      ))}
    </ul>
  );
}

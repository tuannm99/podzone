import {
  ApiErrorMessage,
  formatDateTime,
  invokeAction,
  useInvalidateRecords,
  useLocale,
  useNavigationAdapter,
  useRecord,
} from "@metap/platform-ui";
import { Alert, Button, buttonVariants, PageHeader, SectionCard } from "@metap/ui";
import { useState } from "react";
import { Loading } from "../Loading";
import { reasonOf } from "../reason";
import { useText } from "../useText";
import { BackLink, Facts, Value } from "./parts";

export const CHECKOUTS = "pod.checkouts";

/** What a buyer ordered in the shop. People look at it when a paid one did not become an order. */
export function CheckoutRecordPage({ id }: { id: string }) {
  const text = useText();
  const { locale } = useLocale();
  const nav = useNavigationAdapter();
  const invalidateRecords = useInvalidateRecords();
  const [failure, setFailure] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  const { data: checkout, error } = useRecord(CHECKOUTS, id);
  if (error) return <ApiErrorMessage error={error} />;
  if (!checkout) return <Loading />;

  async function tryAgain() {
    setBusy(true);
    setFailure(null);
    try {
      await invokeAction(CHECKOUTS, "place", { id, input: {} });
      invalidateRecords();
    } catch (reason) {
      setFailure(reason);
    }
    setBusy(false);
  }

  const { status, orderId, problem } = checkout.data;
  return (
    <div className="mx-auto flex max-w-5xl flex-col gap-4 py-4">
      <BackLink to={nav.toRecordList(CHECKOUTS)}>{text("checkouts")}</BackLink>
      <PageHeader
        className="mb-0"
        title={String(checkout.data.title)}
        description={formatDateTime(checkout.createdAt, locale)}
        actions={
          <>
            <Value entity={CHECKOUTS} record={checkout} field="status" />
            {orderId ? (
              <nav.Link
                to={nav.toRecordDetail("pod.orders", String(orderId))}
                className={buttonVariants({ variant: "outline" })}
              >
                {text("toOrder")}
              </nav.Link>
            ) : null}
            {status === "stuck" && checkout.capabilities.canUpdate ? (
              <Button loading={busy} disabled={busy} onClick={() => void tryAgain()}>
                {text("tryAgain")}
              </Button>
            ) : null}
          </>
        }
      />
      {status === "stuck" ? (
        <Alert variant="destructive">
          {text("checkoutStuck")} {String(problem ?? "")}
        </Alert>
      ) : null}
      {failure ? <Alert variant="destructive">{reasonOf(failure) ?? text("failed")}</Alert> : null}
      <SectionCard title={text("amounts")}>
        <Facts
          entity={CHECKOUTS}
          record={checkout}
          fields={["subtotal", "shipping", "total", "country", "storeId", "paidWith", "payment"]}
        />
      </SectionCard>
    </div>
  );
}

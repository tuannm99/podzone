import {
  ApiErrorMessage,
  useAggregate,
  useNavigationAdapter,
  useRecords,
  type AggregateSpec,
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
import { useText } from "../useText";
import { inTrouble } from "./figures";

const WORK = "pod.fulfillments";
const PARTNERS = "pod.partners";
const SHOWN = 5;

/** The partners that have late work or open issues now, the most first. It shows nothing when there are none. */
export function PartnersToAsk({ store, now }: { store: string | undefined; now: Date }) {
  const text = useText();
  const nav = useNavigationAdapter();
  const late: AggregateSpec = { timeField: "shipBy", until: now.toISOString() };
  // A question takes one value for each field.
  const count = (filters: Record<string, string>, spec: AggregateSpec = {}) => ({
    ...spec,
    groupBy: "partnerId",
    filters: { ...filters, storeId: store },
    limit: 500,
  });
  const queued = useAggregate(WORK, count({ status: "queued" }, late));
  const started = useAggregate(WORK, count({ status: "in_production" }, late));
  const open = useAggregate(WORK, count({ issueStatus: "open" }));
  const escalated = useAggregate(WORK, count({ issueStatus: "escalated" }));
  const partners = useRecords<{ name: string }>(PARTNERS, {}, 100);

  const error = queued.error ?? started.error ?? open.error ?? escalated.error;
  if (error) return <ApiErrorMessage error={error} />;
  const found = inTrouble(
    [...(queued.data ?? []), ...(started.data ?? [])],
    [...(open.data ?? []), ...(escalated.data ?? [])],
  ).slice(0, SHOWN);
  if (found.length === 0) return null;
  return (
    <SectionCard title={text("partnersToAsk")}>
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{text("partner")}</TableHead>
            <TableHead className="text-right">{text("late")}</TableHead>
            <TableHead className="text-right">{text("openIssues")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody className="tabular-nums">
          {found.map(({ id, late, issues }) => (
            <TableRow key={id}>
              <TableCell>
                <nav.Link
                  to={`${nav.toRecordList(WORK)}?partnerId=${id}`}
                  className="font-medium hover:underline"
                >
                  {partners.data?.find((one) => one.id === id)?.data.name ?? "…"}
                </nav.Link>
              </TableCell>
              <TableCell className="text-right">{late}</TableCell>
              <TableCell className="text-right">{issues}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </SectionCard>
  );
}

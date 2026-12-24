import {
  ApiErrorMessage,
  apiFetch,
  listRecords,
  type ApiRecord,
  type SingleResponse,
} from "@metap/platform-ui";
import { useQuery } from "@tanstack/react-query";
import { Loading } from "../Loading";
import { chunks, oneOf } from "../jql";
import { startOf, type OrderedLine, type OrderedVariant } from "./again";
import { PlaceOrderPage } from "./PlaceOrderPage";

/** The form of a new order with the buyer and the lines of one that exists. Its amounts start empty. */
export function OrderAgain({ id }: { id: string }) {
  const { data, error } = useQuery({
    queryKey: ["order-again", id],
    // The person changes the form, so it must not begin again.
    staleTime: Infinity,
    gcTime: 0,
    queryFn: async () => {
      const [order, contacts, lines] = await Promise.all([
        apiFetch<SingleResponse<Record<string, unknown>>>(`/api/pod.orders/${id}`),
        listRecords("pod.order_contacts", { filters: { orderId: id }, limit: 1 }),
        listRecords<OrderedLine>("pod.order_lines", {
          filters: { orderId: id },
          sort: "position",
          limit: 100,
        }),
      ]);
      const ids = [...new Set(lines.data.map((line) => line.data.variantId))];
      const variants: ApiRecord<OrderedVariant>[] = [];
      for (const some of chunks(ids, 50)) {
        const found = await listRecords<OrderedVariant>("pod.variants", {
          jql: oneOf("id", some),
          limit: 50,
          expand: ["productId"],
        });
        variants.push(...found.data);
      }
      return startOf(order.data.data, contacts.data[0]?.data, lines.data, variants);
    },
  });
  if (error) return <ApiErrorMessage error={error} />;
  return data ? <PlaceOrderPage start={data} /> : <Loading />;
}

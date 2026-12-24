import { useRecord } from "@metap/platform-ui";
import { Alert } from "@metap/ui";
import { Link } from "react-router-dom";
import { useText } from "../useText";

/** Says on the page of a store whether everybody can see its products, and where. */
export function ShopLink({ store }: { store: string }) {
  const text = useText();
  const { data } = useRecord<{ shopAddress?: string | null; status: string }>("pod.stores", store);
  if (!data) return null;
  const { shopAddress, status } = data.data;
  if (!shopAddress) return <Alert className="mb-4">{text("shopClosed")}</Alert>;
  if (status !== "active") return <Alert className="mb-4">{text("shopWaits")}</Alert>;
  return (
    <Alert className="mb-4">
      {text("shopOpen")}{" "}
      <Link to={`/shop/${shopAddress}`} target="_blank" className="font-medium underline">
        {`${window.location.origin}/shop/${shopAddress}`}
      </Link>
    </Alert>
  );
}

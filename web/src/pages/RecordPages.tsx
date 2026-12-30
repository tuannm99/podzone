import {
  GeneratedForm,
  GeneratedList,
  RecordWorkspace,
  useCanAccessEntity,
  useNavigationAdapter,
  useRecord,
  useRecords,
} from "@metap/platform-ui";
import { buttonVariants, EmptyState } from "@metap/ui";
import type { ComponentType, ReactNode } from "react";
import { Navigate, useParams, useSearchParams } from "react-router-dom";
import { Loading } from "../Loading";
import { ProductDesign } from "../designs/ProductDesign";
import { CheckoutRecordPage } from "../orders/CheckoutRecordPage";
import { FulfillmentPage } from "../orders/FulfillmentPage";
import { OrderAgain } from "../orders/OrderAgain";
import { OrderPage } from "../orders/OrderPage";
import { PlaceOrderPage } from "../orders/PlaceOrderPage";
import { SimilarProducts } from "../products/SimilarProducts";
import { VariantTable } from "../products/VariantTable";
import { Views } from "../products/Views";
import { BuyerMessages } from "../shop/BuyerMessages";
import { MESSAGES } from "../shop/messages";
import { ShippingPrices } from "../shop/ShippingPrices";
import { ShopLink } from "../shop/ShopLink";
import { useText } from "../useText";

/** The screens that platform-ui makes from the metadata of an entity, and those of our own. */

/** Entities that change through actions only, with the page of a record where there is one. */
const BY_ACTIONS: Record<string, ComponentType<{ id: string }> | null> = {
  "pod.orders": OrderPage,
  "pod.fulfillments": FulfillmentPage,
  "pod.checkouts": CheckoutRecordPage,
  "pod.order_lines": null,
  "pod.order_contacts": null,
  "pod.order_notes": null,
  "pod.refunds": null,
};

/** The page of a store shows them in forms of its own. */
const HIDDEN: Record<string, string[]> = {
  "pod.stores": ["shippingPrices", ...MESSAGES.map(({ field }) => field)],
};

/** What a list offers besides a new record. */
const LINKS: Record<string, ReactNode> = {
  "pod.orders": <OrderLinks />,
  "pod.products": <ProductLinks />,
  "pod.fulfillments": <WorkLinks />,
};

function useRecordParams() {
  const { entity = "", id = "" } = useParams();
  return { entity, id };
}

// The key starts a screen afresh for another entity or record.

export function RecordListPage() {
  const { entity } = useRecordParams();
  return (
    <GeneratedList
      key={entity}
      entityName={entity}
      readOnly={entity in BY_ACTIONS}
      actions={LINKS[entity]}
    />
  );
}

function WorkLinks() {
  const text = useText();
  const nav = useNavigationAdapter();
  return (
    <nav.Link to="/tracking" className={buttonVariants({ variant: "outline" })}>
      {text("trackingFile")}
    </nav.Link>
  );
}

function ProductLinks() {
  const text = useText();
  const nav = useNavigationAdapter();
  const mayImport = useCanAccessEntity("pod.products", "create");
  const mayApprove = useCanAccessEntity("pod.revisions", "update");
  const look = buttonVariants({ variant: "outline" });
  return (
    <>
      {mayApprove ? (
        <nav.Link to="/approve-designs" className={look}>
          {text("approveDesigns")}
        </nav.Link>
      ) : null}
      <nav.Link to="/export-products" className={look}>
        {text("exportProducts")}
      </nav.Link>
      {mayImport ? (
        <nav.Link to="/import-products" className={look}>
          {text("importProducts")}
        </nav.Link>
      ) : null}
    </>
  );
}

function OrderLinks() {
  const text = useText();
  const nav = useNavigationAdapter();
  const mayOrder = useCanAccessEntity("pod.orders", "create");
  const maySeeCheckouts = useCanAccessEntity("pod.checkouts");
  const checkouts = maySeeCheckouts ? (
    <nav.Link
      to={nav.toRecordList("pod.checkouts")}
      className={buttonVariants({ variant: "outline" })}
    >
      {text("checkouts")}
    </nav.Link>
  ) : null;
  if (!mayOrder) return checkouts;
  return (
    <>
      {checkouts}
      <nav.Link to="/import-orders" className={buttonVariants({ variant: "outline" })}>
        {text("importOrders")}
      </nav.Link>
      <nav.Link
        to={nav.toNewRecord("pod.orders")}
        className={buttonVariants({ variant: "default" })}
      >
        {text("newOrder")}
      </nav.Link>
    </>
  );
}

export function RecordPage() {
  const { entity, id } = useRecordParams();
  const text = useText();
  const mayMakeProducts = useCanAccessEntity("pod.products", "create");
  const Page = BY_ACTIONS[entity];
  if (Page) return <Page key={id} id={id} />;
  const extraTabs =
    entity === "pod.products"
      ? [
          { key: "prices", label: text("prices"), content: <VariantTable product={id} /> },
          { key: "design", label: text("design"), content: <ProductDesign product={id} /> },
          ...(mayMakeProducts
            ? [
                {
                  key: "similar",
                  label: text("similarProducts"),
                  content: <SimilarProducts product={id} />,
                },
              ]
            : []),
        ]
      : undefined;
  const isStore = entity === "pod.stores";
  return (
    <RecordWorkspace
      key={id}
      entityName={entity}
      id={id}
      extraTabs={extraTabs}
      hiddenFields={HIDDEN[entity]}
      overview={
        isStore ? (
          <>
            <ShippingPrices store={id} />
            <BuyerMessages store={id} />
          </>
        ) : undefined
      }
      aside={
        isStore ? (
          <ShopLink store={id} />
        ) : entity === "pod.products" ? (
          <Views product={id} />
        ) : undefined
      }
    />
  );
}

export function NewRecordPage() {
  const { entity } = useRecordParams();
  const [params] = useSearchParams();
  const nav = useNavigationAdapter();
  // A tab of a product links here with its id.
  const productId = entity === "pod.variants" ? (params.get("productId") ?? undefined) : undefined;
  const product = useRecord("pod.products", productId);
  const isProduct = entity === "pod.products";
  const stores = useRecords("pod.stores", {}, 2, isProduct);
  const text = useText();
  const mayOrder = useCanAccessEntity("pod.orders", "create");

  if (entity === "pod.orders") {
    if (!mayOrder) return <EmptyState title={text("nothingForYou")} />;
    const again = params.get("again");
    return again ? <OrderAgain key={again} id={again} /> : <PlaceOrderPage />;
  }
  if (entity in BY_ACTIONS) return <Navigate to={nav.toRecordList(entity)} replace />;
  if (product.isLoading || stores.isLoading) return <Loading />;

  let defaults: Record<string, unknown> | undefined;
  if (product.data) defaults = { productId, storeId: product.data.data.storeId };
  else if (isProduct && stores.data?.length === 1) defaults = { storeId: stores.data[0]?.id };
  return (
    <GeneratedForm
      key={entity}
      entityName={entity}
      defaults={defaults}
      hiddenFields={product.data ? ["storeId"] : HIDDEN[entity]}
      onSaved={(record) =>
        nav.navigate(
          productId
            ? `${nav.toRecordDetail("pod.products", productId)}?tab=variants`
            : nav.toRecordDetail(entity, record.id),
        )
      }
    />
  );
}

export function EditRecordPage() {
  const { entity, id } = useRecordParams();
  const nav = useNavigationAdapter();
  if (entity in BY_ACTIONS) return <Navigate to={nav.toRecordDetail(entity, id)} replace />;
  return (
    <GeneratedForm
      key={id}
      entityName={entity}
      recordId={id}
      hiddenFields={HIDDEN[entity]}
      onSaved={() => nav.navigate(nav.toRecordDetail(entity, id))}
    />
  );
}

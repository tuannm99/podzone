import { useLocale } from "@metap/platform-ui";
import { Button, buttonVariants, EmptyState, Input, NumberInput } from "@metap/ui";
import { useState } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { Loading } from "../Loading";
import { formatMoney } from "../orders/money";
import { useText } from "../useText";
import { MOST, piecesOf, put, useCart } from "./cart";
import { Closed, Frame, usePublic, useTitle, useView } from "./public";
import {
  distinct,
  inOrder,
  photosOf,
  pricesOf,
  type ShopPhoto,
  type ShopVariant,
  variantOf,
} from "./choice";

/** The pages that everybody can open, without an account: the products of a store. */

type Shop = {
  /** Whether buyers can order here. */
  sells: boolean;
  name: string;
  description: string;
  products: {
    id: string;
    title: string;
    currency: string;
    fromPrice: string;
    photo: ShopPhoto | null;
  }[];
  page: number;
  pages: number;
};

type Product = {
  sells: boolean;
  title: string;
  description: string;
  currency: string;
  variants: ShopVariant[];
  photos: ShopPhoto[];
};

export function ShopPage() {
  const text = useText();
  const { locale } = useLocale();
  const { shop = "" } = useParams();
  const [params, setParams] = useSearchParams();
  const search = params.get("search") ?? "";
  const page = params.get("page") ?? "1";
  const [typed, setTyped] = useState(search);
  const { data, error } = usePublic<Shop>(
    `/shops/${encodeURIComponent(shop)}?${new URLSearchParams({ page, search })}`,
  );
  useTitle(data?.name);
  if (error) return <Closed error={error} unknown={text("noShop")} />;
  if (!data) return <Loading />;

  const go = (to: number) => {
    setParams({ ...(search ? { search } : {}), page: String(to) });
    window.scrollTo({ top: 0 });
  };
  return (
    <Frame>
      <header className="flex flex-col gap-2">
        <div className="flex items-start justify-between gap-4">
          <h1 className="text-3xl font-semibold tracking-tight">{data.name}</h1>
          {data.sells ? <CartLink shop={shop} /> : null}
        </div>
        {data.description ? (
          <p className="max-w-3xl whitespace-pre-line text-muted-foreground">{data.description}</p>
        ) : null}
      </header>
      <form
        role="search"
        className="max-w-sm"
        onSubmit={(event) => {
          event.preventDefault();
          setParams(typed.trim() ? { search: typed.trim() } : {});
        }}
      >
        <Input
          type="search"
          aria-label={text("searchShop")}
          placeholder={text("searchShop")}
          maxLength={60}
          value={typed}
          onChange={(event) => setTyped(event.currentTarget.value)}
        />
      </form>
      {data.products.length === 0 ? <EmptyState title={text("nothingInShop")} /> : null}
      <ul className="grid grid-cols-2 gap-x-4 gap-y-8 md:grid-cols-3 lg:grid-cols-4">
        {data.products.map((product) => (
          <li key={product.id}>
            <Link to={`/shop/${shop}/${product.id}`} className="group flex flex-col gap-2">
              <Photo photo={product.photo} title={product.title} small />
              <span className="font-medium group-hover:underline">{product.title}</span>
              <span className="text-sm text-muted-foreground">
                {text("fromPrice", {
                  price: formatMoney(product.fromPrice, product.currency, locale),
                })}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {data.pages > 1 ? (
        <nav className="flex items-center justify-center gap-4 text-sm" aria-label={text("pages")}>
          <Button variant="outline" disabled={data.page <= 1} onClick={() => go(data.page - 1)}>
            {text("before")}
          </Button>
          <span className="tabular-nums">
            {data.page} / {data.pages}
          </span>
          <Button
            variant="outline"
            disabled={data.page >= data.pages}
            onClick={() => go(data.page + 1)}
          >
            {text("after")}
          </Button>
        </nav>
      ) : null}
    </Frame>
  );
}

export function ShopProductPage() {
  const text = useText();
  const { locale } = useLocale();
  const { shop = "", product: id = "" } = useParams();
  const [chosen, setChosen] = useState<string>();
  const [size, setSize] = useState<string>();
  const [shown, setShown] = useState(0);
  const path = `/shops/${encodeURIComponent(shop)}/products/${encodeURIComponent(id)}`;
  const { data: product, error, isPlaceholderData } = usePublic<Product>(path);
  useTitle(product?.title);
  useView(path, Boolean(product) && !isPlaceholderData);
  if (error) return <Closed error={error} unknown={text("noShop")} />;
  if (!product) return <Loading />;

  const colors = distinct(product.variants.map((one) => one.color));
  const color = chosen ?? colors[0] ?? "";
  const sizes = inOrder(
    distinct(product.variants.filter((one) => one.color === color).map((one) => one.size)),
  );
  const photos = photosOf(product.photos, color);
  const photo = photos[shown] ?? photos[0];
  const variant = variantOf(product.variants, color, size);
  const prices = variant ? [variant.price, variant.price] : pricesOf(product.variants, color);
  const money = (price: string) => formatMoney(price, product.currency, locale);
  return (
    <Frame>
      <div className="flex items-center justify-between gap-4">
        <Link to={`/shop/${shop}`} className="text-sm text-muted-foreground hover:underline">
          ← {text("allProducts")}
        </Link>
        {product.sells ? <CartLink shop={shop} /> : null}
      </div>
      <div className="grid grid-cols-1 gap-8 md:grid-cols-2">
        <div className="flex flex-col gap-3">
          <Photo photo={photo} title={[product.title, color].filter(Boolean).join(", ")} />
          {photos.length > 1 ? (
            <ul className="grid grid-cols-5 gap-2">
              {photos.map((one, index) => (
                <li key={one.url}>
                  <button
                    type="button"
                    aria-label={text("photoNumber", { number: String(index + 1) })}
                    aria-pressed={one === photo}
                    className={`block w-full overflow-hidden rounded-md border-2 ${one === photo ? "border-foreground" : "border-transparent"}`}
                    onClick={() => setShown(index)}
                  >
                    <Picture
                      photo={one}
                      alt=""
                      className="aspect-square w-full object-cover"
                      small
                    />
                  </button>
                </li>
              ))}
            </ul>
          ) : null}
        </div>
        <div className="flex flex-col gap-5">
          <h1 className="text-2xl font-semibold tracking-tight">{product.title}</h1>
          {prices ? (
            <p className="text-xl">
              {prices[0] === prices[1]
                ? money(prices[0]!)
                : `${money(prices[0]!)} – ${money(prices[1]!)}`}
            </p>
          ) : null}
          {colors.length > 0 ? (
            <fieldset className="flex flex-col gap-2">
              <legend className="mb-2 text-sm font-medium">{text("colors")}</legend>
              <div className="flex flex-wrap gap-2">
                {colors.map((one) => (
                  <Button
                    key={one}
                    size="sm"
                    variant={one === color ? "default" : "outline"}
                    aria-pressed={one === color}
                    onClick={() => {
                      setChosen(one);
                      setShown(0);
                    }}
                  >
                    {one}
                  </Button>
                ))}
              </div>
            </fieldset>
          ) : null}
          {product.sells && sizes.length > 0 ? (
            <fieldset>
              <legend className="mb-2 text-sm font-medium">{text("sizes")}</legend>
              <div className="flex flex-wrap gap-2">
                {sizes.map((one) => (
                  <Button
                    key={one}
                    size="sm"
                    variant={one === variant?.size ? "default" : "outline"}
                    aria-pressed={one === variant?.size}
                    onClick={() => setSize(one)}
                  >
                    {one}
                  </Button>
                ))}
              </div>
            </fieldset>
          ) : sizes.length > 0 ? (
            <div className="text-sm">
              <p className="mb-1 font-medium">{text("sizes")}</p>
              <p className="text-muted-foreground">{sizes.join(" · ")}</p>
            </div>
          ) : null}
          {product.sells ? (
            <AddToCart key={id} shop={shop} product={id} title={product.title} variant={variant} />
          ) : null}
          {product.description ? (
            <p className="whitespace-pre-line text-muted-foreground">{product.description}</p>
          ) : null}
        </div>
      </div>
    </Frame>
  );
}

function CartLink({ shop }: { shop: string }) {
  const text = useText();
  const { lines } = useCart(shop);
  return (
    <Link to={`/shop/${shop}/cart`} className={buttonVariants({ variant: "outline", size: "sm" })}>
      {text("cart")} ({piecesOf(lines)})
    </Link>
  );
}

function AddToCart(props: {
  shop: string;
  product: string;
  title: string;
  variant: ShopVariant | undefined;
}) {
  const text = useText();
  const { change } = useCart(props.shop);
  const [quantity, setQuantity] = useState(1);
  const [added, setAdded] = useState("");
  const { variant } = props;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-end gap-3">
        <div className="w-28">
          <NumberInput
            aria-label={text("quantity")}
            min={1}
            max={MOST}
            value={quantity}
            onChange={(value) => setQuantity(Math.max(1, Math.trunc(value)))}
          />
        </div>
        <Button
          disabled={!variant}
          onClick={() => {
            if (!variant) return;
            const { id: variantId, color, size } = variant;
            const { product: productId, title } = props;
            change((lines) => put(lines, { variantId, productId, title, color, size, quantity }));
            setAdded(variantId);
          }}
        >
          {text(variant ? "addToCart" : "chooseSize")}
        </Button>
      </div>
      <p role="status" className="text-sm text-muted-foreground">
        {added && added === variant?.id ? (
          <>
            {text("inCart")}{" "}
            <Link to={`/shop/${props.shop}/cart`} className="font-medium underline">
              {text("goToCart")}
            </Link>
          </>
        ) : null}
      </p>
    </div>
  );
}

function Photo(props: { photo: ShopPhoto | null | undefined; title: string; small?: boolean }) {
  const text = useText();
  return props.photo ? (
    <Picture
      photo={props.photo}
      alt={props.title}
      className="aspect-square w-full rounded-lg bg-muted object-cover"
      small={props.small}
    />
  ) : (
    <div className="flex aspect-square w-full items-center justify-center rounded-lg bg-muted text-sm text-muted-foreground">
      {text("noPhoto")}
    </div>
  );
}

type PictureProps = { photo: ShopPhoto; alt: string; className: string; small?: boolean };

function Picture({ photo, alt, className, small }: PictureProps) {
  // Photos that were made before there were small ones have the large one only.
  const [missing, setMissing] = useState("");
  const src = small && missing !== photo.smallUrl ? photo.smallUrl : photo.url;
  return (
    <img
      src={src}
      alt={alt}
      loading={small ? "lazy" : undefined}
      className={className}
      onError={() => small && setMissing(photo.smallUrl)}
    />
  );
}

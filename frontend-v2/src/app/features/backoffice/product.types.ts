import type { CollectionFieldSpec } from '../../shared/services/collection-field-spec';
import type { BadgeTone } from '../../shared/ui/badge/badge.component';
import { DEFAULT_CURRENCY, type Money } from './money';

export type ProductStatus = 'draft' | 'active' | 'archived';

export type ProductVariant = {
  id: string;
  sku: string;
  color: string;
  size: string;
  baseCost: Money | null;
  retailPrice: Money | null;
  archived: boolean;
};

export type Product = {
  id: string;
  version: number;
  title: string;
  description: string;
  productType: string;
  preferredPartnerId: string | null;
  currency: string;
  status: ProductStatus;
  approvedDesignRevisionId: string | null;
  variants: ProductVariant[];
  createdAt: string;
  updatedAt: string;
};

export const PRODUCT_FIELDS = `
  id version title description productType preferredPartnerId currency status createdAt updatedAt
  approvedDesignRevisionId
  variants {
    id sku color size archived
    baseCost { amount currency }
    retailPrice { amount currency }
  }
`;

export const PRODUCT_STATUS: Record<ProductStatus, { label: string; tone: BadgeTone }> = {
  draft: { label: 'Draft', tone: 'warning' },
  active: { label: 'Active', tone: 'success' },
  archived: { label: 'Archived', tone: 'neutral' },
};

// The fields of internal/backoffice/infrastructure/repository/catalog/collection_query.go.
export type ProductListFields = Product & { sku: string };

export const productFieldSpec: CollectionFieldSpec<ProductListFields>[] = [
  {
    field: 'status',
    label: 'Status',
    kind: 'enum',
    filterable: true,
    sortable: true,
    options: Object.entries(PRODUCT_STATUS).map(([value, { label }]) => ({ value, label })),
  },
  { field: 'productType', label: 'Type', kind: 'text', filterable: true, sortable: true },
  { field: 'title', label: 'Title', kind: 'text', filterable: true, sortable: true },
  { field: 'sku', label: 'SKU', kind: 'text', filterable: true },
  { field: 'currency', label: 'Currency', kind: 'text', filterable: true },
  { field: 'createdAt', label: 'Created', kind: 'timestamp', filterable: true, sortable: true },
  { field: 'updatedAt', label: 'Updated', kind: 'timestamp', filterable: true, sortable: true },
];

export function variantOptions(variant: { color: string; size: string }): string {
  return [variant.color, variant.size].filter(Boolean).join(' / ');
}

// ---- The form of one product. Amounts are the text of their inputs.

export type VariantDraft = {
  // Stable while the row is edited; saved variants use their id.
  key: string;
  id: string | null;
  sku: string;
  color: string;
  size: string;
  baseCost: string;
  retailPrice: string;
  archived: boolean;
};

export type ProductDraft = {
  title: string;
  description: string;
  productType: string;
  preferredPartnerId: string;
  currency: string;
  variants: VariantDraft[];
};

export function toDraft(product?: Product): ProductDraft {
  return {
    title: product?.title ?? '',
    description: product?.description ?? '',
    productType: product?.productType ?? '',
    preferredPartnerId: product?.preferredPartnerId ?? '',
    currency: product?.currency ?? DEFAULT_CURRENCY,
    variants: (product?.variants ?? []).map((variant) => ({
      key: variant.id,
      id: variant.id,
      sku: variant.sku,
      color: variant.color,
      size: variant.size,
      baseCost: variant.baseCost?.amount ?? '',
      retailPrice: variant.retailPrice?.amount ?? '',
      archived: variant.archived,
    })),
  };
}

export function toProductInput(draft: ProductDraft) {
  return {
    ...draft,
    preferredPartnerId: draft.preferredPartnerId || null,
    variants: draft.variants.map(({ key: _key, baseCost, retailPrice, ...variant }) => ({
      ...variant,
      baseCost: baseCost.trim() || null,
      retailPrice: retailPrice.trim() || null,
    })),
  };
}

// "Black, White, black" gives Black and White. No text gives one empty option.
function splitOptions(text: string): string[] {
  const seen = new Set<string>();
  const options = text
    .split(',')
    .map((item) => item.trim())
    .filter((item) => item && !seen.has(item.toLowerCase()) && seen.add(item.toLowerCase()));
  return options.length > 0 ? options : [''];
}

function skuPart(text: string): string {
  return text
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/đ/gi, 'd')
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, '-')
    .replace(/^-|-$/g, '');
}

let nextKey = 0;

// One new variant for every color and size that the product does not have yet.
export function combineVariants(
  draft: ProductDraft,
  from: { colors: string; sizes: string; baseCost: string; retailPrice: string },
): VariantDraft[] {
  const pair = (color: string, size: string) =>
    `${color.trim().toLowerCase()}\n${size.trim().toLowerCase()}`;
  const existing = new Set(draft.variants.map((variant) => pair(variant.color, variant.size)));
  return splitOptions(from.colors)
    .flatMap((color) => splitOptions(from.sizes).map((size) => ({ color, size })))
    .filter(({ color, size }) => !existing.has(pair(color, size)))
    .map(({ color, size }) => ({
      key: `new-${++nextKey}`,
      id: null,
      sku: [draft.title, color, size].map(skuPart).filter(Boolean).join('-'),
      color,
      size,
      baseCost: from.baseCost.trim(),
      retailPrice: from.retailPrice.trim(),
      archived: false,
    }));
}

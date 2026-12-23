package catalog

import (
	sq "github.com/Masterminds/squirrel"

	"github.com/tuannm99/podzone/pkg/collection"
	"github.com/tuannm99/podzone/pkg/collection/sqlspec"
)

const variantSKUs = "(SELECT string_agg(v.sku, ' ' ORDER BY v.position) FROM product_variants v " +
	"WHERE v.product_id = products.id)"

var productSpec = sqlspec.Spec{
	Entity:      "product",
	DefaultSort: "createdAt",
	SearchOrder: []string{"title", "sku"},
	Fields: map[string]sqlspec.Field{
		"title":       {Column: "title", Kind: sqlspec.KindText},
		"sku":         {Column: variantSKUs, Kind: sqlspec.KindText},
		"productType": {Column: "product_type", Kind: sqlspec.KindText},
		"status":      {Column: "status", Kind: sqlspec.KindText},
		"currency":    {Column: "currency", Kind: sqlspec.KindText},
		"createdAt":   {Column: "created_at"},
		"updatedAt":   {Column: "updated_at"},
	},
}

func buildProductCollectionQuery(
	storeID string,
	query collection.Query,
) (collection.Query, []sq.Sqlizer, string, error) {
	return productSpec.Compile(query, sq.Eq{"store_id": storeID})
}

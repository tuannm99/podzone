package resolver

import (
	"github.com/tuannm99/podzone/internal/backoffice/controller/graphql/generated/model"
	catalogctx "github.com/tuannm99/podzone/internal/backoffice/domain/catalog"
	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

func toProductContent(input model.ProductInput) catalogctx.ProductContent {
	content := catalogctx.ProductContent{
		Title:              input.Title,
		Description:        input.Description,
		ProductType:        input.ProductType,
		PreferredPartnerID: stringOrEmpty(input.PreferredPartnerID),
		Currency:           input.Currency,
		Variants:           make([]catalogctx.VariantContent, 0, len(input.Variants)),
	}
	for _, variant := range input.Variants {
		content.Variants = append(content.Variants, catalogctx.VariantContent{
			ID:          stringOrEmpty(variant.ID),
			SKU:         variant.Sku,
			Color:       variant.Color,
			Size:        variant.Size,
			BaseCost:    stringOrEmpty(variant.BaseCost),
			RetailPrice: stringOrEmpty(variant.RetailPrice),
			Archived:    variant.Archived,
		})
	}
	return content
}

func toGraphQLProduct(product catalogctx.Product) *model.Product {
	variants := make([]*model.ProductVariant, 0, len(product.Variants))
	for _, variant := range product.Variants {
		variants = append(variants, &model.ProductVariant{
			ID:          variant.ID,
			Sku:         variant.SKU,
			Color:       variant.Color,
			Size:        variant.Size,
			BaseCost:    toGraphQLMoney(variant.BaseCost),
			RetailPrice: toGraphQLMoney(variant.RetailPrice),
			Archived:    variant.Status == catalogctx.VariantStatusArchived,
		})
	}
	return &model.Product{
		ID:                 product.ID,
		Version:            int(product.Version),
		Title:              product.Title,
		Description:        product.Description,
		ProductType:        product.ProductType,
		PreferredPartnerID: nilIfEmpty(product.PreferredPartnerID),
		Currency:           product.Currency,
		Status:             model.ProductStatus(product.Status),

		ApprovedDesignRevisionID: nilIfEmpty(product.ApprovedDesignRevisionID),

		Variants:  variants,
		CreatedAt: product.CreatedAt,
		UpdatedAt: product.UpdatedAt,
	}
}

func toGraphQLMoney(money shared.Money) *model.Money {
	if !money.IsKnown() {
		return nil
	}
	return &model.Money{Amount: money.Amount(), Currency: money.Currency()}
}

func nilIfEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

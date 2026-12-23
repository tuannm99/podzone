package catalog

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

func ids() func() (string, error) {
	next := 0
	return func() (string, error) {
		next++
		return fmt.Sprintf("v%d", next), nil
	}
}

func teeContent() ProductContent {
	return ProductContent{
		Title:       " Vintage Tee ",
		ProductType: "T-Shirt",
		Currency:    "usd",
		Variants: []VariantContent{
			{SKU: "TEE-B-M", Color: "Black", Size: "M", BaseCost: "8", RetailPrice: "20"},
			{SKU: "TEE-W-M", Color: "White", Size: "M", RetailPrice: "20"},
		},
	}
}

func TestNewProductIsADraft(t *testing.T) {
	t.Parallel()

	product, err := NewProduct("p1", "store-1", teeContent(), ids(), time.Now())
	require.NoError(t, err)
	require.Equal(t, ProductStatusDraft, product.Status)
	require.Equal(t, "Vintage Tee", product.Title)
	require.Equal(t, "t-shirt", product.ProductType)
	require.Equal(t, "USD", product.Currency)
	require.Equal(t, "v1", product.Variants[0].ID)
	require.Equal(t, "$8.00", product.Variants[0].BaseCost.Format())
	require.False(t, product.Variants[1].BaseCost.IsKnown())
}

func TestProductContentIsChecked(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		change func(*ProductContent)
		field  string
	}{
		"no title":          {func(c *ProductContent) { c.Title = " " }, "title"},
		"long title":        {func(c *ProductContent) { c.Title = strings.Repeat("é", 201) }, "title"},
		"no type":           {func(c *ProductContent) { c.ProductType = "" }, "productType"},
		"unknown currency":  {func(c *ProductContent) { c.Currency = "XYZ" }, "currency"},
		"no SKU":            {func(c *ProductContent) { c.Variants[1].SKU = " " }, "variants.1.sku"},
		"price not numeric": {func(c *ProductContent) { c.Variants[0].RetailPrice = "free" }, "variants.0.retailPrice"},
		"cent of a dong": {func(c *ProductContent) {
			c.Currency = "VND"
			c.Variants[0].BaseCost = "8.5"
		}, "variants.0.baseCost"},
	} {
		content := teeContent()
		tt.change(&content)
		_, err := NewProduct("p1", "store-1", content, ids(), time.Now())
		var fieldErr *shared.FieldError
		require.ErrorAs(t, err, &fieldErr, name)
		require.Equal(t, tt.field, fieldErr.Field, name)
	}

	for name, change := range map[string]func(*ProductContent){
		"SKU twice":     func(c *ProductContent) { c.Variants[1].SKU = "tee-b-m" },
		"options twice": func(c *ProductContent) { c.Variants[1].Color = "black" },
	} {
		content := teeContent()
		change(&content)
		_, err := NewProduct("p1", "store-1", content, ids(), time.Now())
		require.ErrorAs(t, err, new(*shared.ConflictError), name)
	}
}

func TestEditKeepsVariantIDsAndRefusesForeignOnes(t *testing.T) {
	t.Parallel()

	newID := ids()
	product, err := NewProduct("p1", "store-1", teeContent(), newID, time.Now())
	require.NoError(t, err)

	content := teeContent()
	content.Variants[0].ID = "v2"
	content.Variants[1].ID = ""
	require.NoError(t, product.Edit(content, newID, time.Now()))
	require.Equal(t, "v2", product.Variants[0].ID)
	require.Equal(t, "v3", product.Variants[1].ID)

	content.Variants[0].ID = "someone-elses"
	require.ErrorAs(t, product.Edit(content, newID, time.Now()), new(*shared.NotFoundError))
}

func TestActiveProductStaysSellable(t *testing.T) {
	t.Parallel()

	content := teeContent()
	content.Variants[1].RetailPrice = ""
	product, err := NewProduct("p1", "store-1", content, ids(), time.Now())
	require.NoError(t, err)
	require.ErrorAs(t, product.ChangeStatus(ProductStatusActive, time.Now()), new(*shared.PreconditionError))

	// An archived variant needs no price.
	content.Variants[0].ID, content.Variants[1].ID = "v1", "v2"
	content.Variants[1].Archived = true
	require.NoError(t, product.Edit(content, ids(), time.Now()))
	require.NoError(t, product.ChangeStatus(ProductStatusActive, time.Now()))

	content.Variants[0].Archived = true
	require.ErrorAs(t, product.Edit(content, ids(), time.Now()), new(*shared.PreconditionError))
	require.Equal(t, VariantStatusActive, product.Variants[0].Status, "a refused edit changes nothing")

	_, err = product.OrderableVariant("v1")
	require.NoError(t, err)
	_, err = product.OrderableVariant("v2")
	require.ErrorAs(t, err, new(*shared.PreconditionError))
	require.ErrorAs(t, product.ChangeStatus("published", time.Now()), new(*shared.FieldError))
}

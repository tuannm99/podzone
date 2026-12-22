package catalog

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/tuannm99/podzone/internal/backoffice/domain/shared"
)

const (
	ProductStatusDraft    = "draft"
	ProductStatusActive   = "active"
	ProductStatusArchived = "archived"

	VariantStatusActive   = "active"
	VariantStatusArchived = "archived"

	maxTitleLength       = 200
	maxDescriptionLength = 5000
	maxLabelLength       = 64
	maxVariants          = 250
)

type Product struct {
	ID                 string
	StoreID            string
	Version            int64
	Title              string
	Description        string
	ProductType        string
	PreferredPartnerID string
	Currency           string
	Status             string
	// ApprovedDesignRevisionID is what new orders print. The Mockup service owns it.
	ApprovedDesignRevisionID string
	Variants                 []Variant
	CreatedAt                time.Time
	UpdatedAt                time.Time
}

type Variant struct {
	ID          string
	SKU         string
	Color       string
	Size        string
	BaseCost    shared.Money
	RetailPrice shared.Money
	Status      string
}

// ProductContent is what a user can edit. Amounts are decimal text in Currency; an
// empty amount is unknown.
type ProductContent struct {
	Title              string
	Description        string
	ProductType        string
	PreferredPartnerID string
	Currency           string
	Variants           []VariantContent
}

type VariantContent struct {
	// ID is empty for a new variant.
	ID          string
	SKU         string
	Color       string
	Size        string
	BaseCost    string
	RetailPrice string
	Archived    bool
}

// NewProduct starts a draft. newID is called for each new variant.
func NewProduct(
	id string,
	storeID string,
	content ProductContent,
	newID func() (string, error),
	now time.Time,
) (*Product, error) {
	product := &Product{
		ID:        id,
		StoreID:   storeID,
		Version:   1,
		Status:    ProductStatusDraft,
		CreatedAt: now,
	}
	if err := product.Edit(content, newID, now); err != nil {
		return nil, err
	}
	return product, nil
}

func (p *Product) Edit(content ProductContent, newID func() (string, error), now time.Time) error {
	title := strings.TrimSpace(content.Title)
	if title == "" {
		return shared.NewFieldError("title", "title is required")
	}
	if len([]rune(title)) > maxTitleLength {
		return shared.NewFieldError("title", fmt.Sprintf("title takes at most %d characters", maxTitleLength))
	}
	description := strings.TrimSpace(content.Description)
	if len([]rune(description)) > maxDescriptionLength {
		return shared.NewFieldError(
			"description",
			fmt.Sprintf("description takes at most %d characters", maxDescriptionLength),
		)
	}
	productType := strings.ToLower(strings.TrimSpace(content.ProductType))
	if err := checkLabel("productType", "product type", productType, true); err != nil {
		return err
	}
	currency := strings.ToUpper(strings.TrimSpace(content.Currency))
	if !shared.IsSupportedCurrency(currency) {
		return shared.NewFieldError("currency", "currency is not supported")
	}
	variants, err := p.buildVariants(content.Variants, currency, newID)
	if err != nil {
		return err
	}
	if p.Status == ProductStatusActive {
		if err := checkSellable(variants); err != nil {
			return err
		}
	}

	p.Title = title
	p.Description = description
	p.ProductType = productType
	p.PreferredPartnerID = strings.TrimSpace(content.PreferredPartnerID)
	p.Currency = currency
	p.Variants = variants
	p.UpdatedAt = now
	return nil
}

func (p *Product) ChangeStatus(status string, now time.Time) error {
	switch status {
	case ProductStatusDraft, ProductStatusArchived:
	case ProductStatusActive:
		if err := checkSellable(p.Variants); err != nil {
			return err
		}
	default:
		return shared.NewFieldError("status", "status must be draft, active or archived")
	}
	p.Status = status
	p.UpdatedAt = now
	return nil
}

// ActiveColors are the colors that the design of the product must show.
func (p *Product) ActiveColors() ([]string, error) {
	var colors []string
	for _, variant := range p.Variants {
		if variant.Status != VariantStatusActive {
			continue
		}
		if variant.Color == "" {
			return nil, &shared.PreconditionError{
				Message: fmt.Sprintf("variant %s needs a color before a design can be approved", variant.SKU),
			}
		}
		if !slices.Contains(colors, variant.Color) {
			colors = append(colors, variant.Color)
		}
	}
	if len(colors) == 0 {
		return nil, &shared.PreconditionError{
			Message: "the product needs an active variant before a design can be approved",
		}
	}
	return colors, nil
}

func (p *Product) ApproveDesign(revisionID string, now time.Time) {
	p.ApprovedDesignRevisionID = revisionID
	p.UpdatedAt = now
}

// OrderableVariant returns the variant if it can be ordered now.
func (p *Product) OrderableVariant(variantID string) (Variant, error) {
	for _, variant := range p.Variants {
		if variant.ID != variantID {
			continue
		}
		if p.Status != ProductStatusActive {
			return Variant{}, &shared.PreconditionError{
				Message: fmt.Sprintf("product %q is not active", p.Title),
			}
		}
		if variant.Status != VariantStatusActive {
			return Variant{}, &shared.PreconditionError{
				Message: fmt.Sprintf("variant %s of %q is archived", variant.SKU, p.Title),
			}
		}
		return variant, nil
	}
	return Variant{}, &shared.NotFoundError{Message: "variant not found"}
}

func (p *Product) buildVariants(
	contents []VariantContent,
	currency string,
	newID func() (string, error),
) ([]Variant, error) {
	if len(contents) > maxVariants {
		return nil, shared.NewFieldError("variants", fmt.Sprintf("a product takes at most %d variants", maxVariants))
	}
	existing := make(map[string]bool, len(p.Variants))
	for _, variant := range p.Variants {
		existing[variant.ID] = true
	}
	usedSKUs := make(map[string]bool, len(contents))
	usedOptions := make(map[[2]string]bool, len(contents))
	usedIDs := make(map[string]bool, len(contents))
	variants := make([]Variant, 0, len(contents))
	for index, content := range contents {
		variant, err := buildVariant(fmt.Sprintf("variants.%d.", index), content, currency)
		if err != nil {
			return nil, err
		}
		if sku := strings.ToLower(variant.SKU); usedSKUs[sku] {
			return nil, &shared.ConflictError{Message: fmt.Sprintf("SKU %s is used twice", variant.SKU)}
		} else {
			usedSKUs[sku] = true
		}
		option := [2]string{strings.ToLower(variant.Color), strings.ToLower(variant.Size)}
		if usedOptions[option] {
			return nil, &shared.ConflictError{Message: "two variants have the same color and size"}
		}
		usedOptions[option] = true

		if variant.ID == "" {
			if variant.ID, err = newID(); err != nil {
				return nil, err
			}
		} else if !existing[variant.ID] || usedIDs[variant.ID] {
			return nil, &shared.NotFoundError{Message: "variant not found"}
		}
		usedIDs[variant.ID] = true
		variants = append(variants, variant)
	}
	return variants, nil
}

func buildVariant(fieldPrefix string, content VariantContent, currency string) (Variant, error) {
	variant := Variant{
		ID:     strings.TrimSpace(content.ID),
		SKU:    strings.TrimSpace(content.SKU),
		Color:  strings.TrimSpace(content.Color),
		Size:   strings.TrimSpace(content.Size),
		Status: VariantStatusActive,
	}
	if content.Archived {
		variant.Status = VariantStatusArchived
	}
	if err := checkLabel(fieldPrefix+"sku", "SKU", variant.SKU, true); err != nil {
		return Variant{}, err
	}
	if err := checkLabel(fieldPrefix+"color", "color", variant.Color, false); err != nil {
		return Variant{}, err
	}
	if err := checkLabel(fieldPrefix+"size", "size", variant.Size, false); err != nil {
		return Variant{}, err
	}
	var err error
	if variant.BaseCost, err = optionalAmount(content.BaseCost, currency); err != nil {
		return Variant{}, shared.NewFieldError(fieldPrefix+"baseCost", "base cost "+err.Error())
	}
	if variant.RetailPrice, err = optionalAmount(content.RetailPrice, currency); err != nil {
		return Variant{}, shared.NewFieldError(fieldPrefix+"retailPrice", "price "+err.Error())
	}
	return variant, nil
}

func checkLabel(field string, name string, value string, required bool) error {
	if required && value == "" {
		return shared.NewFieldError(field, name+" is required")
	}
	if len([]rune(value)) > maxLabelLength {
		return shared.NewFieldError(field, fmt.Sprintf("%s takes at most %d characters", name, maxLabelLength))
	}
	return nil
}

func optionalAmount(raw string, currency string) (shared.Money, error) {
	if strings.TrimSpace(raw) == "" {
		return shared.Money{}, nil
	}
	return shared.ParseAmount(raw, currency)
}

func checkSellable(variants []Variant) error {
	active := 0
	for _, variant := range variants {
		if variant.Status != VariantStatusActive {
			continue
		}
		active++
		if !variant.RetailPrice.IsKnown() {
			return &shared.PreconditionError{
				Message: fmt.Sprintf("variant %s needs a price before the product can be active", variant.SKU),
			}
		}
	}
	if active == 0 {
		return &shared.PreconditionError{Message: "an active product needs at least one active variant"}
	}
	return nil
}

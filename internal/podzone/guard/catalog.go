package guard

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/query"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/entities"
)

// Catalog holds the rules of products and variants:
//
//   - text is stored in one form, a SKU in upper case, and amounts fit the currency of the product;
//   - no two variants of a product have the same color and size;
//   - an active product has an active variant, and each of these has a price;
//   - a new preferred partner is active.
//
// Two changes at the same moment can pass the third rule together. An order checks the price again.
type Catalog struct{ action.Backend }

type product struct {
	Currency string `json:"currency"`
	Partner  string `json:"preferredPartnerId"`
	Status   string `json:"status"`
}

type variant struct {
	ProductID   uuid.UUID   `json:"productId"`
	SKU         string      `json:"sku"`
	Color       string      `json:"color"`
	Size        string      `json:"size"`
	BaseCost    json.Number `json:"baseCost"`
	RetailPrice json.Number `json:"retailPrice"`
	Status      string      `json:"status"`
}

func (v variant) sells() bool { return v.Status == entities.Active }

// Create implements action.Backend.
func (g Catalog) Create(
	ctx context.Context,
	entity string,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	var err error
	switch entity {
	case entities.Products:
		// metap would take any status, and with it an active product without variants.
		if status := text(data[entities.Status]); status != "" && status != entities.Draft {
			return action.Record{}, invalid(entities.Status, "must be draft for a new product")
		}
		data = productText(data)
		err = g.partner(ctx, text(data[entities.ProductPartner]), rc)
	case entities.Variants:
		data = variantText(data)
		// The unique key of color and size would let two empty ones pass.
		for _, field := range []string{entities.VariantColor, entities.VariantSize} {
			if isNull(data[field]) {
				data[field] = raw("")
			}
		}
		created := variant{Status: entities.Active}
		if err = into(data, &created); err == nil {
			err = g.variant(ctx, uuid.Nil, created, rc)
		}
	}
	if err != nil {
		return action.Record{}, err
	}
	return g.Backend.Create(ctx, entity, data, rc, reason)
}

// Update implements action.Backend.
func (g Catalog) Update(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	expectedVersion int32,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if entity != entities.Products && entity != entities.Variants {
		return g.Backend.Update(ctx, entity, id, expectedVersion, data, rc, reason)
	}
	current, err := g.Get(ctx, entity, id, rc)
	if err != nil {
		return action.Record{}, err
	}
	if entity == entities.Products {
		data = productText(data)
		err = g.changeProduct(ctx, id, current.Record.Data, data, rc)
	} else {
		data = variantText(data)
		err = g.changeVariant(ctx, id, current.Record.Data, data, rc)
	}
	if err != nil {
		return action.Record{}, err
	}
	return g.Backend.Update(ctx, entity, id, expectedVersion, data, rc, reason)
}

// Transition implements action.Backend.
func (g Catalog) Transition(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	move action.Move,
	data action.Object,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if entity != entities.Products && entity != entities.Variants {
		return g.Backend.Transition(ctx, entity, id, move, data, rc, reason)
	}
	for field := range data {
		return action.Record{}, invalid(field, "cannot be changed together with the status")
	}
	var err error
	switch {
	case entity == entities.Products && move.Action == entities.ActivateProduct:
		var variants map[uuid.UUID]variant
		if variants, err = g.variants(ctx, id, rc); err == nil {
			err = sellable(variants)
		}
	case entity == entities.Variants:
		var current variant
		if current, err = g.storedVariant(ctx, id, rc); err == nil {
			current.Status = entities.Archived
			if move.Action == "restore" {
				current.Status = entities.Active
			}
			err = g.variant(ctx, id, current, rc)
		}
	}
	if err != nil {
		return action.Record{}, err
	}
	return g.Backend.Transition(ctx, entity, id, move, data, rc, reason)
}

// Delete implements action.Backend.
func (g Catalog) Delete(
	ctx context.Context,
	entity string,
	id uuid.UUID,
	expectedVersion int32,
	rc *permission.RequestContext,
	reason *string,
) (action.Record, error) {
	if entity == entities.Variants {
		current, err := g.storedVariant(ctx, id, rc)
		if err == nil {
			current.Status = entities.Archived
			err = g.variant(ctx, id, current, rc)
		}
		if err != nil {
			return action.Record{}, err
		}
	}
	return g.Backend.Delete(ctx, entity, id, expectedVersion, rc, reason)
}

func (g Catalog) changeProduct(
	ctx context.Context, id uuid.UUID, stored, data action.Object, rc *permission.RequestContext,
) error {
	var before, after product
	if err := into(stored, &before); err != nil {
		return err
	}
	after = before
	if err := into(data, &after); err != nil {
		return err
	}
	// A partner that was deactivated later must not block other edits.
	if !strings.EqualFold(after.Partner, before.Partner) {
		if err := g.partner(ctx, after.Partner, rc); err != nil {
			return err
		}
	}
	if after.Currency == before.Currency {
		return nil
	}
	variants, err := g.variants(ctx, id, rc)
	if err != nil {
		return err
	}
	for _, v := range variants {
		if checkAmounts(v, after.Currency) != nil {
			return invalid(entities.ProductCurrency, "does not fit the prices of variant "+v.SKU)
		}
	}
	return nil
}

func (g Catalog) changeVariant(
	ctx context.Context, id uuid.UUID, stored, data action.Object, rc *permission.RequestContext,
) error {
	var before variant
	if err := into(stored, &before); err != nil {
		return err
	}
	after := before
	if err := into(data, &after); err != nil {
		return err
	}
	if after.ProductID != before.ProductID {
		return invalid(entities.VariantProduct, "cannot be changed")
	}
	if isNull(data[entities.VariantPrice]) {
		if _, sent := data[entities.VariantPrice]; sent {
			after.RetailPrice = ""
		}
	}
	return g.variant(ctx, id, after, rc)
}

// variant checks what a variant is about to become, together with the others of its product. id is
// uuid.Nil for a new one.
func (g Catalog) variant(ctx context.Context, id uuid.UUID, v variant, rc *permission.RequestContext) error {
	got, err := g.Get(ctx, entities.Products, v.ProductID, rc)
	if err != nil {
		if _, refused := action.AsError(err); refused {
			return invalid(entities.VariantProduct, "is not a product of this store")
		}
		return err
	}
	var of product
	if err := into(got.Record.Data, &of); err != nil {
		return err
	}
	if err := checkAmounts(v, of.Currency); err != nil {
		return err
	}
	all, err := g.variants(ctx, v.ProductID, rc)
	if err != nil {
		return err
	}
	delete(all, id)
	if id == uuid.Nil && len(all) >= entities.MaxVariants {
		return refused(fmt.Sprintf("A product takes at most %d variants.", entities.MaxVariants))
	}
	for _, other := range all {
		if strings.EqualFold(other.Color, v.Color) && strings.EqualFold(other.Size, v.Size) {
			return invalid(entities.VariantColor, "the variant "+other.SKU+" has the same color and size")
		}
	}
	if of.Status != entities.Active {
		return nil
	}
	all[id] = v
	return sellable(all)
}

func (g Catalog) variants(
	ctx context.Context, productID uuid.UUID, rc *permission.RequestContext,
) (map[uuid.UUID]variant, error) {
	list, err := g.List(ctx, entities.Variants, query.ListInput{
		Limit:   entities.MaxVariants,
		Filters: [][2]string{{entities.VariantProduct, productID.String()}},
	}, rc)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]variant, len(list.Data)+1)
	for _, record := range list.Data {
		var v variant
		if err := into(record.Data, &v); err != nil {
			return nil, err
		}
		out[record.ID] = v
	}
	return out, nil
}

func (g Catalog) storedVariant(ctx context.Context, id uuid.UUID, rc *permission.RequestContext) (variant, error) {
	var v variant
	got, err := g.Get(ctx, entities.Variants, id, rc)
	if err != nil {
		return v, err
	}
	return v, into(got.Record.Data, &v)
}

func (g Catalog) partner(ctx context.Context, id string, rc *permission.RequestContext) error {
	if id == "" {
		return nil
	}
	partnerID, err := uuid.Parse(id)
	if err != nil {
		return invalid(entities.ProductPartner, "is not a partner")
	}
	got, err := g.Get(ctx, entities.Partners, partnerID, rc)
	if _, unreadable := action.AsError(err); err != nil && !unreadable {
		return err
	}
	if err != nil || text(got.Record.Data[entities.Status]) != entities.Active {
		return invalid(entities.ProductPartner, "is not an active partner")
	}
	return nil
}

func sellable(variants map[uuid.UUID]variant) error {
	active := 0
	for _, v := range variants {
		if !v.sells() {
			continue
		}
		active++
		if v.RetailPrice == "" {
			return refused("The variant " + v.SKU + " needs a price, because the product is sold.")
		}
	}
	if active == 0 {
		return refused("An active product needs at least one active variant.")
	}
	return nil
}

func checkAmounts(v variant, currency string) error {
	for field, amount := range map[string]json.Number{
		entities.VariantCost: v.BaseCost, entities.VariantPrice: v.RetailPrice,
	} {
		if _, err := money.Parse(amount.String(), currency); err != nil {
			return invalid(field, err.Error())
		}
	}
	return nil
}

func productText(in action.Object) action.Object {
	data := trimmed(in, entities.ProductTitle, entities.ProductDescription, entities.ProductType)
	if kind := text(data[entities.ProductType]); kind != "" {
		data[entities.ProductType] = raw(strings.ToLower(kind))
	}
	return data
}

func variantText(in action.Object) action.Object {
	data := trimmed(in, entities.VariantSKU, entities.VariantColor, entities.VariantSize)
	if sku := text(data[entities.VariantSKU]); sku != "" {
		data[entities.VariantSKU] = raw(strings.ToUpper(sku))
	}
	for _, field := range []string{entities.VariantColor, entities.VariantSize} {
		if value, sent := data[field]; sent && isNull(value) {
			data[field] = raw("")
		}
	}
	return data
}

// trimmed copies the data with some texts trimmed. Anything but a text is left for metap to refuse.
func trimmed(in action.Object, fields ...string) action.Object {
	data := make(action.Object, len(in))
	for field, value := range in {
		data[field] = value
	}
	for _, field := range fields {
		var value string
		if sent, ok := data[field]; ok && !isNull(sent) && json.Unmarshal(sent, &value) == nil {
			data[field] = raw(strings.TrimSpace(value))
		}
	}
	return data
}

func isNull(v json.RawMessage) bool {
	v = bytes.TrimSpace(v)
	return len(v) == 0 || bytes.Equal(v, []byte("null"))
}

// into reads the fields that a rule needs.
func into(data action.Object, out any) error {
	if err := json.Unmarshal(raw(data), out); err != nil {
		return action.BadRequest("a field has the wrong type: " + err.Error())
	}
	return nil
}

func refused(message string) error { return action.Conflict("rule_refused", message) }

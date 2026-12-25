package showcase

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/tuannm99/podzone/internal/podzone/media"
)

// A page of a shop is one statement. Through the records of metap it was nine, and with the storefront empty every
// buyer of every shop comes here. The statements have the conditions that decide what a guest may see: only an active
// store, its active products, their variants on sale and photos of approved designs.
var (
	//go:embed shop.sql
	shopSQL string
	//go:embed product.sql
	productSQL string
)

// Databases opens the database of a workspace. tenancy.Router is one.
type Databases interface {
	View(ctx context.Context, tenant uuid.UUID) (pgx.Tx, error)
}

type storeRow struct {
	ID             uuid.UUID         `json:"id"`
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	ShippingPrices []json.RawMessage `json:"shippingPrices"`
}

type productRow struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	ProductType string    `json:"productType"`
	Currency    string    `json:"currency"`
	// FromPrice is the lowest one. It is empty when nothing is on sale.
	FromPrice json.Number      `json:"fromPrice"`
	Variants  []variantRow     `json:"variants"`
	Designs   []media.Approved `json:"designs"`
}

type variantRow struct {
	ID    uuid.UUID   `json:"id"`
	Color string      `json:"color"`
	Size  string      `json:"size"`
	Price json.Number `json:"price"`
}

type shopRows struct {
	Store    storeRow     `json:"store"`
	Total    int64        `json:"total"`
	Products []productRow `json:"products"`
}

type productRows struct {
	Store   storeRow    `json:"store"`
	Product *productRow `json:"product"`
}

// read runs a statement that answers with one JSON object. found is false when there is no row.
func read[T any](ctx context.Context, from Databases, tenant uuid.UUID, sql string, args ...any) (T, bool, error) {
	var out T
	tx, err := from.View(ctx, tenant)
	if err != nil {
		return out, false, err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	var raw []byte
	err = tx.QueryRow(ctx, sql, args...).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, false, nil
	}
	if err != nil {
		return out, false, err
	}
	return out, true, json.Unmarshal(raw, &out)
}

// contains is search as a pattern of ILIKE.
func contains(search string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search) + "%"
}

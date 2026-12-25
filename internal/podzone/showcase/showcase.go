// Package showcase has the pages for people without an account. It only reads. A store shows its products
// while it is active and has an address, and an order shows its way to the buyer who has the link.
package showcase

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/metap-org/metap/pkg/web"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/media"
	"github.com/tuannm99/podzone/internal/stream"
)

const (
	perPage    = 12
	lastPage   = 1000
	longSearch = 100
)

// Photos finds the photos of products and serves them. media.Service is one.
type Photos interface {
	Public(ctx context.Context, store uuid.UUID, designs []media.Approved) ([]media.Mockup, error)
	ServePhoto(w http.ResponseWriter, r *http.Request)
}

// Service has what the routes need.
type Service struct {
	// Records asks no role: a guest has none. What the answers below leave out stays with the store.
	Records   action.Backend
	Databases Databases
	Photos    Photos
	// Sells is whether buyers can order at all. A store also needs shipping prices.
	Sells bool
}

// Mount adds the routes. The address of the request names the workspace.
func (s *Service) Mount(r *web.Router, state *web.State) {
	public := web.Public(r, state)
	public.Get("/public/workspace", workspaceAt(state.Lifecycle))
	public.Get("/public/shops/{shop}", found(state.Lifecycle, s.ServeShop))
	public.Get("/public/shops/{shop}/products/{id}", found(state.Lifecycle, s.ServeProduct))
	public.Get("/public/photos/{store}/{name}", found(state.Lifecycle, s.Photos.ServePhoto))
	public.Get("/public/orders/{key}", found(state.Lifecycle, s.ServeOrder))
}

type shopOutput struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Products    []productSummary `json:"products"`
	// Sells is whether a buyer can order here.
	Sells bool  `json:"sells"`
	Page  int64 `json:"page"`
	Pages int64 `json:"pages"`
}

type productSummary struct {
	ID          uuid.UUID `json:"id"`
	Title       string    `json:"title"`
	ProductType string    `json:"productType"`
	Currency    string    `json:"currency"`
	// FromPrice is the lowest one.
	FromPrice string `json:"fromPrice"`
	// Photo is missing for a product without an approved design.
	Photo *media.Mockup `json:"photo"`
}

type productOutput struct {
	ID          uuid.UUID       `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	ProductType string          `json:"productType"`
	Currency    string          `json:"currency"`
	Variants    []variantOutput `json:"variants"`
	Photos      []media.Mockup  `json:"photos"`
	Sells       bool            `json:"sells"`

	store uuid.UUID
}

// variantOutput leaves out the cost, and the SKU, which is a name for the store.
type variantOutput struct {
	ID    uuid.UUID `json:"id"`
	Color string    `json:"color"`
	Size  string    `json:"size"`
	Price string    `json:"price"`
}

// ServeShop answers with a page of the products.
func (s *Service) ServeShop(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.ParseInt(r.URL.Query().Get("page"), 10, 64)
	out, err := s.shopPage(r.Context(), r.PathValue("shop"), strings.TrimSpace(r.URL.Query().Get("search")),
		min(max(page, 1), lastPage))
	web.Respond(w, http.StatusOK, out, err)
}

func (s *Service) shopPage(ctx context.Context, address, search string, page int64) (shopOutput, error) {
	if len(search) > longSearch {
		return shopOutput{}, action.Invalid("search", "is too long")
	}
	if search != "" {
		search = contains(search)
	}
	rows, err := open[shopRows](ctx, s.Databases, address, shopSQL, search, perPage, (page-1)*perPage)
	if err != nil {
		return shopOutput{}, err
	}
	out := shopOutput{
		Name: rows.Store.Name, Description: rows.Store.Description, Products: []productSummary{}, Page: page,
		Pages: (rows.Total + perPage - 1) / perPage, Sells: s.sells(rows.Store),
	}
	for _, product := range rows.Products {
		one := productSummary{
			ID: product.ID, Title: product.Title, ProductType: product.ProductType, Currency: product.Currency,
		}
		if product.FromPrice != "" {
			if one.FromPrice, err = price(product.FromPrice, product.Currency); err != nil {
				return shopOutput{}, err
			}
		}
		photos, err := s.Photos.Public(ctx, rows.Store.ID, product.Designs)
		if err != nil {
			return shopOutput{}, err
		}
		if len(photos) > 0 {
			one.Photo = &photos[0]
		}
		out.Products = append(out.Products, one)
	}
	return out, nil
}

// ServeProduct answers with one product.
func (s *Service) ServeProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := web.RecordID(w, r)
	if !ok {
		return
	}
	out, err := s.productPage(r.Context(), r.PathValue("shop"), id)
	if err == nil {
		w.Header().Set(stream.StoreHeader, out.store.String())
	}
	web.Respond(w, http.StatusOK, out, err)
}

func (s *Service) productPage(ctx context.Context, address string, id uuid.UUID) (productOutput, error) {
	rows, err := open[productRows](ctx, s.Databases, address, productSQL, id)
	if err != nil {
		return productOutput{}, err
	}
	product := rows.Product
	if product == nil {
		return productOutput{}, action.NotFound("There is no such product.")
	}
	photos, err := s.Photos.Public(ctx, rows.Store.ID, product.Designs)
	if err != nil {
		return productOutput{}, err
	}
	out := productOutput{
		ID: id, Title: product.Title, Description: product.Description, ProductType: product.ProductType,
		Currency: product.Currency, Variants: []variantOutput{}, Photos: photos,
		Sells: s.sells(rows.Store), store: rows.Store.ID,
	}
	for _, variant := range product.Variants {
		amount, err := price(variant.Price, product.Currency)
		if err != nil {
			return productOutput{}, err
		}
		out.Variants = append(out.Variants, variantOutput{
			ID: variant.ID, Color: variant.Color, Size: variant.Size, Price: amount,
		})
	}
	return out, nil
}

// open reads a page of the store at an address. All stores that show nothing get the same answer, so a guest learns
// no names.
func open[T any](ctx context.Context, from Databases, address, sql string, args ...any) (T, error) {
	closed := action.NotFound("There is no shop at this address.")
	tenant := tenantctx.From(ctx)
	address = guard.Code(address)
	if tenant == uuid.Nil || address == "" {
		var none T
		return none, closed
	}
	out, found, err := read[T](ctx, from, tenant, sql, append([]any{address}, args...)...)
	if err == nil && !found {
		err = closed
	}
	return out, err
}

func (s *Service) sells(store storeRow) bool { return s.Sells && len(store.ShippingPrices) > 0 }

// price is as money writes it. A product on sale has no variant without one.
func price(raw json.Number, currency string) (string, error) {
	amount, err := money.Parse(raw.String(), currency)
	return amount.Amount(), err
}

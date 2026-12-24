// Package showcase has the pages for people without an account. It only reads. A store shows its products
// while it is active and has an address, and an order shows its way to the buyer who has the link.
package showcase

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/query"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/metap-org/metap/pkg/web"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/media"
	"github.com/tuannm99/podzone/internal/podzone/records"
	"github.com/tuannm99/podzone/internal/stream"
)

const (
	perPage    = 12
	lastPage   = 1000
	longSearch = 100
)

// Photos finds the photos of products and serves them. media.Service is one.
type Photos interface {
	Mockups(
		ctx context.Context, backend action.Backend, rc *permission.RequestContext, products []uuid.UUID,
	) (map[uuid.UUID][]media.Mockup, error)
	ServePhoto(w http.ResponseWriter, r *http.Request)
}

// Service has what the routes need.
type Service struct {
	// Records asks no role: a guest has none. What the answers below leave out stays with the store.
	Records action.Backend
	Photos  Photos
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

type storeData struct {
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	ShippingPrices []json.RawMessage `json:"shippingPrices"`
}

type productData struct {
	StoreID     uuid.UUID `json:"storeId"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	ProductType string    `json:"productType"`
	Currency    string    `json:"currency"`
	Status      string    `json:"status"`
}

type variantData struct {
	ProductID uuid.UUID `json:"productId"`
	SKU       string    `json:"sku"`
	Color     string    `json:"color"`
	Size      string    `json:"size"`
	// Price is always there: an active product has no variant on sale without one.
	Price json.Number `json:"retailPrice"`

	id uuid.UUID
}

// ServeShop answers with a page of the products.
func (s *Service) ServeShop(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.ParseInt(r.URL.Query().Get("page"), 10, 64)
	out, err := s.shopPage(r.Context(), r.PathValue("shop"), strings.TrimSpace(r.URL.Query().Get("search")),
		min(max(page, 1), lastPage))
	web.Respond(w, http.StatusOK, out, err)
}

func (s *Service) shopPage(ctx context.Context, address, search string, page int64) (shopOutput, error) {
	rc, store, err := s.open(ctx, address)
	if err != nil {
		return shopOutput{}, err
	}
	if len(search) > longSearch {
		return shopOutput{}, action.Invalid("search", "is too long")
	}
	sort := entities.ProductTitle
	list, err := s.Records.List(ctx, entities.Products, query.ListInput{
		Limit: perPage, Offset: (page - 1) * perPage, Sort: &sort, Search: &search, WithTotal: true,
		Filters: [][2]string{{entities.StoreField, store.ID.String()}, {entities.Status, entities.Active}},
	}, rc)
	if err != nil {
		return shopOutput{}, err
	}
	out := shopOutput{
		Name: store.Data.Name, Description: store.Data.Description, Products: []productSummary{}, Page: page,
		Sells: s.sells(store.Data),
	}
	if list.Page.Total != nil {
		out.Pages = (*list.Page.Total + perPage - 1) / perPage
	}
	ids := make([]uuid.UUID, 0, len(list.Data))
	for _, record := range list.Data {
		ids = append(ids, record.ID)
	}
	variants, err := s.variants(ctx, rc, ids)
	if err != nil {
		return shopOutput{}, err
	}
	photos, err := s.Photos.Mockups(ctx, s.Records, rc, ids)
	if err != nil {
		return shopOutput{}, err
	}
	for _, record := range list.Data {
		product, err := records.Read[productData](record)
		if err != nil {
			return shopOutput{}, err
		}
		one := productSummary{
			ID: product.ID, Title: product.Data.Title, ProductType: product.Data.ProductType,
			Currency: product.Data.Currency,
		}
		if one.FromPrice, err = lowest(variants[product.ID], product.Data.Currency); err != nil {
			return shopOutput{}, err
		}
		if found := photos[product.ID]; len(found) > 0 {
			one.Photo = &found[0]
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
	rc, store, err := s.open(ctx, address)
	if err != nil {
		return productOutput{}, err
	}
	products, err := records.ByID[productData](ctx, s.Records, rc, entities.Products, []uuid.UUID{id})
	if err != nil {
		return productOutput{}, err
	}
	product, found := products[id]
	if !found || product.StoreID != store.ID || product.Status != entities.Active {
		return productOutput{}, action.NotFound("There is no such product.")
	}
	variants, err := s.variants(ctx, rc, []uuid.UUID{id})
	if err != nil {
		return productOutput{}, err
	}
	photos, err := s.Photos.Mockups(ctx, s.Records, rc, []uuid.UUID{id})
	if err != nil {
		return productOutput{}, err
	}
	out := productOutput{
		ID: id, Title: product.Title, Description: product.Description, ProductType: product.ProductType,
		Currency: product.Currency, Variants: []variantOutput{}, Photos: append([]media.Mockup{}, photos[id]...),
		Sells: s.sells(store.Data), store: store.ID,
	}
	for _, variant := range variants[id] {
		amount, err := money.Parse(variant.Price.String(), product.Currency)
		if err != nil {
			return productOutput{}, err
		}
		out.Variants = append(out.Variants, variantOutput{
			ID: variant.id, Color: variant.Color, Size: variant.Size, Price: amount.Amount(),
		})
	}
	return out, nil
}

// open finds the store. All stores that show nothing get the same answer, so a guest learns no names.
func (s *Service) open(
	ctx context.Context, address string,
) (*permission.RequestContext, records.Stored[storeData], error) {
	closed := action.NotFound("There is no shop at this address.")
	tenant := tenantctx.From(ctx)
	// Code leaves letters, digits and dashes, so the address can stand in a condition.
	address = guard.Code(address)
	if tenant == uuid.Nil || address == "" {
		return nil, records.Stored[storeData]{}, closed
	}
	rc := &permission.RequestContext{TenantID: tenant.String()}
	found, err := records.Where[storeData](ctx, s.Records, rc, entities.Stores, fmt.Sprintf(
		"%s = %q AND %s = %q", entities.StoreAddress, address, entities.Status, entities.StoreActive))
	if err != nil {
		return nil, records.Stored[storeData]{}, err
	}
	if len(found) == 0 {
		return nil, records.Stored[storeData]{}, closed
	}
	return rc, found[0], nil
}

// variants are those on sale, by product, in the order of their SKUs.
func (s *Service) variants(
	ctx context.Context, rc *permission.RequestContext, products []uuid.UUID,
) (map[uuid.UUID][]variantData, error) {
	out := map[uuid.UUID][]variantData{}
	if len(products) == 0 {
		return out, nil
	}
	found, err := records.Where[variantData](ctx, s.Records, rc, entities.Variants,
		records.OneOf(entities.VariantProduct, products)+fmt.Sprintf(" AND %s = %q", entities.Status, entities.Active))
	if err != nil {
		return nil, err
	}
	for _, variant := range found {
		variant.Data.id = variant.ID
		out[variant.Data.ProductID] = append(out[variant.Data.ProductID], variant.Data)
	}
	for _, variants := range out {
		slices.SortFunc(variants, func(a, b variantData) int { return cmp.Compare(a.SKU, b.SKU) })
	}
	return out, nil
}

func (s *Service) sells(store storeData) bool { return s.Sells && len(store.ShippingPrices) > 0 }

func lowest(variants []variantData, currency string) (string, error) {
	var best money.Money
	for _, variant := range variants {
		amount, err := money.Parse(variant.Price.String(), currency)
		if err != nil {
			return "", err
		}
		if order, both := amount.Compare(best); !both || order < 0 {
			best = amount
		}
	}
	return best.Amount(), nil
}

package ordering

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/kit/errcode"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"

	"github.com/tuannm99/podzone/internal/podzone/domain/money"
	"github.com/tuannm99/podzone/internal/podzone/domain/orders"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/records"
	"github.com/tuannm99/podzone/internal/podzone/selling"
)

const (
	jobPlace = "checkout.place"
	jobClean = "checkout.clean"

	// unpaidDays is how long we keep the address of somebody who did not pay.
	unpaidDays = 7
)

// Checkouts is how buyers order. They have no account, so nothing here asks for a role: the callers are the program
// checkout, which every buyer reaches, and the job queue. PZEP-0053 has the reasons.
type Checkouts struct {
	// Records asks no role and is behind no guard.
	Records action.Backend
	Sink    action.Sink
}

// Basket is what a buyer wants. Country may be empty for a quote.
type Basket struct {
	Shop    string
	Country string
	Lines   []orders.OrderedVariant
}

// Quote is what a basket costs now.
type Quote struct {
	Lines    []QuotedLine
	Subtotal money.Money
	// Shipping is unknown without a country, and then it is not in the total.
	Shipping money.Money
	Total    money.Money

	store  shop
	basket basket
}

// QuotedLine is a line for the buyer.
type QuotedLine struct {
	ProductID string
	orders.Line
}

// Start is the order of a buyer.
type Start struct {
	Shop    string
	Request orders.Request
	// Total is what the buyer saw.
	Total string
}

// Checkout is what the buyer sees of it, and the ID, which is for logs.
type Checkout struct {
	// ID is also that of the order, so that one search finds all lines about both.
	ID     uuid.UUID
	Key    string
	Status string
	// Shop is empty when the page of the shop was closed since.
	Shop  string
	Total money.Money
}

// Payment is what a provider says that it has.
type Payment struct {
	Provider string
	// ID is the name of the payment at the provider.
	ID     string
	Amount money.Money
}

// shop is a store that sells.
type shop struct {
	id     uuid.UUID
	prices []orders.ShippingPrice
	// mails is whether buyers get a mail about their order.
	mails bool
}

// frozenLine is a variant as it was when the buyer ordered.
type frozenLine struct {
	VariantID          uuid.UUID `json:"variantId"`
	ProductID          uuid.UUID `json:"productId"`
	PreferredPartnerID string    `json:"preferredPartnerId"`
	Title              string    `json:"title"`
	ProductType        string    `json:"productType"`
	SKU                string    `json:"sku"`
	Color              string    `json:"color"`
	Size               string    `json:"size"`
	Quantity           int       `json:"quantity"`
	UnitPrice          amount    `json:"unitPrice"`
	UnitBaseCost       amount    `json:"unitBaseCost"`
}

type checkoutData struct {
	StoreID   uuid.UUID    `json:"storeId"`
	Status    string       `json:"status"`
	Title     string       `json:"title"`
	Key       string       `json:"key"`
	RequestID string       `json:"requestId"`
	Country   string       `json:"country"`
	Currency  string       `json:"currency"`
	Subtotal  amount       `json:"subtotal"`
	Shipping  amount       `json:"shipping"`
	Total     amount       `json:"total"`
	Lines     []frozenLine `json:"lines"`
	// Buyer is missing after there is an order.
	Buyer    *contactInput `json:"buyer"`
	PaidWith optional      `json:"paidWith"`
	Payment  optional      `json:"payment"`
	OrderID  *uuid.UUID    `json:"orderId"`
	Problem  optional      `json:"problem"`
	// Origin is where the buyer ordered, when the store sends a mail with the link.
	Origin optional `json:"origin"`
}

func (d checkoutData) request(id uuid.UUID) orders.Request {
	return orders.Request{
		ID:    "checkout-" + id.String(),
		Buyer: orders.Buyer{Name: d.Buyer.CustomerName, Email: d.Buyer.Email, Phone: d.Buyer.Phone},
		Address: orders.Address{
			Line1: d.Buyer.AddressLine1, Line2: d.Buyer.AddressLine2, City: d.Buyer.City, Region: d.Buyer.Region,
			PostalCode: d.Buyer.PostalCode, Country: d.Country,
		},
		ShippingCharged: string(d.Shipping),
	}
}

func (d checkoutData) basket() basket {
	out := basket{currency: d.Currency, productOf: map[string]uuid.UUID{}}
	for _, line := range d.Lines {
		id := line.VariantID.String()
		out.productOf[id] = line.ProductID
		out.routed = append(out.routed, orders.RoutingLine{
			PreferredPartnerID: line.PreferredPartnerID,
			Line: orders.Line{
				VariantID: id, Title: line.Title, ProductType: line.ProductType, SKU: line.SKU, Color: line.Color,
				Size: line.Size, Quantity: line.Quantity, UnitPrice: line.UnitPrice.in(d.Currency),
				UnitBaseCost: line.UnitBaseCost.in(d.Currency),
			},
		})
	}
	return out
}

func freeze(from basket) ([]frozenLine, error) {
	out := make([]frozenLine, 0, len(from.routed))
	for _, line := range from.routed {
		id, err := uuid.Parse(line.VariantID)
		if err != nil {
			return nil, err
		}
		out = append(out, frozenLine{
			VariantID: id, ProductID: from.productOf[line.VariantID], PreferredPartnerID: line.PreferredPartnerID,
			Title: line.Title, ProductType: line.ProductType, SKU: line.SKU, Color: line.Color, Size: line.Size,
			Quantity: line.Quantity, UnitPrice: amountOf(line.UnitPrice), UnitBaseCost: amountOf(line.UnitBaseCost),
		})
	}
	return out, nil
}

// system is who writes for a buyer.
func system(workspace uuid.UUID) *permission.RequestContext {
	return &permission.RequestContext{TenantID: workspace.String(), Roles: []string{"admin"}, HasRoles: true}
}

// wholeSink runs each step without savepoints, which are a quarter of its statements. Nothing here goes on after a
// write that was refused.
type wholeSink struct{ action.Sink }

func (s wholeSink) Atomic(
	ctx context.Context, workspace uuid.UUID, work func(context.Context, action.Writer) error,
) error {
	return s.Sink.Atomic(tenancy.WithoutSavepoints(ctx), workspace, work)
}

func (c *Checkouts) context(workspace uuid.UUID) (*action.Ctx, error) {
	unit, err := action.NewUnit(wholeSink{c.Sink}, system(workspace))
	if err != nil {
		return nil, err
	}
	return &action.Ctx{Unit: unit, Entity: entities.Checkouts, Records: c.Records}, nil
}

// Quote says what a basket costs.
func (c *Checkouts) Quote(ctx context.Context, workspace uuid.UUID, in Basket) (Quote, error) {
	a, err := c.context(workspace)
	if err != nil {
		return Quote{}, err
	}
	lines, err := orders.CheckLines(in.Lines)
	if err == nil {
		err = orders.CheckBuyerQuantities(lines)
	}
	if err != nil {
		return Quote{}, asError(err)
	}
	in.Lines = lines
	out, err := quote(ctx, a, in)
	return out, asError(err)
}

func quote(ctx context.Context, a *action.Ctx, in Basket) (Quote, error) {
	store, err := openShop(ctx, a, in.Shop)
	if err != nil {
		return Quote{}, err
	}
	currency, routed, productOf, err := variantLines(ctx, a, store.id, in.Lines)
	if err != nil {
		return Quote{}, forBuyer(err)
	}
	out := Quote{Subtotal: money.Zero(currency), store: store, basket: basket{currency, routed, productOf}}
	for _, line := range routed {
		out.Subtotal = out.Subtotal.Add(line.Value())
		out.Lines = append(out.Lines, QuotedLine{ProductID: productOf[line.VariantID].String(), Line: line.Line})
	}
	out.Total = out.Subtotal
	if in.Country == "" {
		return out, nil
	}
	if out.Shipping, err = orders.ShippingTo(in.Country, currency, store.prices); err != nil {
		return Quote{}, err
	}
	out.Total = out.Subtotal.Add(out.Shipping)
	return out, nil
}

// forBuyer hides the SKU and the state of what a buyer cannot have.
func forBuyer(err error) error {
	refused, ok := action.AsError(err)
	if !ok || refused.FieldErrors["lines"] != nil {
		return err
	}
	fields := map[string][]string{}
	for field := range refused.FieldErrors {
		fields[field] = []string{"is not on sale any more"}
	}
	return action.InvalidFields(fields)
}

func openShop(ctx context.Context, a *action.Ctx, address string) (shop, error) {
	// Code leaves letters, digits and dashes, so the address can stand in a condition.
	address = guard.Code(address)
	if address == "" {
		return shop{}, action.NotFound("There is no shop at this address.")
	}
	found, err := records.Where[struct {
		ShippingPrices  json.RawMessage `json:"shippingPrices"`
		MailWhenOrdered bool            `json:"mailWhenOrdered"`
	}](ctx, a.Records, a.RC, entities.Stores, fmt.Sprintf(
		"%s = %q AND %s = %q", entities.StoreAddress, address, entities.Status, entities.StoreActive))
	if err != nil {
		return shop{}, err
	}
	if len(found) == 0 {
		return shop{}, action.NotFound("There is no shop at this address.")
	}
	prices, err := selling.Read(found[0].Data.ShippingPrices)
	if err != nil {
		return shop{}, err
	}
	if len(prices) == 0 {
		return shop{}, action.Conflict("not_selling", "Nobody can order in this shop now.")
	}
	return shop{found[0].ID, prices, found[0].Data.MailWhenOrdered}, nil
}

// Start keeps what a buyer orders, with the prices of now. The same request returns the first checkout.
func (c *Checkouts) Start(ctx context.Context, workspace uuid.UUID, in Start) (Checkout, error) {
	a, err := c.context(workspace)
	if err != nil {
		return Checkout{}, err
	}
	request, err := in.Request.NormalizeForBuyer()
	if err != nil {
		return Checkout{}, asError(err)
	}
	costs, err := quote(ctx, a, Basket{Shop: in.Shop, Country: request.Address.Country, Lines: request.Lines})
	if err != nil {
		return Checkout{}, asError(err)
	}
	// A repeated request gets its first answer, also when the price has changed since.
	if costs.Total.Amount() != in.Total {
		first, err := repeatedCheckout(ctx, a, costs.store.id, request)
		if err != nil {
			return Checkout{}, err
		}
		if first == nil {
			return Checkout{}, action.Conflict("price_changed", "The price is another one now.")
		}
		return first.Data.forBuyer(first.ID, guard.Code(in.Shop)), nil
	}
	lines, err := freeze(costs.basket)
	if err != nil {
		return Checkout{}, err
	}
	data := checkoutData{
		StoreID: costs.store.id, Status: entities.CheckoutOpen, Title: orders.SummarizeTitle(plain(costs.basket.routed)),
		Key: newKey(), RequestID: request.ID, Country: request.Address.Country, Currency: costs.basket.currency,
		Subtotal: amountOf(costs.Subtotal), Shipping: amountOf(costs.Shipping), Total: amountOf(costs.Total),
		Lines: lines,
		Buyer: &contactInput{
			CustomerName: request.Buyer.Name, Email: request.Buyer.Email, Phone: request.Buyer.Phone,
			AddressLine1: request.Address.Line1, AddressLine2: request.Address.Line2, City: request.Address.City,
			Region: request.Address.Region, PostalCode: request.Address.PostalCode,
		},
	}
	if costs.store.mails {
		data.Origin = optional(tenantctx.Origin(ctx))
	}
	id := action.NewID()
	err = a.Step(ctx, "keep the checkout", func(ctx context.Context) error {
		return records.CreateAll(ctx, a.Records, a.RC,
			[]action.New{{Entity: entities.Checkouts, ID: id, Data: records.Object(data)}})
	})
	if refused, ok := action.AsError(err); ok && refused.Code == errcode.UniqueViolation {
		first, again := repeatedCheckout(ctx, a, costs.store.id, request)
		if again != nil {
			return Checkout{}, again
		}
		if first != nil {
			return first.Data.forBuyer(first.ID, guard.Code(in.Shop)), nil
		}
	}
	if err != nil {
		return Checkout{}, err
	}
	return data.forBuyer(id, guard.Code(in.Shop)), nil
}

// repeatedCheckout finds the checkout that the request made before.
func repeatedCheckout(
	ctx context.Context, a *action.Ctx, store uuid.UUID, request orders.Request,
) (*records.Stored[checkoutData], error) {
	found, err := records.All[checkoutData](ctx, a.Records, a.RC, entities.Checkouts, "",
		[2]string{entities.StoreField, store.String()}, [2]string{"requestId", request.ID})
	if err != nil || len(found) == 0 {
		return nil, err
	}
	first := found[0]
	same := func(line frozenLine, asked orders.OrderedVariant) bool {
		return line.VariantID.String() == asked.VariantID && line.Quantity == asked.Quantity
	}
	// Once there is an order nobody knows the buyer any more, and only the basket can tell.
	matches := first.Data.Country == request.Address.Country &&
		slices.EqualFunc(first.Data.Lines, request.Lines, same)
	if matches && first.Data.Buyer != nil {
		kept := first.Data.request(first.ID)
		matches = kept.Buyer == request.Buyer && kept.Address == request.Address
	}
	if !matches {
		return nil, action.Conflict("request_id_reused", "The request id was used for a different order.")
	}
	return &first, nil
}

func (d checkoutData) forBuyer(id uuid.UUID, shop string) Checkout {
	status := d.Status
	if status == entities.CheckoutStuck {
		// The team has to act, and the buyer has paid.
		status = entities.CheckoutPaid
	}
	return Checkout{ID: id, Key: d.Key, Status: status, Shop: shop, Total: d.Total.in(d.Currency)}
}

var checkoutKey = regexp.MustCompile(`^[0-9a-f]{40}$`)

func byKey(ctx context.Context, a *action.Ctx, key string) (records.Stored[checkoutData], error) {
	unknown := action.NotFound("There is no such order.")
	if !checkoutKey.MatchString(key) {
		return records.Stored[checkoutData]{}, unknown
	}
	found, err := records.Where[checkoutData](
		ctx, a.Records, a.RC, entities.Checkouts, fmt.Sprintf("%s = %q", entities.CheckoutKey, key))
	if err != nil {
		return records.Stored[checkoutData]{}, err
	}
	if len(found) == 0 {
		return records.Stored[checkoutData]{}, unknown
	}
	return found[0], nil
}

// Get is the checkout for whoever has its key.
func (c *Checkouts) Get(ctx context.Context, workspace uuid.UUID, key string) (Checkout, error) {
	a, err := c.context(workspace)
	if err != nil {
		return Checkout{}, err
	}
	found, err := byKey(ctx, a, key)
	if err != nil {
		return Checkout{}, err
	}
	stores, err := records.ByID[struct {
		Address string `json:"shopAddress"`
		Status  string `json:"status"`
	}](ctx, a.Records, a.RC, entities.Stores, []uuid.UUID{found.Data.StoreID})
	if err != nil {
		return Checkout{}, err
	}
	shop := stores[found.Data.StoreID]
	if shop.Status != entities.StoreActive {
		shop.Address = ""
	}
	return found.Data.forBuyer(found.ID, shop.Address), nil
}

// Paid notes a payment and asks for the order. The caller has checked that it comes from the provider. The same
// payment can come any number of times.
func (c *Checkouts) Paid(ctx context.Context, workspace uuid.UUID, key string, payment Payment) (Checkout, error) {
	a, err := c.context(workspace)
	if err != nil {
		return Checkout{}, err
	}
	for try := 0; ; try++ {
		out, err := paid(ctx, a, key, payment)
		// Another copy got the same notice.
		if refused, ok := action.AsError(err); ok && refused.Code == errcode.VersionConflict && try < 3 {
			continue
		}
		return out, err
	}
}

func paid(ctx context.Context, a *action.Ctx, key string, payment Payment) (Checkout, error) {
	found, err := byKey(ctx, a, key)
	if err != nil {
		return Checkout{}, err
	}
	// Somebody has to pay back what we refuse here.
	refuse := func(code, message string) error {
		slog.ErrorContext(ctx, "a payment does not fit its checkout", "reason", code, "order", found.ID,
			"provider", payment.Provider, "payment", payment.ID, "amount", payment.Amount.Format())
		return action.Conflict(code, message)
	}
	if payment.Provider == "" || payment.ID == "" {
		return Checkout{}, action.BadRequest("a payment needs a provider and an id")
	}
	if payment.Amount != found.Data.Total.in(found.Data.Currency) {
		return Checkout{}, refuse("wrong_amount", "The amount is not what the order costs.")
	}
	changed := found.Data
	switch found.Data.Status {
	case entities.CheckoutOpen:
		changed.Status = entities.CheckoutPaid
	case entities.CheckoutEnded:
		changed.Status = entities.CheckoutStuck
		changed.Problem = "It was paid after the address had been removed. Pay it back."
	default:
		if string(found.Data.PaidWith) != payment.Provider || string(found.Data.Payment) != payment.ID {
			return Checkout{}, refuse("paid_twice", "The order was paid already.")
		}
		return found.Data.forBuyer(found.ID, ""), nil
	}
	changed.PaidWith, changed.Payment = optional(payment.Provider), optional(payment.ID)
	err = a.Step(ctx, "note the payment", func(ctx context.Context) error {
		if err := update(ctx, a, entities.Checkouts, found.ID, found.Version,
			records.Object(found.Data), records.Object(changed)); err != nil {
			return err
		}
		if changed.Status != entities.CheckoutPaid {
			return nil
		}
		return askFor(a, jobPlace, found.ID)
	})
	return changed.forBuyer(found.ID, ""), err
}

type checkoutJob struct {
	ID uuid.UUID `json:"id"`
}

func askFor(a *action.Ctx, kind string, id uuid.UUID) error {
	event, err := queue.Event(a.Tenant, kind, id, checkoutJob{id})
	if err != nil {
		return err
	}
	return a.Emit(event)
}

// Jobs are the handlers for metap.
func (c *Checkouts) Jobs() map[string]queue.Handler {
	return map[string]queue.Handler{
		jobPlace: {
			Run: func(ctx context.Context, asked queue.Job) error { return queue.WaitIfAway(c.runPlace(ctx, asked)) },
			RunMany: func(ctx context.Context, asked []queue.Job) error {
				return queue.WaitIfAway(c.runPlace(ctx, asked...))
			},
			Failed: c.placeFailed, MaxAttempts: 5, Timeout: time.Minute,
		},
		jobClean: {Run: c.runClean},
	}
}

// Schedules are the jobs that every workspace gets, whether somebody works there or not.
func Schedules() []queue.Schedule {
	return []queue.Schedule{
		// In UTC, so at night in Vietnam. The hour keeps thousands of workspaces from starting together.
		{Kind: jobClean, Cron: "17 19 * * *", Over: time.Hour},
	}
}

// runPlace makes the orders of paid checkouts of one workspace: all of them, or none. Together they need as many trips
// to Postgres as one alone.
func (c *Checkouts) runPlace(ctx context.Context, asked ...queue.Job) error {
	ids := make([]uuid.UUID, 0, len(asked))
	for _, job := range asked {
		var in checkoutJob
		if err := job.Decode(&in); err != nil {
			return err
		}
		// A person can ask again while the first job waits.
		if !slices.Contains(ids, in.ID) {
			ids = append(ids, in.ID)
		}
	}
	a, err := c.context(asked[0].Tenant)
	if err != nil {
		return err
	}
	found, err := records.Some[checkoutData](ctx, a.Records, a.RC, entities.Checkouts, ids)
	if err != nil {
		return err
	}
	if len(found) < len(ids) {
		return action.NotFound("The checkout is gone.")
	}
	// The job of the others ran before.
	found = slices.DeleteFunc(found, func(one records.Stored[checkoutData]) bool {
		return one.Data.Status != entities.CheckoutPaid || one.Data.Buyer == nil
	})
	if len(found) == 0 {
		return nil
	}
	productOf := map[string]uuid.UUID{}
	for _, one := range found {
		maps.Copy(productOf, one.Data.basket().productOf)
	}
	with, err := makersOf(ctx, a, productOf)
	if err != nil {
		return err
	}
	var made []action.New
	changes := make([]action.Change, 0, len(found))
	origins := map[uuid.UUID]string{}
	for _, one := range found {
		more := action.Object{
			entities.ShareKey: records.Raw(one.Data.Key),
			entities.PaidWith: records.Raw(one.Data.PaidWith),
		}
		if one.Data.Origin != "" {
			origins[one.ID] = string(one.Data.Origin)
			maps.Copy(more, records.Object(mailed{orders.MailWaiting}))
		}
		order, err := planFrom(one.ID, one.Data.StoreID, one.Data.request(one.ID), one.Data.basket(), with, more)
		if err != nil {
			return err
		}
		made = append(made, order.records...)
		changed := one.Data
		changed.Status, changed.OrderID, changed.Buyer, changed.Problem = entities.CheckoutPlaced, &order.ID, nil, ""
		changes = append(changes, action.Change{
			Entity: entities.Checkouts, ID: one.ID, Version: one.Version,
			Data: difference(records.Object(one.Data), records.Object(changed)),
		})
	}
	// What belongs to a record comes after it, and records of one kind cost less together.
	kinds := []string{entities.Orders, entities.OrderContacts, entities.Fulfillments, entities.OrderLines}
	slices.SortStableFunc(made, func(x, y action.New) int {
		return slices.Index(kinds, x.Entity) - slices.Index(kinds, y.Entity)
	})
	// Of two workers only one can change this version of a checkout, and the orders of the other go away.
	if len(origins) == 0 {
		return records.ChangeAll(ctx, a.Records, a.RC, made, changes)
	}
	return a.Step(ctx, "place the orders", func(ctx context.Context) error {
		if err := records.ChangeAll(ctx, a.Records, a.RC, made, changes); err != nil {
			return err
		}
		for order, origin := range origins {
			if err := askForMail(a, mailJob{ID: order, Origin: origin}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (c *Checkouts) placeFailed(ctx context.Context, asked queue.Job, cause error) error {
	var in checkoutJob
	if err := asked.Decode(&in); err != nil {
		return err
	}
	a, err := c.context(asked.Tenant)
	if err != nil {
		return err
	}
	found, err := records.One[checkoutData](ctx, a.Records, a.RC, entities.Checkouts, in.ID)
	if err != nil || found.Data.Status != entities.CheckoutPaid {
		return err
	}
	changed := found.Data
	changed.Status, changed.Problem = entities.CheckoutStuck, problem(asError(cause))
	return update(ctx, a, entities.Checkouts, found.ID, found.Version,
		records.Object(found.Data), records.Object(changed))
}

// problem is what the team sees. The log has the cause.
func problem(cause error) optional {
	refused, ok := action.AsError(cause)
	if !ok {
		return "an internal error occurred"
	}
	if refused.Message != "" {
		return optional(refused.Message)
	}
	for field, messages := range refused.FieldErrors {
		return optional(field + ": " + strings.Join(messages, ", "))
	}
	return optional(refused.Code)
}

// placeAgain is for a person who has removed the reason.
func (s service) placeAgain(ctx context.Context, a *action.Ctx, _ checkoutData, _ action.None) (action.None, error) {
	err := a.Step(ctx, "place the order again", func(ctx context.Context) error {
		var current checkoutData
		if err := a.LoadRecord(ctx, &current); err != nil {
			return err
		}
		if current.Status != entities.CheckoutStuck {
			return action.Conflict("rule_refused", "The checkout does not wait for anybody.")
		}
		if current.Buyer == nil {
			return action.Conflict("rule_refused", "The address of the buyer is gone, so there can be no order.")
		}
		changed := current
		changed.Status, changed.Problem = entities.CheckoutPaid, ""
		if err := update(ctx, a, entities.Checkouts, a.ID, a.Current.Version,
			records.Object(current), records.Object(changed)); err != nil {
			return err
		}
		return askFor(a, jobPlace, a.ID)
	})
	return action.None{}, err
}

// runClean forgets the buyers who did not pay.
func (c *Checkouts) runClean(ctx context.Context, asked queue.Job) error {
	a, err := c.context(asked.Tenant)
	if err != nil {
		return err
	}
	old, err := records.Where[checkoutData](ctx, a.Records, a.RC, entities.Checkouts, fmt.Sprintf(
		"%s = %q AND createdAt < %q", entities.Status, entities.CheckoutOpen,
		now().AddDate(0, 0, -unpaidDays).Format(time.RFC3339)))
	if err != nil {
		return err
	}
	var failed error
	for _, one := range old {
		changed := one.Data
		changed.Status, changed.Buyer = entities.CheckoutEnded, nil
		err := update(ctx, a, entities.Checkouts, one.ID, one.Version,
			records.Object(one.Data), records.Object(changed))
		// Somebody paid just now, or the next attempt has to do it.
		if refused, ok := action.AsError(err); ok && refused.Status == http.StatusConflict {
			continue
		}
		failed = errors.Join(failed, err)
	}
	return failed
}

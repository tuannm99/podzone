package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"
)

// ordersOfShop is more than a page, so that every list has something to do.
const ordersOfShop = 24

// client has no limit of connections, as each caller keeps one.
var client = &http.Client{
	Timeout: 30 * time.Second,
	// The page of a payment sends the buyer back to the shop, which nobody asks here.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	Transport:     &http.Transport{MaxIdleConnsPerHost: 10_000, MaxIdleConns: 0},
}

// stack is the Docker dev.
type stack struct {
	pods, storefronts, checkouts, catalogs, entrances []string
	accounts, mail                                    string
}

// shop is a workspace with one store, one shirt and some orders.
type shop struct {
	Tenant, Email, Password string
	Store, Variant, Order   string
	// Address is that of the public page of the store.
	Address string

	token string
	// host is asked in place of the one in the URL.
	host string
}

// shops signs in to the workspaces of the last run and makes those that are missing.
func (s *stack) shops(ctx context.Context, path string, count int) ([]*shop, error) {
	var known []*shop
	if err := load(path, &known); err != nil {
		return nil, err
	}
	all := make([]*shop, max(count, len(known)))
	copy(all, known)
	made := 0
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(4)
	for i := range count {
		if all[i] == nil {
			made++
		}
		group.Go(func() error {
			// A new database knows none of them.
			if all[i] != nil && s.signIn(ctx, all[i]) == nil {
				return s.sell(ctx, all[i])
			}
			var err error
			all[i], err = s.newShop(ctx)
			return err
		})
	}
	if made > 0 {
		fmt.Fprintf(os.Stderr, "making %d workspaces ...\n", made)
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	return all[:count], save(path, all)
}

var tokenInMail = regexp.MustCompile(`token=([\w.~%-]+)`)

// newShop signs somebody up and makes their workspace.
func (s *stack) newShop(ctx context.Context) (*shop, error) {
	name := "load-" + uuid.NewString()[:8]
	made := &shop{Email: name + "@example.com", Password: uuid.NewString(), Address: name}
	if err := post(ctx, s.accounts+"/auth/signup", nil, map[string]any{"email": made.Email}, nil); err != nil {
		return nil, err
	}
	link, err := s.mailedToken(ctx, made.Email)
	if err != nil {
		return nil, err
	}
	if err := post(ctx, s.accounts+"/auth/invitations/accept", nil, map[string]any{
		"token": link, "password": made.Password, "displayName": "Load",
	}, nil); err != nil {
		return nil, err
	}
	person, err := s.signInPerson(ctx, made)
	if err != nil {
		return nil, err
	}
	var workspace struct{ TenantID string }
	if err := post(ctx, s.accounts+"/me/workspaces", person,
		map[string]any{"name": name, "address": name}, &workspace); err != nil {
		return nil, err
	}
	made.Tenant = workspace.TenantID
	if err := s.enter(ctx, made, person); err != nil {
		return nil, err
	}
	if err := s.fill(ctx, made); err != nil {
		return nil, err
	}
	return made, s.sell(ctx, made)
}

// sell gives the store shipping prices, so that buyers can order.
func (s *stack) sell(ctx context.Context, shop *shop) error {
	path := s.pods[0] + "/api/pod.stores/" + shop.Store
	status, body, err := send(ctx, "GET", path, shop, nil)
	if err != nil {
		return err
	}
	var store struct {
		Data struct {
			Version int
			Data    struct{ ShippingPrices []any }
		}
	}
	if err := json.Unmarshal(body, &store); err != nil || status != http.StatusOK {
		return fmt.Errorf("GET %s: %d %s", path, status, short(body))
	}
	if len(store.Data.Data.ShippingPrices) > 0 {
		return nil
	}
	status, body, err = send(
		ctx,
		"PATCH",
		path,
		shop,
		map[string]any{"version": store.Data.Version, "data": map[string]any{
			"shippingPrices": []map[string]any{{"region": "US", "currency": "USD", "price": 5}},
		}},
	)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("PATCH %s: %d %s", path, status, short(body))
	}
	return err
}

func (s *stack) mailedToken(ctx context.Context, email string) (string, error) {
	for range 60 {
		var found struct {
			Data []struct{ Text string }
		}
		if err := get(ctx, s.mail+"/v1/mail/messages?limit=1&to="+email, &found); err != nil {
			return "", err
		}
		if len(found.Data) > 0 {
			if match := tokenInMail.FindStringSubmatch(found.Data[0].Text); match != nil {
				return match[1], nil
			}
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return "", fmt.Errorf("no mail for %s", email)
}

func (s *stack) signIn(ctx context.Context, shop *shop) error {
	person, err := s.signInPerson(ctx, shop)
	if err != nil {
		return err
	}
	return s.enter(ctx, shop, person)
}

// signInPerson signs the owner of of in, before they choose a workspace.
func (s *stack) signInPerson(ctx context.Context, of *shop) (*shop, error) {
	var session struct{ Token string }
	err := post(ctx, s.accounts+"/auth/login", nil,
		map[string]any{"email": of.Email, "password": of.Password}, &session)
	return &shop{token: session.Token}, err
}

// enter goes the way of a browser into the workspace: to the sign-in, and back with a code.
func (s *stack) enter(ctx context.Context, into, person *shop) error {
	host := into.Address + ".localhost"
	step := func(base, address, host, token string, cookies []*http.Cookie) (*http.Response, error) {
		parts, err := url.Parse(address)
		if err != nil {
			return nil, err
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+parts.RequestURI(), nil)
		if err != nil {
			return nil, err
		}
		request.Host = host
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		for _, one := range cookies {
			request.AddCookie(one)
		}
		response, err := client.Do(request)
		if err != nil {
			return nil, err
		}
		response.Body.Close()
		if response.StatusCode != http.StatusFound && response.StatusCode != http.StatusSeeOther {
			return nil, fmt.Errorf("GET %s: %d", parts.Path, response.StatusCode)
		}
		return response, nil
	}
	start, err := step(s.pods[0], "/auth/with/accounts/start?next=/", host, "", nil)
	if err != nil {
		return err
	}
	code, err := step(s.accounts, start.Header.Get("Location"), "localhost", person.token, nil)
	if err != nil {
		return err
	}
	in, err := step(s.pods[0], code.Header.Get("Location"), host, "", start.Cookies())
	if err != nil {
		return err
	}
	for _, one := range in.Cookies() {
		if one.Name == "metap_session" {
			into.token = one.Value
			return nil
		}
	}
	return fmt.Errorf("opening %s ends at %s", host, in.Header.Get("Location"))
}

// fill makes what the cases read.
func (s *stack) fill(ctx context.Context, shop *shop) error {
	type record struct {
		ID      string
		Version int
	}
	api := s.pods[0] + "/api/"
	create := func(entity string, data map[string]any) (made record, err error) {
		return made, post(ctx, api+entity, shop, map[string]any{"data": data}, &made)
	}
	activate := func(entity string, r record) error {
		path := api + entity + "/" + r.ID + "/transitions/activate"
		return post(ctx, path, shop, map[string]any{"version": r.Version}, nil)
	}

	store, err := create("pod.stores", map[string]any{"name": "Main shop", "shopAddress": shop.Address})
	if err != nil {
		return err
	}
	shop.Store = store.ID
	if err := activate("pod.stores", store); err != nil {
		return err
	}
	if _, err := create("pod.partners", map[string]any{
		"name": "Print Fast", "partnerType": "print_on_demand", "supportedProductTypes": []string{"t-shirt"},
		"slaDays": 3, "routingPriority": 1, "baseFulfillmentCost": 6,
		"shippingCostRules": []map[string]any{{"region": "us", "cost": 3.5}},
	}); err != nil {
		return err
	}
	for i := range 3 {
		product, err := create("pod.products", map[string]any{
			"storeId": shop.Store, "title": fmt.Sprintf("Vintage Tee %d", i+1), "productType": "t-shirt", "currency": "USD",
		})
		if err != nil {
			return err
		}
		variant, err := create("pod.variants", map[string]any{
			"storeId": shop.Store, "productId": product.ID, "sku": fmt.Sprintf("TEE-%d", i+1), "color": "Black", "size": "M",
			"retailPrice": 22, "baseCost": 4,
		})
		if err != nil {
			return err
		}
		if err := activate("pod.products", product); err != nil {
			return err
		}
		shop.Variant = variant.ID
	}
	for range ordersOfShop {
		var order record
		if err := post(ctx, api+"pod.orders/actions/place", shop, newOrder(shop), &order); err != nil {
			return err
		}
		shop.Order = order.ID
	}
	return nil
}

func newOrder(shop *shop) map[string]any {
	return map[string]any{"input": map[string]any{
		"storeId": shop.Store, "requestId": uuid.NewString(), "customerName": "Alex Doe", "email": "buyer@example.com",
		"addressLine1": "1 Main St", "city": "Austin", "region": "TX", "postalCode": "78701", "country": "US",
		"shippingCharged": 5, "lines": []map[string]any{{"variantId": shop.Variant, "quantity": 1}},
	}}
}

// buy orders and pays, which are two requests of a buyer.
func buy(ctx context.Context, checkout string, at guest) (int, []byte, error) {
	buyer := &shop{host: at.host}
	status, body, err := send(ctx, "POST", checkout+"/public/checkouts", buyer, checkoutOf(at))
	if err != nil || status != http.StatusOK {
		return status, body, err
	}
	var made struct{ Data struct{ PaymentURL string } }
	if err := json.Unmarshal(body, &made); err != nil {
		return 0, nil, err
	}
	status, body, err = send(ctx, "POST", checkout+made.Data.PaymentURL, buyer, url.Values{"decision": {"pay"}})
	if status == http.StatusSeeOther {
		status = http.StatusOK
	}
	return status, body, err
}

func get(ctx context.Context, url string, into any) error {
	status, body, err := send(ctx, "GET", url, nil, nil)
	if err == nil && status != http.StatusOK {
		err = fmt.Errorf("GET %s: %d %s", url, status, short(body))
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(body, into)
}

// post reads the data of an answer of metap into data.
func post(ctx context.Context, url string, as *shop, input, data any) error {
	status, body, err := send(ctx, "POST", url, as, input)
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("POST %s: %d %s", url, status, short(body))
	}
	if data == nil {
		return nil
	}
	return json.Unmarshal(body, &struct{ Data any }{data})
}

func send(ctx context.Context, method, address string, as *shop, input any) (int, []byte, error) {
	var body io.Reader
	content := "application/json"
	if form, ok := input.(url.Values); ok {
		body, content = strings.NewReader(form.Encode()), "application/x-www-form-urlencoded"
	} else if input != nil {
		raw, err := json.Marshal(input)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(raw)
	}
	request, err := http.NewRequestWithContext(ctx, method, address, body)
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Content-Type", content)
	// Every request comes from somebody else, or the rate limit would stop them.
	request.Header.Set("X-Forwarded-For", fmt.Sprintf("9.%d.%d.%d", rand.IntN(256), rand.IntN(256), rand.IntN(256)))
	if as != nil && as.host != "" {
		request.Host = as.host
	}
	if as != nil && as.Tenant != "" {
		request.Header.Set("X-Tenant-ID", as.Tenant)
	}
	if as != nil && as.token != "" {
		request.Header.Set("Authorization", "Bearer "+as.token)
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	return response.StatusCode, raw, err
}

func short(body []byte) string {
	return strings.TrimSpace(string(body[:min(len(body), 200)]))
}

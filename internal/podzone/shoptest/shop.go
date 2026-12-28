// Package shoptest gives tests a workspace with one store, as the service serves it.
package shoptest

import (
	"context"
	"encoding/json"
	"maps"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/audit"
	"github.com/metap-org/metap/pkg/db/migrate"
	"github.com/metap-org/metap/pkg/jobs/queue"
	"github.com/metap-org/metap/pkg/messaging/outmail"
	"github.com/metap-org/metap/pkg/messaging/sms"
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/permission/policypg"
	"github.com/metap-org/metap/pkg/query"
	"github.com/metap-org/metap/pkg/secrets"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/tenant-manager/provision"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/media"
	"github.com/tuannm99/podzone/internal/podzone/media/mediatest"
	"github.com/tuannm99/podzone/internal/podzone/migrations"
	"github.com/tuannm99/podzone/internal/podzone/ordering"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/internal/podzone/views"
	"github.com/tuannm99/podzone/pkg/testkit"
)

// Object is the JSON of a record or an input.
type Object = map[string]any

// Shop is the workspace.
type Shop struct {
	T       *testing.T
	Tenant  uuid.UUID
	Store   uuid.UUID
	Records action.Backend
	Actions *action.Registry
	Admin   *permission.RequestContext
	Files   *mediatest.Files
	Blanks  *blanks.Reader
	Pool    *pgxpool.Pool
	Designs *media.Service
	// Checkouts is how buyers order.
	Checkouts *ordering.Checkouts
	Router    *tenancy.Router
	// Texts has the SMS to buyers.
	Texts *Texts
	// Mails has the mails to buyers.
	Mails *Mails
	// Limits are those of this workspace alone.
	Limits map[string]int64

	worker *queue.Worker
}

// Texts keeps SMS instead of sending them.
type Texts struct {
	Sent []sms.Message
	// Fails is what the provider answers.
	Fails error
}

// Send implements ordering.Texts.
func (t *Texts) Send(_ context.Context, m sms.Message) error {
	if t.Fails == nil {
		t.Sent = append(t.Sent, m)
	}
	return t.Fails
}

// Mails keeps mails instead of sending them.
type Mails struct {
	Sent []outmail.Message
	// Fails is what the mail server answers.
	Fails error
	// Meanwhile happens once, while the next mail goes out.
	Meanwhile func()
}

// Send implements ordering.Mails.
func (m *Mails) Send(_ context.Context, one outmail.Message) error {
	if do := m.Meanwhile; do != nil {
		m.Meanwhile = nil
		do()
	}
	if m.Fails == nil {
		m.Sent = append(m.Sent, one)
	}
	return m.Fails
}

// own gives the workspace its Limits.
type own struct {
	*tenancy.Router
	shop *Shop
}

func (o own) Limit(_ context.Context, _ uuid.UUID, name string, otherwise int64) int64 {
	if limit, ok := o.shop.Limits[name]; ok {
		return limit
	}
	return otherwise
}

// New makes a workspace in a new database.
func New(t *testing.T, database string) *Shop {
	t.Helper()
	ctx := context.Background()
	dsn := testkit.NewDatabase(t, database)
	require.NoError(t, provision.ProductMigrations(migrate.Product{Name: "podzone", FS: migrations.FS})(ctx, dsn))
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	registry := metadata.NewMetadataRegistry()
	require.NoError(t, registry.RegisterAllSubmitted())
	var current atomic.Pointer[metadata.MetadataRegistry]
	current.Store(registry)
	router := tenancy.NewSingleDatabaseRouter(pool, secrets.EnvStore{})
	service := action.WithAudit(router, &current,
		permission.NewPermissionService(policypg.NewPostgresPolicyStore(router)), audit.NewPostgresStore(pool))

	files := &mediatest.Files{}
	s := &Shop{
		T: t, Tenant: uuid.New(), Actions: action.NewRegistry(),
		Files: files, Blanks: &blanks.Reader{Files: files}, Pool: pool,
	}
	s.Records = guard.All(service, own{router, s}, guard.Sends{Texts: true, Mails: true})
	deps := action.Deps{Records: service, Sink: action.NewSink(router)}
	designs := &media.Service{
		Files: s.Files, Templates: s.Blanks, Locker: router, Limits: own{router, s}, Records: service.Trusted(),
	}
	require.NoError(t, designs.Register(s.Actions, deps))
	require.NoError(t, ordering.Register(s.Actions, deps, router, designs))
	require.NoError(t, (&views.Service{Databases: router}).Register(s.Actions, deps))
	s.Designs = designs
	s.Router = router
	s.Checkouts = &ordering.Checkouts{Records: service.Trusted(), Sink: action.NewSink(router)}
	jobs := designs.Jobs()
	maps.Copy(jobs, s.Checkouts.Jobs())
	s.Texts, s.Mails = &Texts{}, &Mails{}
	maps.Copy(jobs, (&ordering.Teller{
		Records: service.Trusted(), Sink: action.NewSink(router), Locker: router, Texts: s.Texts, Mails: s.Mails,
	}).Jobs())
	s.worker = &queue.Worker{Pool: pool, Handlers: jobs, RetryPause: time.Millisecond}
	for _, entity := range registry.Definitions() {
		for _, declared := range entity.Actions {
			require.True(
				t,
				s.Actions.Has(entity.Name, declared.Name),
				"%s.%s has no handler",
				entity.Name,
				declared.Name,
			)
		}
	}
	s.Admin = &permission.RequestContext{
		TenantID: s.Tenant.String(), UserID: uuid.NewString(), Roles: []string{"admin"}, HasRoles: true,
	}
	s.Store = s.Add(entities.Stores, Object{"name": "Main"})
	return s
}

// As is a person who has only this role in the store.
func (s *Shop) As(role string) *permission.RequestContext {
	return &permission.RequestContext{
		TenantID: s.Tenant.String(), UserID: uuid.NewString(), Roles: []string{roles.Member}, HasRoles: true,
		ScopedRoles: []permission.ScopedRole{{
			Role: role, ScopeType: entities.ScopeStore, ScopeID: s.Store.String(),
		}},
	}
}

// Data is v as metap takes it.
func Data(v any) action.Object {
	out, err := action.ToObject(v, nil)
	if err != nil {
		panic(err)
	}
	return out
}

// Plain is v as a client gets it.
func Plain(t *testing.T, v any) Object {
	t.Helper()
	raw, err := json.Marshal(v)
	require.NoError(t, err)
	var out Object
	require.NoError(t, json.Unmarshal(raw, &out))
	return out
}

// Add creates a record.
func (s *Shop) Add(entity string, v Object) uuid.UUID {
	s.T.Helper()
	record, err := s.Records.Create(context.Background(), entity, Data(v), s.Admin, nil)
	require.NoError(s.T, err)
	return record.ID
}

// Move runs a step of the workflow.
func (s *Shop) Move(entity string, id uuid.UUID, to string) error {
	record, err := s.Records.Get(context.Background(), entity, id, s.Admin)
	require.NoError(s.T, err)
	_, err = s.Records.Transition(context.Background(), entity, id,
		action.Move{Action: to, ExpectedVersion: record.Record.Version}, nil, s.Admin, nil)
	return err
}

// Set changes fields.
func (s *Shop) Set(entity string, id uuid.UUID, v Object) error {
	record, err := s.Records.Get(context.Background(), entity, id, s.Admin)
	require.NoError(s.T, err)
	_, err = s.Records.Update(context.Background(), entity, id, record.Record.Version, Data(v), s.Admin, nil)
	return err
}

// Get reads a record.
func (s *Shop) Get(entity string, id uuid.UUID) Object {
	s.T.Helper()
	got, err := s.Records.Get(context.Background(), entity, id, s.Admin)
	require.NoError(s.T, err)
	return Plain(s.T, got.Record.Data)
}

// List reads the records that have id in field.
func (s *Shop) List(entity, field string, id uuid.UUID) []action.Record {
	s.T.Helper()
	list, err := s.Records.List(context.Background(), entity, query.ListInput{
		Limit: 100, Filters: [][2]string{{field, id.String()}},
	}, s.Admin)
	require.NoError(s.T, err)
	return list.Data
}

// Run runs an action.
func (s *Shop) Run(who *permission.RequestContext, entity, name string, id uuid.UUID, in Object) (Object, error) {
	out, err := s.Actions.Invoke(context.Background(), action.Call{
		Entity: entity, Name: name, ID: id, Input: Data(in), RC: who,
	})
	if err != nil {
		return nil, err
	}
	return Plain(s.T, out), nil
}

// Night does the jobs that the workspace gets by a schedule.
func (s *Shop) Night() {
	s.T.Helper()
	for _, schedule := range ordering.Schedules() {
		_, err := s.Pool.Exec(context.Background(), `
			INSERT INTO meta_queue_jobs (id, tenant_id, kind, payload) VALUES (gen_random_uuid(), $1, $2, $3)`,
			s.Tenant, schedule.Kind, queue.Slot{At: time.Now()})
		require.NoError(s.T, err)
	}
	s.Work()
}

// Work does all jobs that wait.
func (s *Shop) Work() {
	s.T.Helper()
	ctx := context.Background()
	for {
		_, err := queue.Move(ctx, s.Pool, s.Pool, 100)
		require.NoError(s.T, err)
		worked, err := s.worker.RunOne(ctx)
		require.NoError(s.T, err)
		if !worked {
			return
		}
	}
}

// Later does all jobs, also those that wait for a later time.
func (s *Shop) Later() {
	s.T.Helper()
	ctx := context.Background()
	_, err := queue.Move(ctx, s.Pool, s.Pool, 100)
	require.NoError(s.T, err)
	_, err = s.Pool.Exec(ctx, `UPDATE meta_queue_jobs SET available_at = now() WHERE available_at > now()`)
	require.NoError(s.T, err)
	s.Work()
}

// Product makes an active product with one variant for each color, and returns the variants after it.
func (s *Shop) Product(
	title, kind, cost, price string, more Object, colors ...string,
) (product uuid.UUID, variants []uuid.UUID) {
	s.T.Helper()
	data := Object{"storeId": s.Store, "title": title, "productType": kind, "currency": "USD"}
	for field, value := range more {
		data[field] = value
	}
	product = s.Add(entities.Products, data)
	if len(colors) == 0 {
		colors = []string{""}
	}
	for _, color := range colors {
		variant := Object{
			"storeId": s.Store, "productId": product, "sku": title + color, "retailPrice": json.Number(price),
		}
		if color != "" {
			variant["color"] = color
		}
		if cost != "" {
			variant["baseCost"] = json.Number(cost)
		}
		variants = append(variants, s.Add(entities.Variants, variant))
	}
	require.NoError(s.T, s.Move(entities.Products, product, entities.ActivateProduct))
	return product, variants
}

// Partner makes a partner that ships to the US.
func (s *Shop) Partner(name, cost string, shipping string, types ...string) uuid.UUID {
	s.T.Helper()
	return s.Add(entities.Partners, Object{
		"name": name, "partnerType": "print_on_demand", "baseFulfillmentCost": json.Number(cost),
		"supportedProductTypes": types, "slaDays": 3,
		"shippingCostRules": []Object{{"region": "us", "cost": json.Number(shipping)}},
	})
}

// Order is the input of an order of one piece of each variant.
func (s *Shop) Order(variants ...uuid.UUID) Object {
	lines := []Object{}
	for _, id := range variants {
		lines = append(lines, Object{"variantId": id, "quantity": 1})
	}
	return Object{
		"storeId": s.Store, "requestId": uuid.NewString(), "customerName": "Alex POD",
		"email": "alex@example.com", "phone": "555", "addressLine1": "1 Main St", "city": "Austin",
		"country": "us", "lines": lines,
	}
}

// Place makes an order.
func (s *Shop) Place(in Object) uuid.UUID {
	s.T.Helper()
	out, err := s.Run(s.As(roles.Operator), entities.Orders, entities.ActionPlace, uuid.Nil, in)
	require.NoError(s.T, err)
	return uuid.MustParse(out["id"].(string))
}

// RequireError checks the status of a refusal and the field that it is about.
func RequireError(t *testing.T, err error, status int, field string, args ...any) {
	t.Helper()
	failure, ok := action.AsError(err)
	require.True(t, ok, "%v %v", err, args)
	require.EqualValues(t, status, failure.Status, "%v %v", failure, args)
	if field != "" {
		require.Contains(t, failure.FieldErrors, field, args...)
	}
}

// OpenShop lets buyers order at an address. Shipping is 5 dollars to the US and 12 elsewhere.
func (s *Shop) OpenShop(address string) {
	s.T.Helper()
	require.NoError(s.T, s.Set(entities.Stores, s.Store, Object{
		"shopAddress": address, "shippingPrices": []Object{
			{
				"region":   "US",
				"currency": "usd",
				"price":    5,
			}, {"region": "worldwide", "currency": "USD", "price": "12.00"},
		},
	}))
	require.NoError(s.T, s.Move(entities.Stores, s.Store, "activate"))
}

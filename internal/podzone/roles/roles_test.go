package roles_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/bootstrap"
	"github.com/metap-org/metap/pkg/db/migrate"
	"github.com/metap-org/metap/pkg/metadata"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/permission/policypg"
	"github.com/metap-org/metap/pkg/query"
	"github.com/metap-org/metap/pkg/reconciler"
	"github.com/metap-org/metap/pkg/secrets"
	"github.com/metap-org/metap/pkg/tenancy"
	"github.com/metap-org/tenant-manager/provision"
	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/guard"
	"github.com/tuannm99/podzone/internal/podzone/migrations"
	"github.com/tuannm99/podzone/internal/podzone/roles"
	"github.com/tuannm99/podzone/pkg/testkit"
)

// Two entities that only exist here: a product, and its variants. They have none of the rules of the real
// ones, which package ordering tests.
const (
	products = "pod.test_products"
	variants = "pod.test_variants"
)

func productEntity() metadata.EntityDefinition {
	return entities.StoreRecord(metadata.EntityDefinition{
		Name: products, Label: "Product",
		TableName: reconciler.QualifiedTableNameIn(products, entities.Schema),
		Fields: []metadata.EntityField{
			metadata.NewField("name", "Name", metadata.KindString).Require().Uniq().Sort(),
			metadata.EnumField("status", "Status", "draft", "active").Index(),
		},
		ListViews: []metadata.EntityListView{{Name: "default", Label: "All", Fields: []string{"name"}, MaxLimit: 100}},
		Workflow: &metadata.EntityWorkflow{
			StateField: "status", InitialState: "draft", TerminalStates: []string{},
			Transitions: []metadata.WorkflowTransition{metadata.Transition("activate", "draft", "active", "Activate")},
		},
	})
}

func variantEntity() metadata.EntityDefinition {
	return entities.StoreRecord(metadata.EntityDefinition{
		Name: variants, Label: "Variant",
		TableName: reconciler.QualifiedTableNameIn(variants, entities.Schema),
		Fields: []metadata.EntityField{
			metadata.NewField("name", "Name", metadata.KindString).Require(),
			entities.SameStoreRef("productId", "Product", products, "name"),
		},
		ListViews: []metadata.EntityListView{{Name: "default", Label: "All", Fields: []string{"name"}, MaxLimit: 100}},
	})
}

type workspace struct {
	t           *testing.T
	id          uuid.UUID
	pool        *pgxpool.Pool
	registry    *metadata.MetadataRegistry
	permissions *permission.PermissionService
	records     action.Backend
}

// newWorkspace makes a database the way tenant-manager does.
func newWorkspace(t *testing.T, database string, extra ...metadata.EntityDefinition) *workspace {
	t.Helper()
	ctx := context.Background()
	dsn := testkit.NewDatabase(t, database)
	up := provision.ProductMigrations(migrate.Product{Name: "podzone", FS: migrations.FS})
	require.NoError(t, up(ctx, dsn))
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	w := &workspace{t: t, id: uuid.New(), pool: pool, registry: metadata.NewMetadataRegistry()}
	require.NoError(t, w.registry.RegisterAllSubmitted())
	for _, entity := range extra {
		require.NoError(t, w.registry.Register(entity))
		_, err := reconciler.ReconcileWithScope(ctx, pool, uuid.Nil, entity, nil, reconciler.ScopeAllTenants)
		require.NoError(t, err)
	}
	router := tenancy.NewSingleDatabaseRouter(pool, secrets.EnvStore{})
	w.permissions = permission.NewPermissionService(policypg.NewPostgresPolicyStore(router))
	var current atomic.Pointer[metadata.MetadataRegistry]
	current.Store(w.registry)
	w.records = guard.StoreRecord{Backend: action.NewService(router, &current, w.permissions)}
	return w
}

func (w *workspace) apply(declaration bootstrap.Bootstrap) bootstrap.Result {
	w.t.Helper()
	result, err := bootstrap.Apply(context.Background(), bootstrap.Deps{
		Registry: w.registry, Policies: w.permissions,
	}, w.id, declaration, bootstrap.Options{})
	require.NoError(w.t, err)
	return result
}

// person has roles in the workspace, and roles in one store when it is not nil.
func (w *workspace) person(wide []string, store uuid.UUID, inStore ...string) *permission.RequestContext {
	rc := &permission.RequestContext{
		TenantID: w.id.String(), UserID: uuid.NewString(), Roles: wide, HasRoles: true,
	}
	for _, role := range inStore {
		rc.ScopedRoles = append(rc.ScopedRoles, permission.ScopedRole{
			Role: role, ScopeType: entities.ScopeStore, ScopeID: store.String(),
		})
	}
	return rc
}

func (w *workspace) add(entity string, data action.Object) uuid.UUID {
	w.t.Helper()
	record, err := w.records.Create(context.Background(), entity, data, w.person([]string{"admin"}, uuid.Nil), nil)
	require.NoError(w.t, err)
	return record.ID
}

// can returns the letters of what who may do with a fresh record: read, list, create, update,
// change its status (transition) and delete.
func (w *workspace) can(who *permission.RequestContext, entity string, data func() action.Object, move string) string {
	w.t.Helper()
	ctx := context.Background()
	id := w.add(entity, data())
	allowed := ""
	try := func(letter string, err error) {
		if err == nil {
			allowed += letter
		}
	}
	_, err := w.records.Get(ctx, entity, id, who)
	try("r", err)
	list, err := w.records.List(ctx, entity, query.ListInput{Limit: 100}, who)
	for _, record := range list.Data {
		if err == nil && record.ID == id {
			allowed += "l"
		}
	}
	_, err = w.records.Create(ctx, entity, data(), who, nil)
	try("c", err)
	_, err = w.records.Update(ctx, entity, id, 1, action.Object{"name": raw(uuid.NewString())}, who, nil)
	try("u", err)
	if move != "" {
		id = w.add(entity, data())
		_, err = w.records.Transition(ctx, entity, id, action.Move{Action: move, ExpectedVersion: 1}, nil, who, nil)
		try("t", err)
	}
	id = w.add(entity, data())
	_, err = w.records.Delete(ctx, entity, id, 1, who, nil)
	try("d", err)
	return allowed
}

func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func TestANewWorkspaceHasTheDeclaredRoles(t *testing.T) {
	w := newWorkspace(t, "roles_declared")
	declaration := roles.Declaration()
	result := w.apply(declaration)
	require.Zero(t, result.PoliciesCreated, "a migration must add what the declaration has")

	var policies int
	var names []string
	require.NoError(t, w.pool.QueryRow(context.Background(),
		`SELECT (SELECT count(*) FROM meta_policies), (SELECT array_agg(name::text) FROM meta_roles WHERE NOT builtin)`,
	).Scan(&policies, &names))
	require.Equal(t, result.PoliciesExisting, policies, "a migration adds more than the declaration has")
	require.ElementsMatch(t, declaration.Roles, names)
}

// What each role may do with each entity: in its own store, and in another one.
func TestARoleReachesItsOwnStoreOnly(t *testing.T) {
	w := newWorkspace(t, "roles_matrix", productEntity(), variantEntity())
	w.apply(bootstrap.Bootstrap{
		Roles:  roles.InStore,
		Grants: append(roles.StoreRecords(products, roles.Designer), roles.StoreRecords(variants)...),
	})
	mine := w.add(entities.Stores, action.Object{"name": raw("Mine")})
	other := w.add(entities.Stores, action.Object{"name": raw("Other")})
	in := func(store uuid.UUID) func() action.Object {
		return func() action.Object {
			return action.Object{"name": raw(uuid.NewString()), entities.StoreField: raw(store)}
		}
	}
	partner := func() action.Object {
		name := uuid.NewString()
		return action.Object{"name": raw(name), "partnerCode": raw(name), "partnerType": raw("fulfillment")}
	}

	people := map[string]*permission.RequestContext{
		"nobody":     w.person(nil, uuid.Nil),
		roles.Member: w.person([]string{roles.Member}, uuid.Nil),
		"admin":      w.person([]string{"admin"}, uuid.Nil),
	}
	for _, role := range roles.InStore {
		people[role] = w.person([]string{roles.Member}, mine, role)
	}
	tested := map[string]map[string]string{
		entities.Partners: {
			"admin": "rlcutd", "member": "rl", "store_manager": "rl", "designer": "rl", "operator": "rl", "viewer": "rl",
		},
		products: {
			"admin":         "rlcutd",
			"store_manager": "rlcutd",
			"designer":      "rlcutd",
			"operator":      "rl",
			"viewer":        "rl",
		},
		variants: {"admin": "rlcud", "store_manager": "rlcud", "designer": "rl", "operator": "rl", "viewer": "rl"},
		// Tested below: a person has a role in a store that exists.
		entities.Stores: nil,
		// Tested on the policies themselves in TestTheRolesOfProductsAndOrders.
		entities.Products: nil, entities.Variants: nil, entities.Orders: nil,
		entities.OrderContacts: nil, entities.OrderNotes: nil, entities.OrderLines: nil, entities.Fulfillments: nil,
		entities.Pictures: nil, entities.Designs: nil, entities.Revisions: nil, entities.Images: nil,
		entities.Checkouts: nil, entities.Refunds: nil,
	}
	for _, entity := range w.registry.Definitions() {
		expected, known := tested[entity.Name]
		require.True(t, known, "say here what each role may do with %s", entity.Name)
		if expected == nil {
			continue
		}
		move := ""
		if entity.Workflow != nil {
			move = entity.Workflow.Transitions[0].Action
		}
		for name, who := range people {
			if entity.Name == entities.Partners {
				require.Equal(t, expected[name], w.can(who, entity.Name, partner, move), "%s on partners", name)
				continue
			}
			require.Equal(t, expected[name], w.can(who, entity.Name, in(mine), move), "%s on %s", name, entity.Name)
			elsewhere := ""
			if name == "admin" {
				elsewhere = expected[name]
			}
			require.Equal(t, elsewhere, w.can(who, entity.Name, in(other), move),
				"%s on %s of another store", name, entity.Name)
		}
	}

	ctx := context.Background()
	for name, who := range people {
		list, err := w.records.List(ctx, entities.Stores, query.ListInput{Limit: 100}, who)
		var seen []uuid.UUID
		for _, store := range list.Data {
			seen = append(seen, store.ID)
		}
		if len(who.ScopedRoles) > 0 {
			require.NoError(t, err)
			require.Equal(t, []uuid.UUID{mine}, seen, name)
		} else if name != "admin" {
			require.Empty(t, seen, name)
		}
		_, err = w.records.Create(ctx, entities.Stores, action.Object{"name": raw("New of " + name)}, who, nil)
		require.Equal(t, name == "admin", err == nil, "%s makes a store: %v", name, err)
	}
	for _, role := range roles.InStore {
		for _, store := range []uuid.UUID{mine, other} {
			current, err := w.records.Get(ctx, entities.Stores, store, w.person([]string{"admin"}, uuid.Nil))
			require.NoError(t, err)
			_, err = w.records.Update(ctx, entities.Stores, store, current.Record.Version,
				action.Object{"description": raw("by " + role)}, people[role], nil)
			require.Equal(
				t,
				role == roles.StoreManager && store == mine,
				err == nil,
				"%s changes a store: %v",
				role,
				err,
			)
			_, err = w.records.Delete(ctx, entities.Stores, store, current.Record.Version, people[role], nil)
			require.Error(t, err, "%s deletes a store", role)
		}
	}
}

func TestARecordStaysInItsStore(t *testing.T) {
	w := newWorkspace(t, "roles_store_record", productEntity(), variantEntity())
	ctx := context.Background()
	admin := w.person([]string{"admin"}, uuid.Nil)
	a := w.add(entities.Stores, action.Object{"name": raw("A")})
	b := w.add(entities.Stores, action.Object{"name": raw("B")})
	shirt := func(store uuid.UUID) action.Object {
		return action.Object{"name": raw("Shirt"), entities.StoreField: raw(store)}
	}
	inA, inB := w.add(products, shirt(a)), w.add(products, shirt(b))

	_, err := w.records.Create(ctx, products, shirt(a), admin, nil)
	require.Error(t, err, "a name is unique in a store")
	_, err = w.records.Create(ctx, products, action.Object{"name": raw("Hat")}, admin, nil)
	require.Error(t, err, "a record needs a store")
	_, err = w.records.Update(ctx, products, inA, 1, action.Object{entities.StoreField: raw(b)}, admin, nil)
	require.Error(t, err, "a record moves to another store")
	_, err = w.records.Transition(ctx, products, inA, action.Move{Action: "activate", ExpectedVersion: 1},
		action.Object{entities.StoreField: raw(b)}, admin, nil)
	require.Error(t, err, "a record moves with a change of status")
	_, err = w.records.Update(ctx, products, inA, 1,
		action.Object{entities.StoreField: raw(strings.ToUpper(a.String())), "name": raw("Cap")}, admin, nil)
	require.NoError(t, err, "the same store may be sent")

	variant := func(product uuid.UUID) action.Object {
		return action.Object{"name": raw("Red"), entities.StoreField: raw(a), "productId": raw(product)}
	}
	w.add(variants, variant(inA))
	_, err = w.records.Create(ctx, variants, variant(inB), admin, nil)
	require.Error(t, err, "a variant of a product of another store")
}

func TestTheRolesOfProductsAndOrders(t *testing.T) {
	w := newWorkspace(t, "roles_products_orders")
	store := uuid.New()
	// The letters are read, create, update, delete and transition.
	for entity, expected := range map[string]map[string]string{
		entities.Products:      {"store_manager": "rcudt", "designer": "rcudt", "operator": "r", "viewer": "r"},
		entities.Variants:      {"store_manager": "rcudt", "designer": "rcudt", "operator": "r", "viewer": "r"},
		entities.Orders:        {"store_manager": "rcu", "designer": "r", "operator": "rcu", "viewer": "r"},
		entities.OrderLines:    {"store_manager": "rcu", "designer": "r", "operator": "rcu", "viewer": "r"},
		entities.Fulfillments:  {"store_manager": "rcu", "designer": "r", "operator": "rcu", "viewer": "r"},
		entities.Pictures:      {"store_manager": "rcu", "designer": "rcu", "operator": "r", "viewer": "r"},
		entities.Designs:       {"store_manager": "rcu", "designer": "rcu", "operator": "r", "viewer": "r"},
		entities.Revisions:     {"store_manager": "rcu", "designer": "rcu", "operator": "r", "viewer": "r"},
		entities.Images:        {"store_manager": "rcu", "designer": "rcu", "operator": "r", "viewer": "r"},
		entities.OrderContacts: {"store_manager": "rcu", "designer": "", "operator": "rcu", "viewer": ""},
		entities.Refunds:       {"store_manager": "rcu", "designer": "", "operator": "rcu", "viewer": ""},
		entities.Checkouts:     {"store_manager": "ru", "designer": "", "operator": "ru", "viewer": ""},
		entities.OrderNotes:    {"store_manager": "rcu", "designer": "", "operator": "rcu", "viewer": ""},
	} {
		people := map[string]*permission.RequestContext{roles.Member: w.person([]string{roles.Member}, uuid.Nil)}
		for _, role := range roles.InStore {
			people[role] = w.person([]string{roles.Member}, store, role)
		}
		for name, who := range people {
			allowed := ""
			for _, check := range []struct {
				letter string
				may    func(context.Context, *permission.RequestContext, string) (permission.PermissionDecision, error)
			}{
				{"r", w.permissions.CanReadEntity},
				{"c", w.permissions.CanCreateEntity},
				{"u", w.permissions.CanUpdateEntity},
				{"d", w.permissions.CanDeleteEntity},
				{"t", w.permissions.CanTransitionEntity},
			} {
				decision, err := check.may(context.Background(), who, entity)
				require.NoError(t, err)
				if decision.Allowed {
					allowed += check.letter
				}
			}
			require.Equal(t, expected[name], allowed, "%s on %s", name, entity)
		}
	}
}

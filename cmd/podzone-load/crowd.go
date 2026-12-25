package main

import (
	"context"
	"crypto/md5" //nolint:gosec // The same as md5() in stores.sql, which only makes ids.
	_ "embed"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"
)

// crowd is all shops as their buyers see them. A few of them have most visits, as in the real world.
type crowd struct {
	// workspaces have somebody who is signed in. The first one is large.
	workspaces []*shop
	shops      []guest
	// star is a shop that nobody visited until all do at once.
	star guest
}

// guest is somebody at a shop.
type guest struct {
	host, address, product, variant string
}

// steep is how much more the first shops get: the first tenth has about two thirds of the visits.
const steep = 1.1

var (
	//go:embed stores.sql
	storesSQL string
	//go:embed orders.sql
	ordersSQL string
)

// gather gives each workspace its shops and the first one its orders. All are copies, straight in the database, as
// the way through podzone would take hours. It makes only what is missing.
func (w *watch) gather(ctx context.Context, workspaces []*shop, stores, orders int) (*crowd, error) {
	found := make([][]guest, len(workspaces))
	group, inner := errgroup.WithContext(ctx)
	group.SetLimit(4)
	for i, one := range workspaces {
		group.Go(func() error {
			of := 0
			if i == 0 {
				of = orders
			}
			var err error
			found[i], err = w.copies(inner, one, stores, of)
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	all := &crowd{workspaces: workspaces}
	for _, guests := range found {
		all.shops = append(all.shops, guests...)
	}
	// The same shops are the popular ones in each run.
	rand.New(rand.NewPCG(1, 2)).Shuffle(len(all.shops), func(i, j int) { //nolint:gosec // No secret.
		all.shops[i], all.shops[j] = all.shops[j], all.shops[i]
	})
	all.star = all.shops[len(all.shops)/2+rand.IntN((len(all.shops)+1)/2)]
	return all, nil
}

func (w *watch) copies(ctx context.Context, of *shop, stores, orders int) ([]guest, error) {
	conn, err := w.open(ctx, of)
	if err != nil {
		return nil, err
	}
	defer conn.Close(context.WithoutCancel(ctx)) //nolint:errcheck // All is committed.
	if err := copyRows(ctx, conn, "pod.pod_stores", storesSQL, of.Store, stores-1); err != nil {
		return nil, err
	}
	if err := copyRows(ctx, conn, "pod.pod_orders", ordersSQL, of.Order, orders); err != nil {
		return nil, err
	}
	var product uuid.UUID
	if err := conn.QueryRow(ctx, `SELECT "productId" FROM pod.pod_variants WHERE id = $1`, of.Variant).
		Scan(&product); err != nil {
		return nil, err
	}
	host := of.Address + ".localhost"
	guests := []guest{{host: host, address: of.Address, product: product.String(), variant: of.Variant}}
	for n := 1; n < stores; n++ {
		guests = append(guests, guest{
			host: host, address: fmt.Sprintf("%s-%d", of.Address, n),
			product: copyOf(product.String(), n), variant: copyOf(of.Variant, n),
		})
	}
	return guests, nil
}

// copyRows makes the copies of a row and of all that belongs to it, unless the last one is there.
func copyRows(ctx context.Context, conn *pgx.Conn, table, statements, id string, count int) error {
	if count < 1 {
		return nil
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		var there bool
		err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT FROM "+table+" WHERE id = $1)", copyOf(id, count)).Scan(&there)
		if err != nil || there {
			return err
		}
		for one := range strings.SplitSeq(statements, ";\n") {
			if strings.TrimSpace(one) == "" {
				continue
			}
			if _, err := tx.Exec(ctx, one, id, count); err != nil {
				return fmt.Errorf("copies in %s: %w", table, err)
			}
		}
		return nil
	})
}

// copyOf is the id that the SQL gives to the nth copy.
func copyOf(id string, n int) string {
	return uuid.UUID(md5.Sum(fmt.Appendf(nil, "%s:%d", id, n))).String() //nolint:gosec // See above.
}

func (w *watch) open(ctx context.Context, of *shop) (*pgx.Conn, error) {
	config := w.postgres.Config()
	config.Database = "tenant_" + strings.ReplaceAll(of.Tenant, "-", "")
	return pgx.ConnectConfig(ctx, config)
}

// unlimited takes the limit for signed-in requests away from the workspaces of the load, as a few of them stand for
// many people. It is what `tenant-manager limit-tenant` does, and podzone knows it after half a minute.
func (w *watch) unlimited(ctx context.Context, workspaces []*shop) error {
	config := w.postgres.Config()
	config.Database = "tenant_manager"
	conn, err := pgx.ConnectConfig(ctx, config)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx)) //nolint:errcheck // All is committed.
	ids := make([]string, 0, len(workspaces))
	for _, one := range workspaces {
		ids = append(ids, one.Tenant)
	}
	done, err := conn.Exec(ctx, `UPDATE tm.tm_tenants
		SET limits = coalesce(limits, '{}') || '{"requestsPerSecond": 0}', updated_at = now()
		WHERE id = ANY($1::uuid[]) AND limits->'requestsPerSecond' IS DISTINCT FROM '0'`, ids)
	if err == nil && done.RowsAffected() > 0 {
		time.Sleep(35 * time.Second)
	}
	return err
}

// open asks for each page once.
func (c *crowd) open(ctx context.Context, entrances []string) error {
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(16)
	for i, at := range c.shops {
		for _, page := range []string{"", "/products/" + at.product} {
			group.Go(func() error {
				path := entrances[i%len(entrances)] + "/public/shops/" + at.address + page
				status, body, err := send(ctx, "GET", path, &shop{host: at.host}, nil)
				if err == nil && status != http.StatusOK {
					err = fmt.Errorf("GET %s: %d %s", path, status, short(body))
				}
				return err
			})
		}
	}
	return group.Wait()
}

// visitor picks a shop for each visit.
func (c *crowd) visitor() func() guest {
	source := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())) //nolint:gosec // No secret.
	pick := rand.NewZipf(source, steep, 1, uint64(len(c.shops)-1))
	return func() guest { return c.shops[pick.Uint64()] }
}

// visit is one request of a buyer who looks around.
func visit(ctx context.Context, entrance string, at guest) (int, []byte, error) {
	path := "/public/shops/" + at.address
	switch dice := rand.IntN(100); {
	case dice < 35:
		path += "/products/" + at.product
	case dice < 38:
		path += "?search=tee"
	}
	return send(ctx, "GET", entrance+path, &shop{host: at.host}, nil)
}

// day is what comes through the entrance: of 1,000 requests, 945 are visits, 50 are of teams and 5 are of buyers who
// order and pay.
func day(ctx context.Context, entrance string, at guest, team *shop) (int, []byte, error) {
	dice := rand.IntN(1000)
	if dice < 945 {
		return visit(ctx, entrance, at)
	}
	if dice >= 995 {
		return buy(ctx, entrance, at)
	}
	as := *team
	as.host, as.Tenant = team.Address+".localhost", ""
	path := "/api/pod.orders/" + team.Order
	if dice < 970 {
		path = "/api/pod.orders?limit=20"
	}
	return send(ctx, "GET", entrance+path, &as, nil)
}

// peak is what comes when somebody with many followers names a shop. One in 100 requests is an order.
func peak(ctx context.Context, entrance string, at guest) (int, []byte, error) {
	if rand.IntN(100) == 0 {
		return buy(ctx, entrance, at)
	}
	return visit(ctx, entrance, at)
}

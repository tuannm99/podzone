package templates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/metap-org/metap/pkg/storage"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

// Owner takes the place of a workspace in the storage keys of the files.
var Owner = uuid.MustParse("7e3a1a5e-0000-4000-8000-000000000001")

// ErrNotFound is returned for an unknown template.
var ErrNotFound = errors.New("the product template does not exist")

// listLifetime is how long a new import may take to show up.
const listLifetime = 30 * time.Second

// Catalog reads the templates of the service. A template never changes, so it is read once.
type Catalog struct {
	// Pool is the database of the service, not that of a workspace.
	Pool *pgxpool.Pool

	mu     sync.Mutex
	byID   map[uuid.UUID]design.Template
	latest []design.Template
	listed time.Time
}

// Latest returns the newest version of each template, by name.
func (c *Catalog) Latest(ctx context.Context) ([]design.Template, error) {
	c.mu.Lock()
	latest, fresh := c.latest, time.Since(c.listed) < listLifetime
	c.mu.Unlock()
	if fresh {
		return latest, nil
	}
	rows, err := c.Pool.Query(ctx, `
		SELECT content FROM (
			SELECT DISTINCT ON (key) key, content FROM pod.mockup_templates ORDER BY key, version DESC
		) latest ORDER BY content->>'name', key`)
	if err != nil {
		return nil, err
	}
	if latest, err = pgx.CollectRows(rows, pgx.RowTo[design.Template]); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.latest, c.listed = latest, time.Now()
	return latest, nil
}

// Get returns any version, or ErrNotFound.
func (c *Catalog) Get(ctx context.Context, id uuid.UUID) (design.Template, error) {
	c.mu.Lock()
	known, ok := c.byID[id]
	c.mu.Unlock()
	if ok {
		return known, nil
	}
	var found design.Template
	err := c.Pool.QueryRow(ctx, `SELECT content FROM pod.mockup_templates WHERE id = $1`, id).Scan(&found)
	if errors.Is(err, pgx.ErrNoRows) {
		return design.Template{}, ErrNotFound
	}
	if err != nil {
		return design.Template{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.byID == nil {
		c.byID = map[uuid.UUID]design.Template{}
	}
	c.byID[id] = found
	return found, nil
}

// Import stores the template of a folder. The same content again changes nothing, and other content with
// the same key becomes a new version.
func (c *Catalog) Import(ctx context.Context, objects storage.ObjectStore, folder string) (created bool, err error) {
	template, files, err := Read(folder)
	if err != nil {
		return false, err
	}
	version, latest := 0, design.Template{}
	err = c.Pool.QueryRow(
		ctx,
		`SELECT version, content FROM pod.mockup_templates WHERE key = $1 ORDER BY version DESC LIMIT 1`,
		template.Key,
	).Scan(&version, &latest)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	template.ID = latest.ID
	if same, err := sameContent(latest, *template); same || err != nil {
		return false, err
	}
	template.ID = uuid.New()
	for _, file := range files {
		if err := objects.Put(ctx, Owner, file.Key, file.Data, file.ContentType); err != nil {
			return false, err
		}
	}
	// Two imports at once: the second one breaks the unique key and is run again by hand.
	_, err = c.Pool.Exec(
		ctx, `INSERT INTO pod.mockup_templates (id, key, version, content) VALUES ($1, $2, $3, $4)`,
		template.ID, template.Key, version+1, template,
	)
	return err == nil, err
}

func sameContent(a, b design.Template) (bool, error) {
	left, err := json.Marshal(a)
	if err != nil {
		return false, err
	}
	right, err := json.Marshal(b)
	return bytes.Equal(left, right), err
}

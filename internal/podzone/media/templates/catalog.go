package templates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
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

// importVersion changes when Read makes something else of the same folder.
const importVersion = "1"

// Import stores the template of a folder. An unchanged folder is not read again, and a changed one with the
// same key becomes a new version.
func (c *Catalog) Import(ctx context.Context, objects storage.ObjectStore, folder string) (created bool, err error) {
	source, err := hashFolder(folder)
	if err != nil {
		return false, err
	}
	var known bool
	if err := c.Pool.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM (
			SELECT DISTINCT ON (key) source FROM pod.mockup_templates ORDER BY key, version DESC
		) latest WHERE source = $1)`, source).Scan(&known); err != nil || known {
		return false, err
	}
	template, files, err := Read(folder)
	if err != nil {
		return false, err
	}
	template.ID = uuid.New()
	for _, file := range files {
		if err := objects.Put(ctx, Owner, file.Key, file.Data, file.ContentType); err != nil {
			return false, err
		}
	}
	// Two imports at once: the second one breaks the unique key and is run again by hand.
	_, err = c.Pool.Exec(ctx, `
		INSERT INTO pod.mockup_templates (id, key, version, content, source)
		SELECT $1, $2, coalesce(max(version), 0) + 1, $3, $4 FROM pod.mockup_templates WHERE key = $2`,
		template.ID, template.Key, template, source,
	)
	return err == nil, err
}

func hashFolder(folder string) (string, error) {
	sum := sha256.New()
	_, _ = io.WriteString(sum, importVersion)
	root := os.DirFS(folder)
	err := fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(sum, "\n%q %x", path, sha256.Sum256(data))
		return nil
	})
	return hex.EncodeToString(sum.Sum(nil)), err
}

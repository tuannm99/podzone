package templates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	// Files are shared by all cells, while each has a database of its own. So a template has the same id in all, and a
	// workspace that moves finds those that its designs use. nil uses the database only.
	Files storage.ObjectStore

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
		// Another cell can have older versions than this one.
		found, err = c.published(ctx, id.String())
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
func (c *Catalog) Import(ctx context.Context, folder string) (created bool, err error) {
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
	template, err := c.published(ctx, source)
	if errors.Is(err, ErrNotFound) {
		template, err = c.read(ctx, folder, source)
	}
	if err != nil {
		return false, err
	}
	// The id is there when a folder went back to what it was. Then the old one is the newest again.
	// Two imports at once: the second one breaks the unique key and is run again by hand.
	_, err = c.Pool.Exec(ctx, `
		INSERT INTO pod.mockup_templates AS had (id, key, version, content, source)
		SELECT $1, $2, coalesce(max(version), 0) + 1, $3, $4 FROM pod.mockup_templates WHERE key = $2
		ON CONFLICT (id) DO UPDATE SET version = excluded.version`,
		template.ID, template.Key, template, source,
	)
	return err == nil, err
}

func (c *Catalog) read(ctx context.Context, folder, source string) (design.Template, error) {
	none := design.Template{}
	template, files, err := Read(folder)
	if err != nil {
		return none, err
	}
	// Two cells that import at the same time make the same id.
	template.ID = uuid.NewSHA1(Owner, []byte(source))
	for _, file := range files {
		if err := c.Files.Put(ctx, Owner, file.Key, file.Data, file.ContentType); err != nil {
			return none, err
		}
	}
	return *template, nil
}

// Publish puts all templates where other cells find them, by id and by what they were made of.
func (c *Catalog) Publish(ctx context.Context) error {
	rows, err := c.Pool.Query(ctx, `SELECT content, source FROM pod.mockup_templates ORDER BY version`)
	if err != nil {
		return err
	}
	type stored struct {
		Content design.Template
		Source  string
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[stored])
	if err != nil {
		return err
	}
	for _, one := range all {
		for _, name := range []string{one.Content.ID.String(), one.Source} {
			if there, err := c.Files.Exists(ctx, Owner, publishedAt(name)); err != nil {
				return err
			} else if there {
				continue
			}
			content, err := json.Marshal(one.Content)
			if err != nil {
				return err
			}
			if err := c.Files.Put(ctx, Owner, publishedAt(name), content, "application/json"); err != nil {
				return err
			}
		}
	}
	return nil
}

func publishedAt(name string) string { return "catalog/" + name + ".json" }

func (c *Catalog) published(ctx context.Context, name string) (design.Template, error) {
	var found design.Template
	if c.Files == nil {
		return found, ErrNotFound
	}
	content, ok, err := c.Files.Get(ctx, Owner, publishedAt(name))
	if err != nil {
		return found, err
	}
	if !ok {
		return found, ErrNotFound
	}
	return found, json.Unmarshal(content, &found)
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

package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/storage"

	"github.com/tuannm99/podzone/internal/catalog/blanks"
	"github.com/tuannm99/podzone/internal/podzone/domain/design"
)

// importVersion changes when Read makes something else of the same folder.
const importVersion = "1"

// Import publishes the blank product of a folder, and tells whether it is another version than before. An unchanged
// folder is not read again. Only one import may run at a time.
func Import(ctx context.Context, files storage.ObjectStore, folder string) (changed bool, err error) {
	source, err := hashFolder(folder)
	if err != nil {
		return false, err
	}
	template, err := blanks.MadeOf(ctx, files, source)
	if errors.Is(err, blanks.ErrNotFound) {
		template, err = publish(ctx, files, folder, source)
	}
	if err != nil {
		return false, err
	}
	latest, err := blanks.FromFolders.Read(ctx, files)
	if err != nil || latest[template.Key] == template.ID {
		return false, err
	}
	latest[template.Key] = template.ID
	return true, blanks.FromFolders.Write(ctx, files, latest)
}

func publish(ctx context.Context, files storage.ObjectStore, folder, source string) (design.Template, error) {
	template, layers, err := Read(folder)
	if err != nil {
		return design.Template{}, err
	}
	// The same folder has the same id everywhere.
	template.ID = uuid.NewSHA1(blanks.Owner, []byte(source))
	for _, file := range layers {
		if err := files.Put(ctx, blanks.Owner, file.Key, file.Data, file.ContentType); err != nil {
			return design.Template{}, err
		}
	}
	return *template, blanks.Publish(ctx, files, *template, source)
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

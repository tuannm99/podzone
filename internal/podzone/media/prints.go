package media

import (
	"context"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"

	"github.com/tuannm99/podzone/internal/podzone/domain/design"
	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/ordering"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

// PrintFiles are the files that a partner prints for a revision, one for each side. The caller must be
// allowed to read them.
func (s *Service) PrintFiles(ctx context.Context, a *action.Ctx, revision uuid.UUID) ([]ordering.PrintFile, error) {
	of, err := records.One[revisionData](ctx, a.Records, a.RC, entities.Revisions, revision)
	if err != nil {
		return nil, err
	}
	images, err := imagesOf(ctx, a, revision)
	if err != nil {
		return nil, err
	}
	var files []ordering.PrintFile
	for _, image := range images {
		d := image.Data
		if d.Kind != design.KindPrint || d.Status != design.ImageDone {
			continue
		}
		url, err := s.Files.DownloadURL(ctx, a.Tenant, d.key(), fileName(of.Data.Title, d), shareLifetime)
		if err != nil {
			return nil, err
		}
		files = append(files, ordering.PrintFile{Side: d.Side, URL: url})
	}
	return files, nil
}

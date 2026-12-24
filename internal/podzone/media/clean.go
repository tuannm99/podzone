package media

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/permission"
	"github.com/metap-org/metap/pkg/query"

	"github.com/tuannm99/podzone/internal/podzone/entities"
	"github.com/tuannm99/podzone/internal/podzone/records"
)

const (
	unusedPictureLifetime = 24 * time.Hour
	imageLifetime         = 30 * 24 * time.Hour
	cleanBatch            = 100
)

// clean is a job that removes old files of a store that nobody needs. It runs when images are asked for, so
// a workspace that nobody uses costs nothing. The next run goes on where one stopped.
func (s *Service) clean(ctx context.Context, rc *permission.RequestContext, store uuid.UUID) error {
	if err := s.cleanPictures(ctx, rc, store); err != nil {
		return err
	}
	return s.cleanImages(ctx, rc, store)
}

func before(age time.Duration) string { return time.Now().Add(-age).UTC().Format(time.RFC3339) }

// cleanPictures removes uploads that never became a picture, and drawn files of no revision.
func (s *Service) cleanPictures(ctx context.Context, rc *permission.RequestContext, store uuid.UUID) error {
	unused := fmt.Sprintf(
		`storeId = %q AND createdAt < %q AND (status IN (%q, %q) OR (drawn = true AND revisionId IS EMPTY))`,
		store, before(unusedPictureLifetime), entities.PictureUploading, entities.PictureRejected,
	)
	page, err := s.Records.List(ctx, entities.Pictures, query.ListInput{Limit: cleanBatch, JQL: &unused}, rc)
	if err != nil {
		return err
	}
	tenant := uuid.MustParse(rc.TenantID)
	for _, record := range page.Data {
		// The record goes first: this fails when a revision took the picture meanwhile, and its file must
		// stay then. An error after it leaves a file that nobody needs.
		if _, err := s.Records.Delete(ctx, entities.Pictures, record.ID, record.Version, rc, nil); err != nil {
			return err
		}
		for _, key := range []string{uploadKey(record.ID), originalKey(record.ID), previewKey(record.ID)} {
			if err := s.Files.Delete(ctx, tenant, key); err != nil {
				return err
			}
		}
	}
	return nil
}

// cleanImages removes the images of revisions that were never approved. They can be made again.
func (s *Service) cleanImages(ctx context.Context, rc *permission.RequestContext, store uuid.UUID) error {
	old := fmt.Sprintf(`storeId = %q AND createdAt < %q`, store, before(imageLifetime))
	oldest := "createdAt"
	tenant := uuid.MustParse(rc.TenantID)
	// A revision that was approved once keeps all its images.
	kept := map[uuid.UUID]bool{}
	for offset := int64(0); ; {
		page, err := s.Records.List(ctx, entities.Images, query.ListInput{
			Limit: cleanBatch, Offset: offset, Sort: &oldest, JQL: &old,
		}, rc)
		if err != nil {
			return err
		}
		for _, record := range page.Data {
			image, err := records.Read[imageData](record)
			if err != nil {
				return err
			}
			if !kept[image.Data.RevisionID] {
				removed, err := s.removeImage(ctx, rc, tenant, image)
				if err != nil {
					return err
				}
				kept[image.Data.RevisionID] = !removed
			}
			if kept[image.Data.RevisionID] {
				offset++
			}
		}
		if len(page.Data) < cleanBatch {
			return nil
		}
	}
}

func (s *Service) removeImage(
	ctx context.Context, rc *permission.RequestContext, tenant uuid.UUID, image records.Stored[imageData],
) (removed bool, err error) {
	err = s.Locker.WithKeyLock(ctx, tenant, imagesLock(image.Data.StoreID), func(ctx context.Context) error {
		revision, err := records.One[revisionData](ctx, s.Records, rc, entities.Revisions, image.Data.RevisionID)
		// An order may print one that was replaced.
		if err != nil || revision.Data.Status != entities.RevisionMade {
			return err
		}
		if _, err := s.Records.Delete(ctx, entities.Images, image.ID, image.Version, rc, nil); err != nil {
			return err
		}
		removed = true
		same, err := records.All[imageData](ctx, s.Records, rc, entities.Images, "",
			[2]string{entities.StoreField, image.Data.StoreID.String()}, [2]string{"hash", image.Data.Hash})
		if err != nil || len(same) > 0 {
			return err
		}
		if key := image.Data.smallKey(); key != "" {
			if err := s.Files.Delete(ctx, tenant, key); err != nil {
				return err
			}
		}
		return s.Files.Delete(ctx, tenant, image.Data.key())
	})
	return removed, err
}

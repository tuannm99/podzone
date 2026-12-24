package media

import (
	"context"
	"errors"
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

// expire is a job that every upload asks for, a day later. It removes what never became a picture, and drawn
// files of no revision. It also removes the files of a picture that is gone.
func (s *Service) expire(ctx context.Context, rc *permission.RequestContext, id uuid.UUID) error {
	found, err := records.Where[pictureData](ctx, s.Records, rc, entities.Pictures, fmt.Sprintf("id = %q", id))
	if err != nil {
		return err
	}
	tenant := uuid.MustParse(rc.TenantID)
	for _, picture := range found {
		switch {
		case picture.Data.Status == entities.PictureChecking:
			return errors.New("the picture is still being checked")
		case picture.Data.Status == entities.PictureReady && (!picture.Data.Drawn || picture.Data.RevisionID != nil):
			return nil
		}
		if picture.Data.UploadID != "" {
			if err := s.Files.AbortParts(ctx, tenant, originalKey(id), picture.Data.UploadID); err != nil {
				return err
			}
		}
		// The record goes before its files. This fails when a revision took the picture meanwhile.
		if _, err := s.Records.Delete(ctx, entities.Pictures, id, picture.Version, rc, nil); err != nil {
			return err
		}
	}
	for _, key := range []string{originalKey(id), workKey(id), previewKey(id)} {
		if err := s.Files.Delete(ctx, tenant, key); err != nil {
			return err
		}
	}
	return nil
}

func before(age time.Duration) string { return time.Now().Add(-age).UTC().Format(time.RFC3339) }

// cleanImages is a job that every request for images asks for, when they are old enough. It removes those of
// revisions that were never approved. They can be made again.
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

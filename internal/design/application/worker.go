package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/tuannm99/podzone/internal/design/domain"
	"github.com/tuannm99/podzone/internal/design/picture"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

const (
	checkLease      = 2 * time.Minute
	leaseRenewal    = 30 * time.Second
	checkTimeout    = 5 * time.Minute
	idlePause       = 500 * time.Millisecond
	errorPause      = 5 * time.Second
	cleanupInterval = time.Hour
	uploadLifetime  = 24 * time.Hour
)

// Worker checks one uploaded file at a time, so that its memory is predictable.
type Worker struct {
	repo    domain.Repository
	objects domain.ObjectStore
	clock   ddd.Clock
	logger  pdlog.Logger
}

func NewWorker(
	repo domain.Repository,
	objects domain.ObjectStore,
	clock ddd.Clock,
	logger pdlog.Logger,
) *Worker {
	return &Worker{repo: repo, objects: objects, clock: clock, logger: logger}
}

func (w *Worker) Run(ctx context.Context) {
	var lastCleanup time.Time
	for ctx.Err() == nil {
		if now := w.clock.Now(); now.Sub(lastCleanup) >= cleanupInterval {
			lastCleanup = now
			if err := w.CleanUp(ctx); err != nil {
				w.logger.Error("design cleanup failed", "err", err)
			}
		}
		worked, err := w.RunOne(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			w.logger.Error("design queue failed", "err", err)
			sleep(ctx, errorPause)
		case !worked:
			sleep(ctx, idlePause)
		}
	}
}

func sleep(ctx context.Context, pause time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(pause):
	}
}

// RunOne does the next check, if there is one. A failed check is not an error here.
func (w *Worker) RunOne(ctx context.Context) (bool, error) {
	design, err := w.repo.ClaimCheck(ctx, checkLease)
	if err != nil || design == nil {
		return false, err
	}
	started := time.Now()
	err = w.checkLeased(ctx, design)
	fields := []any{
		"design", design.ID, "status", design.Status, "attempt", design.Attempts,
		"ms", time.Since(started).Milliseconds(),
	}
	switch {
	case err == nil:
		w.logger.Info("design checked", fields...)
		return true, nil
	case ctx.Err() != nil:
		// The worker is stopping. Another one takes the check when the lease ends.
		return true, ctx.Err()
	case errors.Is(err, domain.ErrLeaseLost):
		w.logger.Warn("design check was taken over", fields...)
		return true, nil
	}
	w.logger.Error("design check failed", append(fields, "err", err)...)
	if err := w.repo.RetryCheck(ctx, *design); err != nil && !errors.Is(err, domain.ErrLeaseLost) {
		return true, err
	}
	return true, nil
}

// checkLeased keeps the lease while the check runs.
func (w *Worker) checkLeased(ctx context.Context, design *domain.Design) (err error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	leased := *design
	go func() {
		ticker := time.NewTicker(leaseRenewal)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if errors.Is(w.repo.RenewLease(ctx, leased, checkLease), domain.ErrLeaseLost) {
					cancel()
					return
				}
			}
		}
	}()
	// A file that makes a decoder panic must not stop the worker.
	defer func() {
		if cause := recover(); cause != nil {
			err = fmt.Errorf("panic: %v", cause)
		}
	}()

	image, err := w.store(ctx, leased)
	var invalid *domain.InvalidError
	switch {
	case errors.As(err, &invalid):
		design.Status, design.Error = domain.DesignRejected, invalid.Message
	case err != nil:
		return err
	default:
		design.Status, design.Image = domain.DesignReady, *image
	}
	return w.repo.FinishCheck(ctx, *design)
}

// store keeps the checked file apart from the upload, which can still change.
func (w *Worker) store(ctx context.Context, design domain.Design) (*domain.DesignImage, error) {
	data, err := w.read(ctx, design.UploadKey)
	if err != nil {
		return nil, err
	}
	size, preview, err := picture.Check(data)
	if err != nil {
		return nil, err
	}
	key, previewKey := design.ImageKeys()
	if err := w.objects.Put(ctx, key, "image/png", data); err != nil {
		return nil, err
	}
	if err := w.objects.Put(ctx, previewKey, "image/png", preview.PNG); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return &domain.DesignImage{
		Key: key, PreviewKey: previewKey, SHA256: hex.EncodeToString(sum[:]),
		Width: size.X, Height: size.Y, PreviewWidth: preview.Size.X, PreviewHeight: preview.Size.Y,
	}, nil
}

func (w *Worker) read(ctx context.Context, key string) ([]byte, error) {
	body, err := w.objects.Get(ctx, key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &domain.InvalidError{Message: "the file has not been uploaded"}
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(io.LimitReader(body, domain.MaxDesignBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > domain.MaxDesignBytes {
		return nil, &domain.InvalidError{
			Message: fmt.Sprintf("the file has more than %d MB", domain.MaxDesignBytes>>20),
		}
	}
	return data, nil
}

// CleanUp removes uploads that nobody needs any more.
func (w *Worker) CleanUp(ctx context.Context) error {
	before := w.clock.Now().Add(-uploadLifetime)
	for {
		removed, err := w.repo.RemoveUploads(ctx, before, func(ctx context.Context, keys []string) error {
			for _, key := range keys {
				if err := w.objects.Delete(ctx, key); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil || removed == 0 {
			return err
		}
		w.logger.Info("design cleanup removed files", "count", removed)
	}
}

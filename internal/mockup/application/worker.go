package application

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // Base photos may be JPEG.
	_ "image/png"
	"io"
	"strconv"
	"time"

	"github.com/tuannm99/podzone/internal/mockup/domain"
	"github.com/tuannm99/podzone/internal/mockup/render"
	"github.com/tuannm99/podzone/pkg/ddd"
	"github.com/tuannm99/podzone/pkg/pdlog"
)

const (
	jobLease        = 2 * time.Minute
	leaseRenewal    = 30 * time.Second
	jobTimeout      = 5 * time.Minute
	idlePause       = time.Second
	errorPause      = 5 * time.Second
	cleanupInterval = time.Hour
	renderLifetime  = 30 * 24 * time.Hour

	// Twice what a design may have: a preview of noise can be larger than its original.
	maxArtBytes = 100 << 20

	// Shown to merchants; the log has the cause.
	internalFailure = "an internal error occurred"
)

// Worker does one job at a time, so that its memory is predictable.
type Worker struct {
	repo     domain.Repository
	objects  domain.ObjectStore
	renderer domain.Renderer
	clock    ddd.Clock
	logger   pdlog.Logger
}

func NewWorker(
	repo domain.Repository,
	objects domain.ObjectStore,
	renderer domain.Renderer,
	clock ddd.Clock,
	logger pdlog.Logger,
) *Worker {
	return &Worker{repo: repo, objects: objects, renderer: renderer, clock: clock, logger: logger}
}

func (w *Worker) Run(ctx context.Context) {
	var lastCleanup time.Time
	for ctx.Err() == nil {
		if now := w.clock.Now(); now.Sub(lastCleanup) >= cleanupInterval {
			lastCleanup = now
			if err := w.CleanUp(ctx); err != nil {
				w.logger.Error("mockup cleanup failed", "err", err)
			}
		}
		worked, err := w.RunOne(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			w.logger.Error("mockup queue failed", "err", err)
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

// RunOne does the next job, if there is one. A failed job is not an error here.
func (w *Worker) RunOne(ctx context.Context) (bool, error) {
	job, err := w.repo.ClaimJob(ctx, jobLease)
	if err != nil || job == nil {
		return false, err
	}
	started := time.Now()
	size, err := w.doLeased(ctx, *job)
	fields := []any{
		"job", job.ID, "kind", job.Kind, "attempt", job.Attempts,
		"ms", time.Since(started).Milliseconds(), "size", size,
	}
	switch {
	case err == nil:
		w.logger.Info("mockup job done", fields...)
		return true, nil
	case ctx.Err() != nil:
		// The worker is stopping. Another one takes the job when the lease ends.
		return true, ctx.Err()
	case errors.Is(err, domain.ErrLeaseLost):
		w.logger.Warn("mockup job was taken over", fields...)
		return true, nil
	}
	w.logger.Error("mockup job failed", append(fields, "err", err)...)
	reason, retry := internalFailure, true
	var invalid *domain.InvalidError
	if errors.As(err, &invalid) {
		reason, retry = invalid.Message, false
	}
	if err := w.repo.FailJob(ctx, *job, reason, retry); err != nil && !errors.Is(err, domain.ErrLeaseLost) {
		return true, err
	}
	return true, nil
}

// doLeased keeps the lease while the job runs.
func (w *Worker) doLeased(ctx context.Context, job domain.Job) (size string, err error) {
	ctx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	go func() {
		ticker := time.NewTicker(leaseRenewal)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if errors.Is(w.repo.RenewLease(ctx, job, jobLease), domain.ErrLeaseLost) {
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
	return w.render(ctx, job)
}

func (w *Worker) render(ctx context.Context, job domain.Job) (string, error) {
	revision, err := w.repo.GetRevision(ctx, job.Scope, job.RevisionID)
	if err != nil {
		return "", err
	}
	template, err := w.repo.GetTemplate(ctx, revision.TemplateID)
	if err != nil {
		return "", err
	}

	var (
		result      *image.RGBA
		encoded     []byte
		contentType = "image/jpeg"
	)
	if job.Kind == domain.JobPrint {
		contentType = "image/png"
		result, encoded, err = w.printFile(ctx, *revision, *template, job.Side)
	} else {
		result, encoded, err = w.mockup(ctx, *revision, *template, job.View, job.Color)
	}
	if err != nil {
		return "", err
	}
	job.ResultKey = job.NewResultKey()
	if err := w.objects.Put(ctx, job.ResultKey, contentType, encoded); err != nil {
		return "", err
	}
	return sizeText(result.Rect.Dx(), result.Rect.Dy()), w.repo.FinishRender(ctx, job)
}

func (w *Worker) printFile(
	ctx context.Context,
	revision domain.Revision,
	template domain.Template,
	sideName string,
) (*image.RGBA, []byte, error) {
	placement, placed := revision.Placement(sideName)
	side, known := template.Side(sideName)
	if !placed || !known {
		return nil, nil, fmt.Errorf("revision or template has no side %q", sideName)
	}
	source, err := w.art(ctx, placement.Art.Key)
	if err != nil {
		return nil, nil, err
	}
	result := w.renderer.Print(source, placement, side)
	encoded, err := render.EncodePrintFile(result)
	return result, encoded, err
}

func (w *Worker) mockup(
	ctx context.Context,
	revision domain.Revision,
	template domain.Template,
	viewName string,
	colorName string,
) (*image.RGBA, []byte, error) {
	color, ok := template.Color(colorName)
	if !ok {
		return nil, nil, fmt.Errorf("template has no color %q", colorName)
	}
	view, ok := template.View(viewName)
	if !ok {
		return nil, nil, fmt.Errorf("template has no view %q", viewName)
	}
	var input domain.MockupInput
	baseKey := view.Bases[color.Name]
	if baseKey == "" {
		baseKey = view.Layers.Base
		tint, err := parseHex(color.Hex)
		if err != nil {
			return nil, nil, err
		}
		input.Tint = &tint
	}
	// Places of a photo may share layers and art.
	decoded := map[string]image.Image{}
	load := func(key string, read func(context.Context, string) (image.Image, error)) (image.Image, error) {
		if known, ok := decoded[key]; ok {
			return known, nil
		}
		loaded, err := read(ctx, key)
		if err != nil {
			return nil, err
		}
		decoded[key] = loaded
		return loaded, nil
	}
	var err error
	if input.Base, err = load(baseKey, w.layer); err != nil {
		return nil, nil, err
	}
	if input.Mask, err = load(view.Layers.Mask, w.layer); err != nil {
		return nil, nil, err
	}
	if input.Shading, err = load(view.Layers.Shading, w.layer); err != nil {
		return nil, nil, err
	}
	for _, surface := range view.Surfaces {
		placement, ok := revision.Placement(surface.Side)
		if !ok {
			continue
		}
		side, ok := template.Side(surface.Side)
		if !ok {
			return nil, nil, fmt.Errorf("template has no side %q", surface.Side)
		}
		print := domain.PrintInput{Side: side, Surface: surface, Placement: placement}
		if print.Mask, err = load(surface.Mask, w.layer); err != nil {
			return nil, nil, err
		}
		if print.Displacement, err = load(surface.Displacement, w.layer); err != nil {
			return nil, nil, err
		}
		key := placement.Art.Key
		if render.PreviewIsEnough(placement, side, surface) {
			key = placement.Art.PreviewKey
		}
		if print.Design, err = load(key, w.art); err != nil {
			return nil, nil, err
		}
		input.Prints = append(input.Prints, print)
	}
	result, err := w.renderer.Mockup(input)
	if err != nil {
		return nil, nil, err
	}
	encoded, err := render.EncodeJPEG(result)
	return result, encoded, err
}

func (w *Worker) layer(ctx context.Context, key string) (image.Image, error) {
	data, err := w.read(ctx, key, maxLayerBytes)
	if err != nil {
		return nil, fmt.Errorf("read template layer: %w", err)
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode template layer: %w", err)
	}
	return decoded, nil
}

func (w *Worker) art(ctx context.Context, key string) (image.Image, error) {
	data, err := w.read(ctx, key, maxArtBytes)
	if err != nil {
		return nil, fmt.Errorf("read art: %w", err)
	}
	return render.DecodeDesign(data)
}

func (w *Worker) read(ctx context.Context, key string, limit int64) ([]byte, error) {
	body, err := w.objects.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, &domain.InvalidError{Message: fmt.Sprintf("the file has more than %d MB", limit>>20)}
	}
	return data, nil
}

// CleanUp removes what nobody needs any more.
func (w *Worker) CleanUp(ctx context.Context) error {
	before := w.clock.Now().Add(-renderLifetime)
	for {
		removed, err := w.repo.RemoveRenders(ctx, before, w.removeObjects)
		if err != nil || removed == 0 {
			return err
		}
		w.logger.Info("mockup cleanup removed files", "count", removed)
	}
}

func (w *Worker) removeObjects(ctx context.Context, keys []string) error {
	for _, key := range keys {
		if err := w.objects.Delete(ctx, key); err != nil {
			return err
		}
	}
	return nil
}

func parseHex(hexColor string) ([3]uint8, error) {
	var out [3]uint8
	if len(hexColor) != 7 || hexColor[0] != '#' {
		return out, fmt.Errorf("color %q is not like #1a1a1a", hexColor)
	}
	value, err := strconv.ParseUint(hexColor[1:], 16, 32)
	if err != nil {
		return out, fmt.Errorf("color %q is not like #1a1a1a", hexColor)
	}
	return [3]uint8{uint8(value >> 16), uint8(value >> 8), uint8(value)}, nil
}

func sizeText(width, height int) string { return fmt.Sprintf("%dx%d", width, height) }

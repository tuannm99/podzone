package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
)

const (
	JobMockup = "mockup"
	JobPrint  = "print"

	JobQueued  = "queued"
	JobRunning = "running"
	JobDone    = "done"
	JobFailed  = "failed"

	// RendererVersion changes whenever the same input gives another image.
	RendererVersion = 1

	MaxJobAttempts = 3
)

// Job is one image.
type Job struct {
	ID    string
	Scope Scope
	Kind  string
	// InputHash is the same for the same image, so that it is made once.
	InputHash string
	// RevisionID is the revision that asked first. Others may share the image.
	RevisionID string
	// Side is set for a print file.
	Side string
	// View and Color are set for a mockup.
	View       string
	Color      string
	Status     string
	Attempts   int
	LeaseToken string
	ResultKey  string
	Error      string
}

func NewPrintJob(id string, revision Revision, placement Placement) Job {
	job := newJob(id, JobPrint, revision, legacyParts(JobPrint, revision, placement, ""))
	job.Side = placement.Side
	return job
}

// NewMockupJob describes the photo with every print of the revision that it shows.
func NewMockupJob(id string, revision Revision, view TemplateView, color string) Job {
	job := newJob(id, JobMockup, revision, mockupParts(revision, view, color))
	job.View, job.Color = view.Name, color
	return job
}

func newJob(id string, kind string, revision Revision, parts []any) Job {
	return Job{
		ID: id, Scope: revision.Scope, Kind: kind, InputHash: hashOf(parts...), RevisionID: revision.ID,
	}
}

// mockupParts keeps the hash that images had when a photo showed one side: then its name was
// that of the side, and maybe of a scene after it.
func mockupParts(revision Revision, view TemplateView, color string) []any {
	placements := view.placements(revision)
	if len(placements) == 1 {
		side := placements[0].Side
		if scene, ok := strings.CutPrefix(view.Name, side+"-"); ok {
			return append(legacyParts(JobMockup, revision, placements[0], color), scene)
		}
		if view.Name == side {
			return legacyParts(JobMockup, revision, placements[0], color)
		}
	}
	prints := make([]any, 0, 2*len(placements))
	for _, placement := range placements {
		prints = append(prints, placement, placement.Art.SHA256)
	}
	return []any{
		JobMockup, RendererVersion, revision.Scope.StoreID, revision.TemplateID,
		map[string]any{"view": view.Name, "prints": prints}, color,
	}
}

func legacyParts(kind string, revision Revision, placement Placement, color string) []any {
	return []any{
		kind, RendererVersion, revision.Scope.StoreID, revision.TemplateID, placement, color,
		placement.Art.SHA256,
	}
}

func (j Job) NewResultKey() string {
	extension := ".jpg"
	if j.Kind == JobPrint {
		extension = ".png"
	}
	return tenantPrefix(j.Scope) + "renders/" + j.ID + extension
}

func hashOf(parts ...any) string {
	encoded, err := json.Marshal(parts)
	if err != nil {
		// Only numbers that JSON lacks fail, and placements were checked for those.
		panic(err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

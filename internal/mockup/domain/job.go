package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

const (
	JobCheck  = "check"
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

// Job is one check of an upload or one image.
type Job struct {
	ID    string
	Scope Scope
	Kind  string
	// InputHash is the same for the same image, so that it is made once.
	InputHash string
	DesignID  string
	// RevisionID is the revision that asked first. Others may share the image.
	RevisionID string
	Side       string
	Color      string
	// Scene is empty for the photo of the side itself.
	Scene      string
	Status     string
	Attempts   int
	LeaseToken string
	ResultKey  string
	Error      string
}

func NewCheckJob(id string, design Design) Job {
	return Job{
		ID:        id,
		Scope:     design.Scope,
		Kind:      JobCheck,
		InputHash: hashOf(JobCheck, design.ID),
		DesignID:  design.ID,
	}
}

// NewRenderJob describes the image of one placement. color and scene are empty for a print
// file.
func NewRenderJob(
	id string,
	kind string,
	revision Revision,
	placement Placement,
	color string,
	scene string,
	designSHA256 string,
) Job {
	parts := []any{
		kind, RendererVersion, revision.Scope.StoreID, revision.TemplateID, placement, color, designSHA256,
	}
	if scene != "" {
		parts = append(parts, scene)
	}
	return Job{
		ID:         id,
		Scope:      revision.Scope,
		Kind:       kind,
		InputHash:  hashOf(parts...),
		DesignID:   placement.DesignID,
		RevisionID: revision.ID,
		Side:       placement.Side,
		Color:      color,
		Scene:      scene,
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

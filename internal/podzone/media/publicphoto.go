package media

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/metap-org/metap/pkg/action"
	"github.com/metap-org/metap/pkg/tenancy/tenantctx"
	"github.com/metap-org/metap/pkg/web"
)

const (
	imagesFolder = "images/"
	photosPath   = "/public/photos/"
)

// photoName is that of a photo from imageData: the hash of what is on it. Print files are PNG, so none fits.
var photoName = regexp.MustCompile(`^[0-9a-f]{64}(-small)?\.jpg$`)

// publicPhoto is the address of a photo at its workspace. Another photo has another name, so everybody on the way
// may keep it for ever. Nobody can guess the name of a photo that no page shows.
func publicPhoto(key string) string {
	if key == "" {
		return ""
	}
	return photosPath + strings.TrimPrefix(key, imagesFolder)
}

// ServePhoto answers with the photo that publicPhoto names.
func (s *Service) ServePhoto(w http.ResponseWriter, r *http.Request) {
	file, err := s.photo(r)
	if err != nil {
		web.Respond(w, 0, nil, err)
		return
	}
	w.Header().Set("Content-Type", jpegType)
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(file)
}

func (s *Service) photo(r *http.Request) ([]byte, error) {
	missing := action.NotFound("There is no such photo.")
	tenant := tenantctx.From(r.Context())
	store, err := uuid.Parse(r.PathValue("store"))
	name := r.PathValue("name")
	if err != nil || tenant == uuid.Nil || !photoName.MatchString(name) {
		return nil, missing
	}
	file, found, err := s.Files.Get(r.Context(), tenant, imagesFolder+store.String()+"/"+name)
	if err == nil && !found {
		err = missing
	}
	return file, err
}

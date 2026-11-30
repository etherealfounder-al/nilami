package handlers

import (
	"errors"
	"net/http"
	"time"

	"github.com/UjjwolKayastha/nilami/api/internal/auth"
	"github.com/UjjwolKayastha/nilami/api/internal/httpx"
	"github.com/UjjwolKayastha/nilami/api/internal/storage"
	"github.com/google/uuid"
)

// Uploads issues short-lived permission to write one object to R2.
//
// The bytes never pass through this process or the VPS: the browser PUTs them
// straight to Cloudflare. That keeps a 10 MB photograph off a box with 1 GB of
// memory and out of the request timeout.
type Uploads struct{ Store *storage.Client }

func (h Uploads) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/admin/uploads", h.create)
}

// What each kind of upload may contain, and the extension its key gets.
//
// Only formats a browser can display or play, and only ones R2 will serve
// inert. SVG is deliberately absent: it is a document that can carry script,
// and it would be served from a domain of ours. The extension comes from this
// table rather than from a filename, so a caller cannot name their way into a
// key we did not choose.
//
// The table is per kind rather than one shared set, which is what keeps a
// video out of a key signed for a logo: the kind picks the folder, so the two
// have to agree about what belongs in it.
var allowedTypes = map[string]map[string]string{
	"property": {
		"image/jpeg": "jpg",
		"image/png":  "png",
		"image/webp": "webp",
	},
	"organization": {
		"image/jpeg": "jpg",
		"image/png":  "png",
		"image/webp": "webp",
	},
	"video": {
		"video/mp4":  "mp4",
		"video/webm": "webm",
		// What an iPhone records. It is played by Safari and Chrome and
		// refused by Firefox, which is a worse outcome than refusing it here
		// would be — but an officer standing in front of the property has the
		// phone they have, and a notice nobody can film is worse still.
		"video/quicktime": "mov",
	},
}

// Where each kind is filed.
var uploadPrefix = map[string]string{
	"property":     "properties/",
	"organization": "organizations/",
	"video":        "videos/",
}

// Long enough for a slow connection to finish a large photograph, short enough
// that a leaked URL is worth little.
const uploadWindow = 10 * time.Minute

// A walkthrough is two orders of magnitude larger than a photograph, and the
// officer sending it is on the connection available at the property. Ten
// minutes would expire mid-upload and present as a failure with no cause.
const videoUploadWindow = 2 * time.Hour

type uploadRequest struct {
	Kind        string `json:"kind"`
	ContentType string `json:"content_type"`
}

type uploadResponse struct {
	UploadURL string `json:"upload_url"`
	PublicURL string `json:"public_url"`
	Key       string `json:"key"`
	ExpiresIn int    `json:"expires_in"`
}

func (h Uploads) create(w http.ResponseWriter, r *http.Request) {
	if _, ok := staffGate(w, r); !ok {
		return
	}
	var body uploadRequest
	if err := decode(w, r, &body); err != nil {
		return
	}

	kinds, ok := allowedTypes[body.Kind]
	if !ok {
		httpx.Error(w, http.StatusBadRequest,
			"kind must be property, organization or video", nil)
		return
	}
	ext, ok := kinds[body.ContentType]
	if !ok {
		if body.Kind == "video" {
			httpx.Error(w, http.StatusUnsupportedMediaType,
				"only MP4, WebM and QuickTime video can be uploaded", nil)
			return
		}
		httpx.Error(w, http.StatusUnsupportedMediaType,
			"only JPEG, PNG and WebP images can be uploaded", nil)
		return
	}
	prefix := uploadPrefix[body.Kind]

	// A fresh name for every upload, never one derived from the record it
	// belongs to.
	//
	// The bucket is served through a caching CDN, so a replacement written to
	// the key it replaces would sit behind the copy already cached — the new
	// logo uploaded, stored, and invisible for as long as the edge keeps the old
	// one. A new key sidesteps the cache entirely, and the old object simply
	// stops being referenced.
	//
	// It also means an upload URL cannot be used to overwrite an existing image:
	// the key did not exist when the URL was signed.
	key := prefix + uuid.NewString() + "." + ext

	window := uploadWindow
	if body.Kind == "video" {
		window = videoUploadWindow
	}

	url, err := h.Store.PresignPut(key, body.ContentType, window, time.Now())
	if err != nil {
		if errors.Is(err, storage.ErrNotConfigured) {
			httpx.Error(w, http.StatusServiceUnavailable,
				"file storage is not configured on this server", nil)
			return
		}
		httpx.Error(w, http.StatusInternalServerError, "could not prepare the upload", err)
		return
	}

	httpx.JSON(w, http.StatusOK, uploadResponse{
		UploadURL: url,
		PublicURL: h.Store.PublicURL(key),
		Key:       key,
		ExpiresIn: int(window.Seconds()),
	})
}

// Compile-time proof that the gate above is the shared one; if staffGate's
// signature changes this file stops building rather than silently diverging.
var _ = func(w http.ResponseWriter, r *http.Request) (auth.Scope, bool) { return staffGate(w, r) }

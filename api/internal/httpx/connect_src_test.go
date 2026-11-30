package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The browser uploads straight to object storage, so the panel's policy has to
// name that origin. With connect-src 'self' the API signed an upload the page
// was then forbidden to make, which surfaced as "Failed to fetch" and looked
// like a storage fault rather than a header.
func TestPanelPolicyAllowsTheUploadOrigin(t *testing.T) {
	const origin = "https://acct123.r2.cloudflarestorage.com"
	h := SecureHeaders(true, origin)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	get := func(path string) string {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Header().Get("Content-Security-Policy")
	}

	panel := get("/admin/properties/new")
	// A video uploaded to the bucket has to be playable in the panel and on
	// the notice. Without media-src both fall back to their default-src and
	// the player is simply empty — a refused <video> reports nothing.
	if !strings.Contains(panel, "media-src") {
		t.Fatalf("panel policy has no media-src; an uploaded video will not play:\n%s", panel)
	}
	if pub := get("/auctions/some-slug"); !strings.Contains(pub, "media-src 'self' https:") {
		t.Fatalf("public policy has no media-src; the notice's walkthrough will not play:\n%s", pub)
	}
	if !strings.Contains(panel, "connect-src 'self' "+origin) {
		t.Fatalf("panel policy does not allow the upload origin:\n%s", panel)
	}

	// The public pages make no such request and must not be widened.
	if pub := get("/auctions/some-slug"); strings.Contains(pub, origin) {
		t.Fatalf("public policy should not name the upload origin:\n%s", pub)
	}

	// The API answers programs; a policy there would be noise.
	if api := get("/v1/admin/uploads"); api != "" {
		t.Fatalf("expected no policy on the API, got %q", api)
	}
}

// A deployment without storage passes an empty origin, which must not leave a
// dangling token in the directive.
func TestPanelPolicyWithoutStorage(t *testing.T) {
	h := SecureHeaders(true, "")(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin", nil))

	got := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(got, "connect-src 'self';") {
		t.Fatalf("expected a clean connect-src 'self', got:\n%s", got)
	}
}

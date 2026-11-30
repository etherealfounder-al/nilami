package handlers

import "testing"

// Every kind has somewhere to put its files. A kind added to one table and not
// the other gets an empty prefix, which writes it to the root of the bucket
// where nothing expects to find it and nothing cleans it up.
func TestEveryUploadKindIsFiled(t *testing.T) {
	for kind := range allowedTypes {
		if uploadPrefix[kind] == "" {
			t.Errorf("kind %q has no prefix; its objects would land at the bucket root", kind)
		}
	}
	for kind := range uploadPrefix {
		if len(allowedTypes[kind]) == 0 {
			t.Errorf("kind %q has a prefix but accepts nothing", kind)
		}
	}
}

// The kind decides what may be sent, which is what keeps a video out of a key
// signed for a logo and a script out of either.
func TestUploadKindsAcceptOnlyTheirOwnFormats(t *testing.T) {
	for _, c := range []struct {
		kind, contentType string
		want              string // "" means it must be refused
	}{
		{"property", "image/jpeg", "jpg"},
		{"property", "image/webp", "webp"},
		{"organization", "image/png", "png"},
		{"video", "video/mp4", "mp4"},
		{"video", "video/webm", "webm"},
		{"video", "video/quicktime", "mov"},

		// A video may not be filed as a photograph, nor the reverse.
		{"property", "video/mp4", ""},
		{"video", "image/jpeg", ""},

		// SVG is a document that can carry script and would be served from a
		// domain of ours, so it is refused everywhere.
		{"organization", "image/svg+xml", ""},
		{"property", "image/svg+xml", ""},

		// Nothing else talks its way in.
		{"property", "text/html", ""},
		{"video", "application/octet-stream", ""},
		{"nonsense", "image/jpeg", ""},
	} {
		got := allowedTypes[c.kind][c.contentType]
		if got != c.want {
			t.Errorf("%s + %s = %q, want %q", c.kind, c.contentType, got, c.want)
		}
	}
}

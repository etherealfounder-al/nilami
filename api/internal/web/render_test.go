package web

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A page served under a status other than 200 must still be a page.
//
// This is a regression test for a response that went out of production:
// handleSellSubmit called WriteHeader(422) and then render, and WriteHeader
// sends the headers — so the Content-Type and, for any client that accepts
// compression, the Content-Encoding that render set afterwards were dropped.
// The body was gzip bytes under no encoding header, which a browser offers as
// a file to download rather than drawing as the form somebody was correcting.
//
// It only showed against a client asking for compression. curl does not unless
// it is told to, which is exactly why this went unnoticed by hand: the
// uncompressed path still produced readable HTML with a missing content type.
func TestAPageUnderAnErrorStatusIsStillAPage(t *testing.T) {
	s, err := New(nil)
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	for _, accepts := range []bool{true, false} {
		name := "plain"
		if accepts {
			name = "gzip"
		}
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/sell", nil)
			if accepts {
				r.Header.Set("Accept-Encoding", "gzip")
			}
			w := httptest.NewRecorder()

			page := s.newPage(r, "t", "d")
			page.Data = sellView{
				Form:   sellForm{Kind: "vehicle"},
				Errors: map[string]string{"phone": "A telephone number, please."},
				Failed: true,
			}
			s.renderStatus(w, r, "sell", page, http.StatusUnprocessableEntity)

			res := w.Result()
			if res.StatusCode != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422", res.StatusCode)
			}
			if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
				t.Errorf("Content-Type = %q, want text/html — a browser will not draw this", ct)
			}

			body := w.Body.Bytes()
			enc := res.Header.Get("Content-Encoding")
			if accepts {
				if enc != "gzip" {
					t.Fatalf("Content-Encoding = %q with a gzipped body: the response is a download, not a page", enc)
				}
				zr, err := gzip.NewReader(w.Body)
				if err != nil {
					t.Fatalf("the body is not gzip although the header says so: %v", err)
				}
				if body, err = io.ReadAll(zr); err != nil {
					t.Fatalf("gunzip: %v", err)
				}
			} else if enc != "" {
				t.Errorf("Content-Encoding = %q for a client that did not ask", enc)
			}

			html := string(body)
			if !strings.HasPrefix(strings.TrimSpace(html), "<!doctype html>") {
				t.Fatalf("the body does not begin as a document: %.40q", html)
			}
			// And it is the form again, carrying the complaint, rather than a
			// bare error document.
			if !strings.Contains(html, "A telephone number, please.") {
				t.Error("the rejected form came back without its complaint")
			}
			if !strings.Contains(html, `value="vehicle" checked`) {
				t.Error("the rejected form came back without what was chosen")
			}
		})
	}
}

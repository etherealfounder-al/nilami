// Package web serves everything that is not the API: the public pages, which
// this process renders, and the admin app, which it serves as a built bundle.
package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/UjjwolKayastha/lilami/api/internal/db"
)

// dist is filled by copying web/dist here before `go build`. The committed
// .gitkeep keeps this embed valid on a fresh checkout, where the panel answers
// 503 until the frontend has been built.
//
//go:embed all:dist
var distFS embed.FS

// Assets names the files the templates link. Vite hashes them, so the names
// change every build and cannot be written into a template by hand; they are
// read from the manifest it emits.
type Assets struct {
	CSS string
	JS  string
}

type Server struct {
	db        *db.DB
	files     fs.FS
	assets    Assets
	templates map[string]*template.Template
	// gzipped holds each text asset compressed once at start-up. They are
	// immutable — their names carry a content hash — so compressing them per
	// request would spend CPU on every page view to produce the same bytes.
	gzipped map[string][]byte
	// built reports whether the frontend was built into this binary. Without
	// it the API still answers, which keeps the public pages serving while the
	// panel is unavailable rather than taking everything down together.
	built bool
}

// New reads the embedded bundle and the asset names out of its manifest.
func New(store *db.DB) (*Server, error) {
	files, err := fs.Sub(distFS, "dist")
	if err != nil {
		return nil, err
	}
	s := &Server{db: store, files: files}
	if err := s.parseTemplates(); err != nil {
		return nil, err
	}

	if _, err := fs.Stat(files, "index.html"); err != nil {
		// A fresh checkout, or a build that skipped the frontend.
		return s, nil
	}
	s.built = true

	raw, err := fs.ReadFile(files, ".vite/manifest.json")
	if err != nil {
		return nil, fmt.Errorf("web: the bundle has no manifest: %w", err)
	}
	var manifest map[string]struct {
		File string   `json:"file"`
		CSS  []string `json:"css"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, fmt.Errorf("web: manifest: %w", err)
	}
	for _, entry := range manifest {
		if entry.File != "" && strings.HasSuffix(entry.File, ".js") {
			s.assets.JS = "/" + entry.File
			if len(entry.CSS) > 0 {
				s.assets.CSS = "/" + entry.CSS[0]
			}
		}
	}
	if s.assets.CSS == "" || s.assets.JS == "" {
		return nil, fmt.Errorf("web: manifest names no stylesheet or script")
	}
	if err := s.precompress(); err != nil {
		return nil, err
	}
	return s, nil
}

// Assets exposes the hashed names so the page templates can link them.
func (s *Server) Assets() Assets { return s.assets }

// Static serves the built files under /assets/.
//
// Their names carry a content hash, so a name only ever means one body and the
// response can be cached for a year. Anything else under /assets/ is a 404
// rather than a fall-through to the app, so a mistyped asset fails as an asset
// instead of returning HTML with a 200.
func (s *Server) Static() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		f, err := s.files.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")

		// Nothing else on the path compresses: Go's file server does not, and
		// the proxy serves this host DNS-only so Cloudflare never sees it.
		// Uncompressed, the stylesheet alone is 29 KB where it could be 6.
		if body, ok := s.gzipped[name]; ok && acceptsGzip(r) {
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Set("Vary", "Accept-Encoding")
			w.Header().Set("Content-Type", contentType(name))
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			_, _ = w.Write(body)
			return
		}

		rs, ok := f.(interface {
			Read([]byte) (int, error)
			Seek(int64, int) (int64, error)
		})
		if !ok {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, info.Name(), info.ModTime(), rs)
	})
}

// Admin serves the single-page app for every path under /admin.
//
// The router runs in the browser, so every one of those paths has to return
// the same document; letting them 404 would break a refresh on any screen but
// the first. The document itself is never cached — it names the hashed assets,
// and a stale copy would name assets that no longer exist.
func (s *Server) Admin() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.built {
			http.Error(w, "the admin app has not been built into this binary", http.StatusServiceUnavailable)
			return
		}
		body, err := fs.ReadFile(s.files, "index.html")
		if err != nil {
			http.Error(w, "the admin app is missing", http.StatusServiceUnavailable)
			return
		}

		// The panel is a built bundle, so it has no server-rendered <html> to
		// carry the reader's theme. Without this it follows the device and
		// ignores a choice made on the public pages — and it would paint the
		// wrong ground first, then correct it, because only a script could
		// apply the attribute and a script runs after the first paint.
		if c, err := r.Cookie(ThemeCookie); err == nil {
			if theme := parseTheme(c.Value); theme != ThemeAuto {
				body = bytes.Replace(body, []byte("<html"),
					[]byte(`<html data-theme="`+theme+`"`), 1)
			}
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex")
		_, _ = w.Write(body)
	})
}

// Nepal's federal administrative divisions: 7 provinces, 77 districts and the
// 753 local levels, from https://github.com/sagautam5/local-states-nepal (MIT).
//
// Served rather than bundled. It is 103 KB — more than twice the whole admin
// app — and exactly one screen needs it, so putting it in the bundle would
// make every page of the panel pay for the property editor. The browser
// caches it for a day; these boundaries change about once a decade.
//
//go:embed divisions.json
var divisions []byte

//go:embed icon.svg
var iconSVG []byte

// Routes registers everything this process serves that is not the API.
//
// The public pages are rendered here rather than fetched from this same
// process over HTTP: the data and the template are both in this binary, so a
// request to ourselves would only add a round trip and a second way to fail.
func (s *Server) Routes(mux *http.ServeMux) {
	mux.Handle("GET /assets/", s.Static())
	mux.HandleFunc("GET /icon.svg", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(iconSVG)
	})

	// Every path under the panel returns the same document, because its router
	// runs in the browser.
	mux.Handle("GET /admin", s.Admin())
	mux.Handle("GET /admin/", s.Admin())

	mux.HandleFunc("GET /lang/{lang}", SetLanguage)
	mux.HandleFunc("GET /theme/{theme}", SetTheme)

	mux.HandleFunc("GET /assets/nepal-divisions.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(divisions)
	})

	// Which addresses exist, and which paths are not documents. See sitemap.go.
	mux.HandleFunc("GET /robots.txt", s.Robots())
	mux.HandleFunc("GET /sitemap.xml", s.Sitemap())

	mux.HandleFunc("GET /{$}", s.handleHome)
	mux.HandleFunc("GET /auctions", s.handleAuctions)
	mux.HandleFunc("GET /auctions/{slug}", s.handleListing)

	// Asking an institution to sell something. See sell.go — the POST needs
	// no CSRF token because the whole mux is wrapped in Go's cross-origin
	// protection, and no policy change because form-action 'self' is already
	// in the shared header.
	mux.HandleFunc("GET /sell", s.handleSell)
	mux.HandleFunc("POST /sell", s.handleSellSubmit)
	mux.HandleFunc("GET /sell/status/{token}", s.handleSellStatus)

	mux.HandleFunc("GET /how-it-works", func(w http.ResponseWriter, r *http.Request) {
		page := s.newPage(r, "How it works · Lilami",
			"How a bank asset auction works on Lilami: finding a notice, the bid security deposit, submitting a sealed bid, and what happens on opening day.")
		s.render(w, r, "how", page)
	})
}

// precompress gzips the text assets once. Fonts and images are already
// compressed formats, so running them through gzip costs memory and saves
// nothing.
func (s *Server) precompress() error {
	s.gzipped = map[string][]byte{}
	return fs.WalkDir(s.files, "assets", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch path.Ext(name) {
		case ".css", ".js", ".svg", ".json":
		default:
			return nil
		}
		raw, err := fs.ReadFile(s.files, name)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		if err != nil {
			return err
		}
		if _, err := zw.Write(raw); err != nil {
			return err
		}
		if err := zw.Close(); err != nil {
			return err
		}
		// Only keep it if it actually helps.
		if buf.Len() < len(raw) {
			s.gzipped[name] = buf.Bytes()
		}
		return nil
	})
}

func acceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

func contentType(name string) string {
	switch path.Ext(name) {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".json":
		return "application/json"
	}
	return "application/octet-stream"
}

// indexView is what the listing page's template ranges over: the page of
// results and the filters that produced it, so every link it writes keeps the
// filters that are set.
type indexView struct {
	IndexData
	Params IndexParams
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	data, err := s.home(r.Context())
	if err != nil {
		slog.Error("home", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	page := s.newPage(r, "Lilami — Asset Auctions",
		"Collateral properties offered for sale by participating banks and financial institutions in Nepal. Browse current auction notices, minimum bids and submission deadlines.")
	page.Data = data
	s.render(w, r, "home", page)
}

func (s *Server) handleAuctions(w http.ResponseWriter, r *http.Request) {
	params := ReadParams(r)
	data, err := s.index(r.Context(), params)
	if err != nil {
		slog.Error("auctions", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	page := s.newPage(r, "All properties · Lilami",
		"Every collateral property currently offered for sale by participating institutions. Filter by type, district, institution or auction status.")
	page.Data = indexView{IndexData: data, Params: params}
	s.render(w, r, "auctions", page)
}

func (s *Server) handleListing(w http.ResponseWriter, r *http.Request) {
	listing, err := s.listing(r.Context(), r.PathValue("slug"))
	if err != nil {
		slog.Error("listing", "slug", r.PathValue("slug"), "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if listing == nil {
		http.NotFound(w, r)
		return
	}

	// The description is what a search result and a forwarded link show
	// underneath the title, so it is the listing's own words where it has
	// them rather than the same sentence on every page.
	description := listing.Property.Description
	if description == "" {
		description = listing.Property.Title + " — " + listing.Property.Where() +
			". Auction notice " + listing.NoticeNumber + "."
	}
	page := s.newPage(r, listing.Property.Title+" · Lilami", truncate(description, 300))
	page.Canonical = s.canonical(r)
	page.Data = listing
	s.render(w, r, "listing", page)

	// Count the visit after the page has gone out.
	//
	// This used to be a POST the browser made once the listing had rendered,
	// which meant only something running JavaScript was counted. Nothing runs
	// JavaScript here any more, so it is counted on the server instead — after
	// the response, in its own goroutine, because a counter is not worth
	// delaying a page for and certainly not worth failing one over.
	//
	// The request's context is finished by now, so this takes a fresh one.
	go func(slug string) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := s.db.RecordPropertyView(ctx, slug); err != nil {
			slog.Warn("view counter", "slug", slug, "err", err)
		}
	}(r.PathValue("slug"))
}

// origin is the scheme and host this request arrived on, so the same binary
// is correct behind either hostname during a move, and so the sitemap names
// the site a crawler actually asked.
func (s *Server) origin(r *http.Request) string {
	scheme := "https"
	if r.TLS == nil && r.Header.Get("X-Forwarded-Proto") == "" {
		scheme = "http"
	}
	return scheme + "://" + r.Host
}

// canonical is the address this page should be known by.
func (s *Server) canonical(r *http.Request) string {
	return s.origin(r) + r.URL.Path
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := strings.LastIndex(s[:n], " ")
	if cut < n/2 {
		cut = n
	}
	return strings.TrimSpace(s[:cut]) + "…"
}

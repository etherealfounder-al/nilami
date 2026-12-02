package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/UjjwolKayastha/lilami/api/internal/db"
	"github.com/google/uuid"
)

// The sale request: an owner asking an institution to sell something.
//
// Everything else these pages do is show a reader a record. This takes one
// from them, which on a site that ships no JavaScript means a plain form, a
// POST, and a redirect. There is nothing to apologise for in that — it works
// before any script has run, on any browser, and the back button behaves.
//
// Two things the rest of this package set up make it nearly free. The shared
// policy already carries `form-action 'self'`, which a form needs and which
// does not fall back to default-src, so no header changes. And the server is
// wrapped in http.NewCrossOriginProtection, which refuses an unsafe
// cross-origin POST, so a same-origin form needs no CSRF token plumbing.

// sellForm is what the reader typed, kept as strings.
//
// Strings rather than the parsed types, because a form that is sent back with
// a complaint has to come back holding what they wrote — including the part
// that was wrong. Parsing into a float and rendering it again would quietly
// correct "12,00,000" to "0" and leave them staring at it.
type sellForm struct {
	Kind           string
	FullName       string
	Phone          string
	Email          string
	District       string
	Municipality   string
	Address        string
	Headline       string
	Details        string
	ExpectedPrice  string
	OrganizationID string
	Consent        bool
}

// sellOrg is one institution in the picker.
type sellOrg struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	NameNP  string  `json:"name_np"`
	LogoURL *string `json:"logo_url"`
}

// Display picks the name in the reader's language, the way Org.Display does.
func (o sellOrg) Display(lang string) string {
	if lang == "ne" && o.NameNP != "" {
		return o.NameNP
	}
	return o.Name
}

// sellView is what the form template renders.
type sellView struct {
	Form   sellForm
	Errors map[string]string
	Orgs   []sellOrg
	// Districts fills a <datalist>, which is the one native control that
	// suggests without taking the field over: it looks like every other
	// field, accepts anything typed, and needs no script. A <select> of 77
	// entries would be an operating-system popup over a page built to avoid
	// exactly that, and the register's trick of using links cannot be used
	// here because a filter navigates and a form has to submit a value.
	Districts []string
	// Failed reports that this is a second attempt, so the page can say so
	// once at the top rather than relying on the reader finding the red text.
	Failed bool
}

// Err reads one field's complaint, for the template.
func (v sellView) Err(field string) string { return v.Errors[field] }

// Kinds are the two things that can be offered, in the order the radios sit.
func (v sellView) Kinds() []string { return []string{"property", "vehicle"} }

// sellStatus is the owner's own view of their request.
type sellStatus struct {
	Token            string    `json:"token"`
	Kind             string    `json:"kind"`
	Status           string    `json:"status"`
	Headline         string    `json:"headline"`
	FullName         string    `json:"full_name"`
	District         string    `json:"district"`
	Municipality     string    `json:"municipality"`
	OrganizationName *string   `json:"organization_name"`
	PropertySlug     *string   `json:"property_slug"`
	PropertyTitle    *string   `json:"property_title"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// statusView adds what the page needs around the row.
type statusView struct {
	sellStatus
	// Filed marks the arrival straight from the form, so the page can lead
	// with "we have it" rather than with the tracker. A query parameter and
	// not a flash message: there is no session to keep one in, and this way
	// the address a reader bookmarks shows them the tracker instead.
	Filed bool
	// URL is this page's own address, printed on it.
	//
	// There is no mailer in this system, so nothing can send the link to the
	// person who needs it. Showing it as text they can copy is the whole of
	// the delivery mechanism, which is why it is set in a box of its own
	// rather than left for them to find in the address bar on a phone.
	URL string
}

// saleStages is the lifecycle as the owner sees it, which is shorter than the
// one the panel works in: 'reviewing' and 'new' are both "with us", because
// the difference is about who has picked it up and is nobody else's business.
var saleStages = []string{"received", "reviewing", "decided"}

// Stages returns each stage with whether it has been reached, for the tracker.
func (v statusView) Stages() []struct {
	Key  string
	Done bool
	Now  bool
} {
	reached := map[string]int{"new": 0, "reviewing": 1, "accepted": 2, "declined": 2}
	at := reached[v.Status]
	out := make([]struct {
		Key  string
		Done bool
		Now  bool
	}, 0, len(saleStages))
	for i, key := range saleStages {
		out = append(out, struct {
			Key  string
			Done bool
			Now  bool
		}{key, i <= at, i == at})
	}
	return out
}

// Settled reports whether there is an answer, which decides whether the page
// closes with "we will call you" or with the decision.
func (v statusView) Settled() bool {
	return v.Status == "accepted" || v.Status == "declined"
}

// Accepted reports the good answer.
func (v statusView) Accepted() bool { return v.Status == "accepted" }

// Live reports that the listing exists and is published, so the page can send
// the owner to look at their own notice — which is the whole reward for having
// filled the form in.
func (v statusView) Live() bool {
	return v.PropertySlug != nil && *v.PropertySlug != ""
}

// Grouped spells the token in fours, for reading out or copying off a screen.
// The address itself stays unbroken; this is only how it is set.
func (v statusView) Grouped() string {
	var b strings.Builder
	for i, r := range v.Token {
		if i > 0 && i%4 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (s *Server) sellOrgs(ctx context.Context) []sellOrg {
	raw, err := s.db.SellOrganizations(ctx)
	if err != nil {
		// The picker is optional — "no preference" is the default and files
		// the request for the platform to route — so a failure here costs a
		// convenience rather than the page.
		slog.Error("sell organizations", "err", err)
		return nil
	}
	var out []sellOrg
	if err := json.Unmarshal(raw, &out); err != nil {
		slog.Error("sell organizations", "err", err)
		return nil
	}
	return out
}

// newSellPage builds the chrome, then fills the title and description out of
// the dictionary newPage just attached — which is why they are set afterwards
// rather than passed in: the language is decided inside newPage.
func (s *Server) newSellPage(r *http.Request) Page {
	page := s.newPage(r, "", "")
	page.Title = page.S("sell.metaTitle")
	page.Description = page.S("sell.metaDescription")
	page.Canonical = s.origin(r) + "/sell"
	return page
}

// handleSell renders the empty form.
func (s *Server) handleSell(w http.ResponseWriter, r *http.Request) {
	page := s.newSellPage(r)
	page.Data = sellView{
		Form:      sellForm{Kind: "property"},
		Orgs:      s.sellOrgs(r.Context()),
		Districts: DistrictNames(),
	}
	s.render(w, r, "sell", page)
}

// handleSellSubmit takes the form.
//
// On success a 303 to the status page rather than rendering the thanks here:
// the reader lands on an address they can keep, and reloading it shows their
// request instead of filing a second one.
func (s *Server) handleSellSubmit(w http.ResponseWriter, r *http.Request) {
	// Capped before parsing. A form body is small and nothing here should be
	// able to make this process hold a megabyte of someone's prose.
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "could not read the form", http.StatusBadRequest)
		return
	}

	form := sellForm{
		Kind:           strings.TrimSpace(r.PostFormValue("kind")),
		FullName:       strings.TrimSpace(r.PostFormValue("full_name")),
		Phone:          strings.TrimSpace(r.PostFormValue("phone")),
		Email:          strings.TrimSpace(r.PostFormValue("email")),
		District:       strings.TrimSpace(r.PostFormValue("district")),
		Municipality:   strings.TrimSpace(r.PostFormValue("municipality")),
		Address:        strings.TrimSpace(r.PostFormValue("address")),
		Headline:       strings.TrimSpace(r.PostFormValue("headline")),
		Details:        strings.TrimSpace(r.PostFormValue("details")),
		ExpectedPrice:  strings.TrimSpace(r.PostFormValue("expected_price")),
		OrganizationID: strings.TrimSpace(r.PostFormValue("organization_id")),
		Consent:        r.PostFormValue("consent") != "",
	}

	page := s.newSellPage(r)
	view := sellView{
		Form:      form,
		Orgs:      s.sellOrgs(r.Context()),
		Districts: DistrictNames(),
		Errors:    map[string]string{},
	}

	// Checked here for the message beside the field, and again in
	// CreateSaleRequest for the rule itself. The two are not duplication: one
	// decides what a person reads, the other decides what may be stored, and
	// the second has to hold against a caller that never saw this page.
	if form.Kind != "property" && form.Kind != "vehicle" {
		form.Kind = "property"
		view.Form.Kind = "property"
	}
	if len([]rune(form.FullName)) < 2 {
		view.Errors["full_name"] = page.S("sell.err.name")
	}
	if digitCount(form.Phone) < 7 {
		view.Errors["phone"] = page.S("sell.err.phone")
	}
	if form.Email != "" && !strings.Contains(form.Email, "@") {
		view.Errors["email"] = page.S("sell.err.email")
	}
	if len([]rune(form.Headline)) < 4 {
		view.Errors["headline"] = page.S("sell.err.headline")
	}
	price, priceOK := parseAmount(form.ExpectedPrice)
	if !priceOK {
		view.Errors["expected_price"] = page.S("sell.err.price")
	}
	if !form.Consent {
		view.Errors["consent"] = page.S("sell.err.consent")
	}

	if len(view.Errors) > 0 {
		view.Failed = true
		page.Data = view
		// 422 rather than 400: the request was understood and is being
		// answered with the form again, which is what the status is for.
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.render(w, r, "sell", page)
		return
	}

	in := db.SaleRequestInput{
		Kind:          form.Kind,
		FullName:      form.FullName,
		Phone:         form.Phone,
		Email:         form.Email,
		District:      form.District,
		Municipality:  form.Municipality,
		Address:       form.Address,
		Headline:      form.Headline,
		Details:       form.Details,
		ExpectedPrice: price,
	}
	// A picked institution, if the value is a uuid at all. Anything else is
	// dropped rather than refused: the field is a convenience, and the store
	// checks that the institution exists and is approved regardless.
	if id, err := uuid.Parse(form.OrganizationID); err == nil {
		in.OrganizationID = &id
	}

	token, err := s.db.CreateSaleRequest(r.Context(), in)
	switch {
	case errors.Is(err, db.ErrTooMany):
		view.Failed = true
		view.Errors["form"] = page.S("sell.err.tooMany")
		page.Data = view
		w.WriteHeader(http.StatusTooManyRequests)
		s.render(w, r, "sell", page)
		return
	case errors.Is(err, db.ErrValidation):
		view.Failed = true
		view.Errors["form"] = page.S("sell.err.form")
		page.Data = view
		w.WriteHeader(http.StatusUnprocessableEntity)
		s.render(w, r, "sell", page)
		return
	case err != nil:
		slog.Error("sale request", "err", err)
		view.Failed = true
		view.Errors["form"] = page.S("sell.err.server")
		page.Data = view
		w.WriteHeader(http.StatusInternalServerError)
		s.render(w, r, "sell", page)
		return
	}

	slog.Info("sale request filed", "kind", in.Kind, "addressed", in.OrganizationID != nil)
	http.Redirect(w, r, "/sell/status/"+token+"?filed=1", http.StatusSeeOther)
}

// handleSellStatus is the owner's tracker, reached by holding the link.
func (s *Server) handleSellStatus(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")

	// A capability URL must not be indexed, or the capability is published.
	// robots.txt asks a well-behaved crawler not to fetch it; this tells one
	// that fetched it anyway not to keep it.
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")

	if !plausibleToken(token) {
		http.NotFound(w, r)
		return
	}
	raw, err := s.db.SaleRequestByToken(r.Context(), token)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.Info("sale status miss", "err", err)
		}
		// A wrong token and a deleted request answer alike, which is the
		// point: the difference is only useful to somebody guessing.
		http.NotFound(w, r)
		return
	}
	var row sellStatus
	if err := json.Unmarshal(raw, &row); err != nil {
		slog.Error("sale status", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	page := s.newPage(r, "", "")
	page.Title = page.S("status.metaTitle")
	page.Description = page.S("status.metaDescription")
	// No canonical, deliberately. There is one of these per request, none of
	// them is a document anyone should be linking to, and a canonical link is
	// an invitation to index.
	page.Data = statusView{
		sellStatus: row,
		Filed:      r.URL.Query().Get("filed") != "",
		URL:        s.origin(r) + "/sell/status/" + row.Token,
	}
	s.render(w, r, "sellstatus", page)
}

// plausibleToken rejects anything that is not shaped like one of ours before a
// query is made, so a crawler walking /sell/status/<anything> costs nothing.
func plausibleToken(t string) bool {
	if len(t) != db.TokenLength {
		return false
	}
	for _, r := range t {
		if !strings.ContainsRune(db.TokenAlphabet, r) {
			return false
		}
	}
	return true
}

// parseAmount reads a figure as a person writes one: with separators, in
// either grouping. "12,00,000" and "1,200,000" are the same amount, and
// refusing both because neither is a bare integer would be this form's most
// annoying feature. Empty is fine and means they did not say.
func parseAmount(s string) (*float64, bool) {
	cleaned := strings.Map(func(r rune) rune {
		if r == ',' || r == ' ' || r == ' ' || r == '\'' {
			return -1
		}
		return r
	}, s)
	if cleaned == "" {
		return nil, true
	}
	n, err := strconv.ParseFloat(cleaned, 64)
	if err != nil || n < 0 || n > 1e13 {
		return nil, false
	}
	return &n, true
}

func digitCount(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

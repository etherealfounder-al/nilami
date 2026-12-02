package web

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The shapes the page queries already return.
//
// Unmarshalled rather than re-queried: the documents are assembled in Postgres
// for the API, and building a second set of SQL for these pages would be two
// definitions of one page that drift apart. The cost is a round trip through
// JSON inside one process, which is nothing beside a second query to maintain.

type Org struct {
	Slug         string  `json:"slug"`
	Name         string  `json:"name"`
	NameNP       string  `json:"name_np"`
	LogoURL      *string `json:"logo_url"`
	Website      *string `json:"website"`
	ContactEmail string  `json:"contact_email"`
	ContactPhone string  `json:"contact_phone"`
	Address      string  `json:"address"`
}

// Phones is the contact numbers, split out of the single column that holds
// them.
//
// A recovery department publishes more than one, and they are stored comma
// separated in the column that has always held the one. Splitting here rather
// than in the template means a page that renders a tel: link gets a number it
// can actually dial, instead of the whole string.
func (o Org) Phones() []string {
	out := make([]string, 0, 2)
	for _, p := range strings.FieldsFunc(o.ContactPhone, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n'
	}) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Display picks the institution's name in the reader's language, falling back
// to the one it always has.
func (o Org) Display(lang string) string {
	if lang == "ne" && o.NameNP != "" {
		return o.NameNP
	}
	return o.Name
}

type Image struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Alt       string `json:"alt"`
	SortOrder int    `json:"sort_order"`
}

// Vehicle is the particulars of a vehicle, and nil on a property.
//
// Every field a notice prints, because a notice is read for exactly these.
// The two dates arrive as "2026-01-31" rather than as a timestamp, which is
// what they are: a road tax clearance expires on a day, not at an instant, and
// casting it to a timestamptz to make Go parse it for free would shift it
// across midnight for half the world's readers.
type Vehicle struct {
	Make            string  `json:"make"`
	Model           string  `json:"model"`
	ManufactureYear *int    `json:"manufacture_year"`
	RegistrationNo  string  `json:"registration_no"`
	ChassisNo       string  `json:"chassis_no"`
	EngineNo        string  `json:"engine_no"`
	EngineCC        *int    `json:"engine_cc"`
	OdometerKm      *int    `json:"odometer_km"`
	Seats           *int    `json:"seats"`
	Fuel            string  `json:"fuel"`
	Transmission    string  `json:"transmission"`
	Colour          string  `json:"colour"`
	Condition       string  `json:"condition"`
	InsuranceUntil  *string `json:"insurance_until"`
	TaxClearedUntil *string `json:"tax_cleared_until"`
	InspectionAt    string  `json:"inspection_at"`
}

// Name is the make and model as one phrase, which is how anyone refers to a
// vehicle out loud. Either half may be missing, so this is not a concatenation.
func (v Vehicle) Name() string {
	switch {
	case v.Make != "" && v.Model != "":
		return v.Make + " " + v.Model
	case v.Make != "":
		return v.Make
	default:
		return v.Model
	}
}

// Identified reports whether there is enough to draw the identity plate at the
// top of the notice: a number plate, or failing that a name to put in its
// place. A block containing neither would be an empty frame.
func (v Vehicle) Identified() bool {
	return v.RegistrationNo != "" || v.Name() != ""
}

type Property struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	// Kind is 'property' or 'vehicle': which vocabulary the rest of this row
	// is written in. Type is the specific one within it — 'land' or 'truck'.
	Kind         string   `json:"kind"`
	Title        string   `json:"title"`
	Type         string   `json:"type"`
	Province     string   `json:"province"`
	District     string   `json:"district"`
	Municipality string   `json:"municipality"`
	Ward         *int     `json:"ward"`
	Address      string   `json:"address"`
	Description  string   `json:"description"`
	LandAreaAana *float64 `json:"land_area_aana"`
	LandAreaSqm  *float64 `json:"land_area_sqm"`
	Latitude     *float64 `json:"latitude"`
	Longitude    *float64 `json:"longitude"`
	ViewCount    int      `json:"view_count"`
	RoadAccess   string   `json:"road_access"`
	Facing       string   `json:"facing"`
	Floors       *int     `json:"building_floors"`
	BuiltYear    *int     `json:"built_year"`
	Bedrooms     *int     `json:"bedrooms"`
	Bathrooms    *int     `json:"bathrooms"`
	VideoURL     string   `json:"video_url"`
	Organization Org      `json:"organization"`
	Images       []Image  `json:"images"`
	// Vehicle is set only when Kind is 'vehicle'. Nil rather than a zeroed
	// struct, so a template asks whether there is a vehicle rather than
	// whether its make happens to be blank — see vehicleJSON in public.go.
	Vehicle *Vehicle `json:"vehicle"`
}

// IsVehicle is the one question the templates and the fact table ask, kept
// here so neither has to know which of the twelve type values mean a vehicle.
func (p Property) IsVehicle() bool { return p.Kind == "vehicle" }

// Cover is the image a card shows, or empty when the property has none.
func (p Property) Cover() string {
	if len(p.Images) == 0 {
		return ""
	}
	return p.Images[0].URL
}

// Where reads as a place rather than a list of columns.
//
// A metropolitan city usually carries its district's name, so joining the two
// produces "Kathmandu, Kathmandu" for a great many of these properties.
func (p Property) Where() string {
	if p.Municipality == "" || strings.EqualFold(p.Municipality, p.District) {
		return p.District
	}
	return p.Municipality + ", " + p.District
}

type Card struct {
	ID                 string    `json:"id"`
	Round              int       `json:"round"`
	NoticeNumber       string    `json:"notice_number"`
	Status             string    `json:"status"`
	DisplayStatus      string    `json:"display_status"`
	SubmissionDeadline time.Time `json:"submission_deadline"`
	OpeningDatetime    time.Time `json:"opening_datetime"`
	MinimumBid         float64   `json:"minimum_bid"`
	WinningAmount      *float64  `json:"winning_amount"`
	Property           Property  `json:"property"`
}

// Open reports whether bids are still being taken, using the status the
// database derives rather than the stored one — a notice stays 'open' in the
// table after its deadline passes.
func (c Card) Open() bool { return c.DisplayStatus == "open" }

// Remaining is how long is left, or zero once the deadline has gone.
func (c Card) Remaining() time.Duration {
	d := time.Until(c.SubmissionDeadline)
	if d < 0 {
		return 0
	}
	return d
}

type DistrictCount struct {
	District string `json:"district"`
	Count    int    `json:"count"`
}

type HomeData struct {
	OpenCount      int             `json:"open_count"`
	OpenValue      float64         `json:"open_value"`
	OpenProperties int             `json:"open_properties"`
	OpenVehicles   int             `json:"open_vehicles"`
	Districts      []DistrictCount `json:"districts"`
	Featured       []Card          `json:"featured"`
}

type IndexData struct {
	Total int    `json:"total"`
	Items []Card `json:"items"`
	// Plain names here, unlike the home page's counted ones: the filter only
	// needs to offer the district, and the count beside it would be the count
	// before filtering, which reads as wrong once a filter is applied.
	Districts     []string       `json:"districts"`
	Organizations []Org          `json:"organizations"`
	StatusCounts  map[string]int `json:"status_counts"`
	// What the register actually holds, by specific type and by kind, so the
	// type picker can offer those and only those. Same reasoning as the
	// statuses above it.
	TypeCounts map[string]int `json:"type_counts"`
	KindCounts map[string]int `json:"kind_counts"`
}

// Listing is one auction with everything its page shows.
type Listing struct {
	ID                 string    `json:"id"`
	Round              int       `json:"round"`
	NoticeNumber       string    `json:"notice_number"`
	Status             string    `json:"status"`
	SubmissionDeadline time.Time `json:"submission_deadline"`
	OpeningDatetime    time.Time `json:"opening_datetime"`
	MinimumBid         float64   `json:"minimum_bid"`
	BidSecurityAmount  float64   `json:"bid_security_amount"`
	BidSecurityPct     *float64  `json:"bid_security_pct"`
	AppraisedValue     *float64  `json:"appraised_value"`
	WinningAmount      *float64  `json:"winning_amount"`
	OpeningVenue       string    `json:"opening_venue"`
	Terms              string    `json:"terms"`
	RequiredDocuments  string    `json:"required_documents"`
	NoticePDFURL       *string   `json:"notice_pdf_url"`
	Property           Property  `json:"property"`
}

// Open mirrors Card.Open, derived here because this document carries the
// stored status rather than the display one.
func (l Listing) Open() bool {
	return l.Status == "open" && time.Now().Before(l.SubmissionDeadline)
}

// SecurityPercent is the bid security as a share of the notice's value, which
// is how the notice states it.
//
// The stored percentage wins when the notice carries one, because that is the
// figure an officer typed off the notice itself. Deriving it from the two
// amounts instead would print a different number as soon as the security was
// rated against the appraised value rather than the minimum bid — ten per cent
// of a valuation is not ten per cent of an opening bid above it. Notices
// entered before the percentage was captured have no such figure, so they keep
// the derivation that has always produced their published number.
func (l Listing) SecurityPercent() string {
	if l.BidSecurityPct != nil {
		return trimZero(*l.BidSecurityPct)
	}
	if l.MinimumBid == 0 {
		return "0"
	}
	return trimZero(l.BidSecurityAmount / l.MinimumBid * 100)
}

func trimZero(f float64) string {
	s := make([]byte, 0, 8)
	whole := int64(f)
	frac := int64((f - float64(whole)) * 10)
	s = appendInt(s, whole)
	if frac > 0 {
		s = append(s, '.')
		s = appendInt(s, frac)
	}
	return string(s)
}

func appendInt(b []byte, n int64) []byte {
	if n == 0 {
		return append(b, '0')
	}
	var tmp [20]byte
	i := len(tmp)
	for n > 0 {
		i--
		tmp[i] = byte('0' + n%10)
		n /= 10
	}
	return append(b, tmp[i:]...)
}

func (s *Server) home(ctx context.Context) (HomeData, error) {
	var out HomeData
	raw, err := s.db.HomeSummary(ctx)
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out)
}

func (s *Server) index(ctx context.Context, p IndexParams) (IndexData, error) {
	var out IndexData
	raw, err := s.db.AuctionsIndex(ctx, p.toDB())
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(raw, &out)
}

// listing returns nil when nothing is published under that slug, which the
// handler turns into a 404.
func (s *Server) listing(ctx context.Context, slug string) (*Listing, error) {
	raw, err := s.db.Listing(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		// Nothing published under that slug. An address a reader can type is
		// an address they can get wrong, so this is an answer rather than a
		// failure.
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var out Listing
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

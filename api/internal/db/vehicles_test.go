package db

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// A vehicle is a property row with a different vocabulary in it, so the rules
// that keep the two from mixing are the ones worth asserting: the kind follows
// the type and cannot be set against it, a vehicle must say what it is, and
// re-typing a lot drops the particulars that described the old one.

func TestKindFollowsTheType(t *testing.T) {
	for _, c := range []struct{ typ, kind string }{
		{"land", "property"},
		{"commercial", "property"},
		{"car", "vehicle"},
		{"machinery", "vehicle"},
		{"", ""},
		{"spaceship", ""},
		// Not a kind name: 'vehicle' is what properties.kind holds, and a
		// type column must never carry it or the register's two-level filter
		// would match a lot twice.
		{"vehicle", ""},
		{"property", ""},
	} {
		if got := KindForType(c.typ); got != c.kind {
			t.Errorf("KindForType(%q) = %q, want %q", c.typ, got, c.kind)
		}
	}
}

func TestSavingAVehicleStoresItsParticulars(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	ctx := context.Background()

	year, odo, cc := 2018, 84000, 2494
	fuel, gears, cond := "diesel", "manual", "running"
	id, err := d.SaveProperty(ctx, staffScope(f.staffA, f.orgA), nil, PropertyInput{
		Title: "Toyota Hilux double cab", Slug: "toyota-hilux-double-cab",
		Type: "truck", Province: "Bagmati", District: "Kathmandu",
		Municipality: "Kathmandu", IsPublished: true,
		Vehicle: &VehicleInput{
			Make: "Toyota", Model: "Hilux", ManufactureYear: &year,
			RegistrationNo: "BA 2 CHA 1234", ChassisNo: "MR0FR22G800123456",
			OdometerKm: &odo, EngineCC: &cc,
			Fuel: &fuel, Transmission: &gears, Condition: &cond,
			InsuranceUntil: strPtr("2027-03-15"),
			InspectionAt:   "Recovery yard, Balaju",
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	var kind, make_, reg string
	var gotYear, gotOdo int
	if err := d.Pool.QueryRow(ctx, `
		select p.kind, vd.make, vd.registration_no, vd.manufacture_year, vd.odometer_km
		  from properties p join vehicle_details vd on vd.property_id = p.id
		 where p.id = $1`, id).Scan(&kind, &make_, &reg, &gotYear, &gotOdo); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if kind != "vehicle" {
		t.Errorf("kind = %q, want vehicle — it is derived from the type, not the request", kind)
	}
	if make_ != "Toyota" || reg != "BA 2 CHA 1234" || gotYear != 2018 || gotOdo != 84000 {
		t.Errorf("particulars came back as %q %q %d %d", make_, reg, gotYear, gotOdo)
	}
}

func TestAVehicleMustSayWhatItIs(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	ctx := context.Background()

	base := PropertyInput{
		Title: "Lot 12", Slug: "lot-12", Type: "bus",
		Province: "Bagmati", District: "Kathmandu", Municipality: "Kathmandu",
	}

	// No particulars at all.
	if _, err := d.SaveProperty(ctx, staffScope(f.staffA, f.orgA), nil, base); !errors.Is(err, ErrValidation) {
		t.Errorf("a vehicle with no particulars saved, or failed wrongly: %v", err)
	}

	// Particulars with no make, which vehicle_details.make refuses anyway —
	// asserted here so the answer is a readable 400 rather than a not-null
	// violation surfacing as one.
	withBlank := base
	withBlank.Vehicle = &VehicleInput{Make: "   "}
	if _, err := d.SaveProperty(ctx, staffScope(f.staffA, f.orgA), nil, withBlank); !errors.Is(err, ErrValidation) {
		t.Errorf("a vehicle with a blank make saved, or failed wrongly: %v", err)
	}
}

func TestAnUnknownTypeIsRefusedBeforeTheEnumCast(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	_, err := d.SaveProperty(context.Background(), staffScope(f.staffA, f.orgA), nil, PropertyInput{
		Title: "Something", Slug: "something", Type: "hovercraft",
		Province: "Bagmati", District: "Kathmandu", Municipality: "Kathmandu",
	})
	if !errors.Is(err, ErrValidation) {
		t.Errorf("want ErrValidation for an unknown type, got %v", err)
	}
}

func TestRetypingALotDropsTheWrongParticulars(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	ctx := context.Background()
	scope := staffScope(f.staffA, f.orgA)

	id, err := d.SaveProperty(ctx, scope, nil, PropertyInput{
		Title: "Mahindra tractor", Slug: "mahindra-tractor", Type: "tractor",
		Province: "Bagmati", District: "Kathmandu", Municipality: "Kathmandu",
		Vehicle: &VehicleInput{Make: "Mahindra", Model: "575 DI"},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}

	// Entered against the wrong lot and corrected to the plot of land it
	// actually was. The odometer reading must not survive that.
	if _, err := d.SaveProperty(ctx, scope, &id, PropertyInput{
		Title: "Plot at Bhaktapur", Slug: "mahindra-tractor", Type: "land",
		Province: "Bagmati", District: "Bhaktapur", Municipality: "Bhaktapur",
		Vehicle: &VehicleInput{Make: "Mahindra"}, // ignored: the type decides
	}); err != nil {
		t.Fatalf("retype: %v", err)
	}

	var kind string
	var details int
	if err := d.Pool.QueryRow(ctx, `
		select p.kind, (select count(*) from vehicle_details vd where vd.property_id = p.id)
		  from properties p where p.id = $1`, id).Scan(&kind, &details); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if kind != "property" {
		t.Errorf("kind = %q, want property", kind)
	}
	if details != 0 {
		t.Errorf("%d vehicle rows survived a retype to land", details)
	}
}

// The public documents have to carry the particulars, because the fact table
// and the register's cards read them from there rather than querying again.
func TestThePublicDocumentsCarryTheVehicle(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	ctx := context.Background()

	year := 2015
	id, err := d.SaveProperty(ctx, staffScope(f.staffA, f.orgA), nil, PropertyInput{
		Title: "Tata bus", Slug: "tata-bus", Type: "bus",
		Province: "Bagmati", District: "Kathmandu", Municipality: "Kathmandu",
		IsPublished: true,
		Vehicle: &VehicleInput{
			Make: "Tata", Model: "LP 909", ManufactureYear: &year,
			RegistrationNo: "BA 1 KHA 9999",
		},
	})
	if err != nil {
		t.Fatalf("save property: %v", err)
	}
	if _, err := d.SaveAuction(ctx, staffScope(f.staffA, f.orgA), nil, AuctionInput{
		PropertyID: id, Round: 1, NoticeNumber: "V/2082/01",
		SubmissionDeadline: inAWeek(), OpeningDatetime: inAWeek(),
		MinimumBid: 1500000, BidSecurityAmount: 150000, Status: "open",
	}); err != nil {
		t.Fatalf("save auction: %v", err)
	}

	raw, err := d.Listing(ctx, "tata-bus")
	if err != nil {
		t.Fatalf("listing: %v", err)
	}
	var doc struct {
		Property struct {
			Kind    string `json:"kind"`
			Vehicle *struct {
				Make           string `json:"make"`
				RegistrationNo string `json:"registration_no"`
			} `json:"vehicle"`
		} `json:"property"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if doc.Property.Kind != "vehicle" {
		t.Errorf("kind in the document = %q", doc.Property.Kind)
	}
	if doc.Property.Vehicle == nil {
		t.Fatal("the listing document carries no vehicle")
	}
	if doc.Property.Vehicle.Make != "Tata" || doc.Property.Vehicle.RegistrationNo != "BA 1 KHA 9999" {
		t.Errorf("vehicle came back as %+v", *doc.Property.Vehicle)
	}

	// And null — not an object of nulls — on the real estate the fixture
	// seeded, which is what lets a template ask whether there is a vehicle.
	raw, err = d.Listing(ctx, propSlug(t, d, f.propA))
	if err != nil {
		t.Fatalf("listing property: %v", err)
	}
	var plain struct {
		Property struct {
			Kind    string          `json:"kind"`
			Vehicle json.RawMessage `json:"vehicle"`
		} `json:"property"`
	}
	if err := json.Unmarshal(raw, &plain); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if plain.Property.Kind != "property" {
		t.Errorf("seeded listing kind = %q", plain.Property.Kind)
	}
	if got := string(plain.Property.Vehicle); got != "null" {
		t.Errorf("a property's vehicle is %s, want null", got)
	}
}

// The register's two-level type filter: one parameter that matches either a
// specific type or a whole kind, which only works because the two
// vocabularies share no value.
func TestTheRegisterFiltersAtBothLevels(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	ctx := context.Background()
	scope := staffScope(f.staffA, f.orgA)

	for _, v := range []struct{ slug, typ, make string }{
		{"a-car", "car", "Suzuki"},
		{"a-truck", "truck", "Tata"},
	} {
		id, err := d.SaveProperty(ctx, scope, nil, PropertyInput{
			Title: v.slug, Slug: v.slug, Type: v.typ,
			Province: "Bagmati", District: "Kathmandu", Municipality: "Kathmandu",
			IsPublished: true, Vehicle: &VehicleInput{Make: v.make},
		})
		if err != nil {
			t.Fatalf("save %s: %v", v.slug, err)
		}
		if _, err := d.SaveAuction(ctx, scope, nil, AuctionInput{
			PropertyID: id, Round: 1, SubmissionDeadline: inAWeek(),
			OpeningDatetime: inAWeek(), MinimumBid: 100000,
			BidSecurityAmount: 10000, Status: "open",
		}); err != nil {
			t.Fatalf("auction %s: %v", v.slug, err)
		}
	}

	count := func(typ string) int {
		raw, err := d.AuctionsIndex(ctx, AuctionsIndexParams{Type: typ, Limit: 50})
		if err != nil {
			t.Fatalf("index %q: %v", typ, err)
		}
		var doc struct {
			Total      int            `json:"total"`
			TypeCounts map[string]int `json:"type_counts"`
			KindCounts map[string]int `json:"kind_counts"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		// The facets come from the unfiltered set, so they are the same
		// whichever filter is applied — asserted here because that is what
		// keeps a filtered-away option selectable.
		if doc.KindCounts["vehicle"] != 2 || doc.KindCounts["property"] != 2 {
			t.Errorf("kind_counts = %v, want two of each", doc.KindCounts)
		}
		if doc.TypeCounts["car"] != 1 || doc.TypeCounts["house"] != 2 {
			t.Errorf("type_counts = %v", doc.TypeCounts)
		}
		if _, ok := doc.TypeCounts["land"]; ok {
			t.Error("type_counts names a type the register does not hold")
		}
		return doc.Total
	}

	// The fixture seeds two published houses, so the register holds those
	// plus the car and the truck added above.
	if n := count(""); n != 4 {
		t.Errorf("the unfiltered register holds %d, want 4", n)
	}
	if n := count("vehicle"); n != 2 {
		t.Errorf("type=vehicle matched %d, want both vehicles", n)
	}
	if n := count("car"); n != 1 {
		t.Errorf("type=car matched %d, want only the car", n)
	}
	if n := count("property"); n != 2 {
		t.Errorf("type=property matched %d, want both seeded houses", n)
	}
	if n := count("house"); n != 2 {
		t.Errorf("type=house matched %d, want both seeded houses", n)
	}
	// A type the register does not hold matches nothing — which is why the
	// picker offers only the types that are actually there.
	if n := count("land"); n != 0 {
		t.Errorf("type=land matched %d, want 0", n)
	}
}

func strPtr(s string) *string { return &s }

// inAWeek is a deadline comfortably in the future, so a notice saved in a test
// is open rather than immediately displayed as closed.
func inAWeek() time.Time { return time.Now().Add(7 * 24 * time.Hour) }

func propSlug(t *testing.T, d *DB, id uuid.UUID) string {
	t.Helper()
	var slug string
	if err := d.Pool.QueryRow(context.Background(),
		`select slug from properties where id = $1`, id).Scan(&slug); err != nil {
		t.Fatalf("slug: %v", err)
	}
	return slug
}

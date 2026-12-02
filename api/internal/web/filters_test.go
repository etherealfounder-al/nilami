package web

import (
	"strings"
	"testing"

	"github.com/UjjwolKayastha/lilami/api/locales"
)

func testPage() Page {
	return Page{Lang: "en", dict: locales.For(locales.EN)}
}

// pickerFor returns the type picker built from one set of facets.
func pickerFor(t *testing.T, kinds, types map[string]int, chosen string) Picker {
	t.Helper()
	v := indexView{
		IndexData: IndexData{KindCounts: kinds, TypeCounts: types},
		Params:    IndexParams{Type: chosen, Size: 12, Page: 1},
	}
	for _, p := range v.Filters(testPage()) {
		if p.Key == "type" {
			return p
		}
	}
	t.Fatal("no type picker")
	return Picker{}
}

// Before a single vehicle is published, the register's type picker must read
// exactly as it did when this site sold nothing but land. A new feature that
// shows up as eight empty choices is a new feature that made the old page
// worse.
func TestThePickerSaysNothingAboutVehiclesUntilThereAreSome(t *testing.T) {
	p := pickerFor(t,
		map[string]int{"property": 3},
		map[string]int{"land": 2, "house": 1},
		"")

	var labels []string
	for _, o := range p.Options {
		labels = append(labels, o.Label)
		if strings.Contains(strings.ToLower(o.Label), "vehicle") {
			t.Errorf("the picker offers %q with no vehicles on the register", o.Label)
		}
	}
	// The clear row, the group's own row, and the two types it holds.
	if len(p.Options) != 4 {
		t.Errorf("options = %v, want the clear row, the group and its two types", labels)
	}
	if p.Options[1].Value != "property" {
		t.Errorf("the group's own row is %q", p.Options[1].Value)
	}
	// Apartment and commercial are not there: a choice that guarantees an
	// empty page is the trap the districts and statuses already avoid.
	for _, o := range p.Options {
		if o.Value == "apartment" || o.Value == "commercial" {
			t.Errorf("the picker offers %q, which the register does not hold", o.Value)
		}
	}
}

// With both kinds present it is one control at two levels: each group's own
// row selects the whole kind, and the types under it are indented.
func TestThePickerOffersBothLevels(t *testing.T) {
	p := pickerFor(t,
		map[string]int{"property": 3, "vehicle": 5},
		map[string]int{"land": 2, "house": 1, "car": 3, "truck": 2},
		"vehicle")

	want := []struct {
		value string
		sub   bool
		count int
	}{
		{"", false, 0},
		{"property", false, 3},
		{"land", true, 2},
		{"house", true, 1},
		{"vehicle", false, 5},
		{"car", true, 3},
		{"truck", true, 2},
	}
	if len(p.Options) != len(want) {
		t.Fatalf("got %d options, want %d", len(p.Options), len(want))
	}
	for i, w := range want {
		got := p.Options[i]
		if got.Value != w.value {
			t.Errorf("option %d is %q, want %q", i, got.Value, w.value)
		}
		if got.Sub != w.sub {
			t.Errorf("option %q indented = %v, want %v", got.Value, got.Sub, w.sub)
		}
		if got.Count != w.count {
			t.Errorf("option %q count = %d, want %d", got.Value, got.Count, w.count)
		}
	}

	// The chosen row is marked, and the control says so, so a reader can see
	// what is filtering the page without opening it.
	if !p.Chosen || p.Current != p.Options[4].Label {
		t.Errorf("the control reads %q with Chosen=%v", p.Current, p.Chosen)
	}
	if !p.Options[4].Chosen {
		t.Error("the chosen group's row is not marked")
	}

	// Every option is an address. That is what makes a filtered register
	// shareable and crawlable, which is the whole reason these are links.
	for _, o := range p.Options {
		if !strings.HasPrefix(o.Href, "/auctions") {
			t.Errorf("option %q leads to %q", o.Value, o.Href)
		}
	}
}

// A kind holding exactly one type says the same thing twice: "All vehicles"
// and "Truck" select the same notices. Offer the specific one.
func TestAGroupOfOneCollapsesToTheTypeItself(t *testing.T) {
	p := pickerFor(t,
		map[string]int{"property": 2, "vehicle": 1},
		map[string]int{"house": 2, "tractor": 1},
		"")

	for _, o := range p.Options {
		if o.Value == "vehicle" {
			t.Error("a group with one type still offers its own row")
		}
	}
	last := p.Options[len(p.Options)-1]
	if last.Value != "tractor" || last.Sub {
		t.Errorf("the collapsed row is %q with Sub=%v, want tractor un-indented", last.Value, last.Sub)
	}
}

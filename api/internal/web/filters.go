package web

import "github.com/UjjwolKayastha/lilami/api/internal/db"

// The register's filters, as lists of addresses rather than controls.
//
// A native <select> can be styled shut but not open: the list is drawn by the
// operating system, in its own colours and its own font. On this page that was
// a grey system popup over a page built to read like a printed notice.
//
// The panel solves this with a headless combobox, but these pages run no
// JavaScript and that is the point of them — it is what makes a forwarded link
// show a title and a photograph. <details> gives the same disclosure for
// nothing: the browser already knows how to open it, close it on Escape and
// announce its state to a screen reader.
//
// Options are links, which turns out to be the better shape anyway. A filtered
// register becomes an address that can be shared, bookmarked, and followed by
// a crawler into the filtered view — none of which a form submission ever was,
// on a site whose whole purpose is being found.

// Picker is one filter: what it is called, what it currently says, and where
// each of its choices leads.
type Picker struct {
	Key     string // the query parameter it sets
	Label   string // what it says when nothing is chosen
	Current string // what it says now
	Chosen  bool   // whether anything is chosen, so the control can show it
	Options []PickerOption
}

// PickerOption is one choice. Href is the whole register at that filter, with
// every other filter left as it is.
type PickerOption struct {
	Value  string // empty clears this filter
	Label  string
	Href   string
	Count  int // 0 when this filter does not count its matches
	Chosen bool
	// Sub marks a choice that sits under the one above it, so the type picker
	// can offer "All vehicles" and then the eight kinds of vehicle in one
	// list. Only an indent; it is as selectable as any other row.
	Sub bool
}

// statusOrder is the lifecycle, so the status filter reads in the order a
// notice actually moves through rather than alphabetically — which put
// "closed" above "open" and read as a list assembled by a machine.
var statusOrder = []string{"upcoming", "open", "closed", "sold", "cancelled"}

// typeGroups is the one place the two vocabularies are written down: which
// specific types belong to which kind, and in what order a reader meets them.
//
// The register filters on a single `type` parameter that accepts either level,
// because the two sets share no value — see the comment on the predicate in
// AuctionsIndex. So this list is only about presentation: it decides that
// "All vehicles" appears above the eight vehicles and not between the houses.
var typeGroups = []struct {
	Kind  string // selects the whole group
	All   string // dictionary key for the group's own row
	Types []string
}{
	{"property", "listing.allProperties", db.PropertyTypes},
	{"vehicle", "listing.allVehicles", db.VehicleTypes},
}

// Filters builds the three pickers above the register.
//
// Built here rather than in the template because each draws on a different
// source — a map of counts, a fixed list, the districts that are actually
// represented — while the markup for all three is one partial.
func (v indexView) Filters(p Page) []Picker {
	q := v.Params

	build := func(key, label, current string, opts []PickerOption) Picker {
		pick := Picker{Key: key, Label: label, Current: label}
		// The "any" row first, which both clears the filter and is what the
		// control reads as when nothing is set.
		pick.Options = append(pick.Options, PickerOption{
			Value: "", Label: label, Href: q.Href(key, ""), Chosen: current == "",
		})
		for _, o := range opts {
			o.Href = q.Href(key, o.Value)
			o.Chosen = o.Value == current
			if o.Chosen {
				pick.Current = o.Label
				pick.Chosen = true
			}
			pick.Options = append(pick.Options, o)
		}
		return pick
	}

	// Status, in lifecycle order, and only the ones this register holds.
	var statuses []PickerOption
	for _, k := range statusOrder {
		if n, ok := v.StatusCounts[k]; ok {
			statuses = append(statuses, PickerOption{Value: k, Label: p.StatusLabel(k), Count: n})
		}
	}
	// Anything the database reports that this list does not know about, so a
	// new status is visible here before anyone remembers to add it above.
	for k, n := range v.StatusCounts {
		if !known(statusOrder, k) {
			statuses = append(statuses, PickerOption{Value: k, Label: p.StatusLabel(k), Count: n})
		}
	}

	// Type, at both levels, and only what this register holds.
	//
	// The counts are what make this safe to filter down to: before a single
	// vehicle is published the group contributes nothing, so the picker reads
	// exactly as it did when this site sold only land. It also means no row
	// here is a choice that guarantees an empty page, which is the trap the
	// districts and statuses above were already written to avoid.
	var types []PickerOption
	for _, g := range typeGroups {
		kindTotal := v.KindCounts[g.Kind]
		if kindTotal == 0 {
			continue
		}
		group := []PickerOption{{Value: g.Kind, Label: p.S(g.All), Count: kindTotal}}
		for _, t := range g.Types {
			if n, ok := v.TypeCounts[t]; ok && n > 0 {
				group = append(group, PickerOption{Value: t, Label: p.TypeLabel(t), Count: n, Sub: true})
			}
		}
		// A group whose own row is the only row in it says nothing the row
		// beneath would not: one kind of vehicle on the register means "All
		// vehicles" and "Truck" select the same notices. Offer the specific
		// one, which is the more useful label.
		if len(group) == 2 {
			group = group[1:]
			group[0].Sub = false
		}
		types = append(types, group...)
	}

	var districts []PickerOption
	for _, d := range v.Districts {
		districts = append(districts, PickerOption{Value: d, Label: d})
	}

	return []Picker{
		build("status", p.S("listing.anyStatus"), q.Status, statuses),
		build("type", p.S("listing.allTypes"), q.Type, types),
		build("district", p.S("listing.allDistricts"), q.District, districts),
	}
}

func known(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

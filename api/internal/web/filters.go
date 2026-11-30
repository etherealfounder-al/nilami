package web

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
}

// statusOrder is the lifecycle, so the status filter reads in the order a
// notice actually moves through rather than alphabetically — which put
// "closed" above "open" and read as a list assembled by a machine.
var statusOrder = []string{"upcoming", "open", "closed", "sold", "cancelled"}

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

	var types []PickerOption
	for _, t := range []string{"land", "house", "apartment", "commercial"} {
		types = append(types, PickerOption{Value: t, Label: p.TypeLabel(t)})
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

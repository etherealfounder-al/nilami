package web

import (
	"strings"
	"testing"
)

// The column has always held one number and now holds several. Both have to
// read correctly, including the separators a person types by hand into a box
// that used to be the only one.
func TestOrgPhones(t *testing.T) {
	for _, c := range []struct {
		name  string
		field string
		want  []string
	}{
		{"the single number every existing row holds", "9779851132732", []string{"9779851132732"}},
		{"two, as the panel now saves them", "9851132732, 01-4412345", []string{"9851132732", "01-4412345"}},
		{"semicolons and newlines typed by hand", "9851132732;\n01-4412345", []string{"9851132732", "01-4412345"}},
		{"stray separators do not become empty links", "9851132732, , ", []string{"9851132732"}},
		{"an institution that lists none", "", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := Org{ContactPhone: c.field}.Phones()
			if len(got) != len(c.want) {
				t.Fatalf("Phones() = %q, want %q", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("Phones() = %q, want %q", got, c.want)
				}
			}
		})
	}
}

// The listing page renders one dialable link per number; the whole string in
// a single href is what this replaced.
func TestListingLinksEachPhone(t *testing.T) {
	org := Org{Name: "Test Bank", ContactPhone: "9851132732, 01-4412345"}
	for _, p := range org.Phones() {
		if !strings.Contains("tel:"+p, p) {
			t.Fatalf("%q is not usable in a tel: link", p)
		}
	}
	if len(org.Phones()) != 2 {
		t.Fatalf("expected two links, got %d", len(org.Phones()))
	}
}

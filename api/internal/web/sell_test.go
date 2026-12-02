package web

import (
	"strings"
	"testing"

	"github.com/UjjwolKayastha/lilami/api/internal/db"
)

// A figure as a person writes one. Refusing "12,00,000" because it is not a
// bare integer would be this form's most annoying feature, and the reader
// would watch their own asking price vanish.
func TestParseAmountTakesAFigureAsPeopleWriteIt(t *testing.T) {
	for _, c := range []struct {
		in   string
		want float64
		ok   bool
	}{
		{"", 0, true},                // nothing said, which is allowed
		{"5000000", 5000000, true},   // plainly
		{"50,00,000", 5000000, true}, // Indian grouping
		{"5,000,000", 5000000, true}, // the other grouping
		{"50 00 000", 5000000, true}, // spaces, as a phone keypad produces
		{"1200000.50", 1200000.50, true},
		{"abc", 0, false},
		{"-500", 0, false},
		{"9e14", 0, false}, // past anything real, and past the column
	} {
		got, ok := parseAmount(c.in)
		if ok != c.ok {
			t.Errorf("parseAmount(%q) ok = %v, want %v", c.in, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if c.in == "" {
			if got != nil {
				t.Errorf("parseAmount(%q) = %v, want nil", c.in, *got)
			}
			continue
		}
		if got == nil || *got != c.want {
			t.Errorf("parseAmount(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

// A crawler walking /sell/status/<anything> must cost nothing, so the shape is
// checked before a query is made.
func TestOnlyAPlausibleTokenReachesTheDatabase(t *testing.T) {
	for _, bad := range []string{
		"", "short",
		strings.Repeat("a", db.TokenLength+1), strings.Repeat("a", db.TokenLength-1),
		"ABCDEFGHJKMNPQRS", // upper case: not what newSaleToken emits
		"iiiiiiiiiiiiiiii", // in no alphabet of ours
		"0000000000000000", // nor these
		"../../etc/passwd",
		"aaaaaaaaaaaaaaa;",
	} {
		if plausibleToken(bad) {
			t.Errorf("plausibleToken(%q) accepted it", bad)
		}
	}

	// And every character the generator can emit must be accepted, at the
	// length it emits. This gate and that generator are in different
	// packages, so the two facts they share — the alphabet and the length —
	// are exported rather than written down twice; if they ever disagreed,
	// the only link an owner has would stop reaching their request and
	// nothing else would say so.
	//
	// newSaleToken itself is unexported and cannot be called from here, so
	// this covers the agreement rather than the randomness. The randomness is
	// asserted in the db package, against the same two constants.
	for i := 0; i < len(db.TokenAlphabet); i++ {
		tok := strings.Repeat(string(db.TokenAlphabet[i]), db.TokenLength)
		if !plausibleToken(tok) {
			t.Fatalf("plausibleToken rejects %q, which the generator can emit", tok)
		}
	}
}

// The owner's three stages, which are fewer than the four the panel works in:
// 'new' and 'reviewing' are both "with us" as far as they are concerned.
func TestTheTrackerCollapsesTheFourStatesIntoThree(t *testing.T) {
	for _, c := range []struct {
		status  string
		done    int
		settled bool
	}{
		{"new", 1, false},
		{"reviewing", 2, false},
		{"accepted", 3, true},
		{"declined", 3, true},
	} {
		v := statusView{sellStatus: sellStatus{Status: c.status}}
		stages := v.Stages()
		if len(stages) != 3 {
			t.Fatalf("%s: %d stages", c.status, len(stages))
		}
		done := 0
		nows := 0
		for _, s := range stages {
			if s.Done {
				done++
			}
			if s.Now {
				nows++
			}
		}
		if done != c.done {
			t.Errorf("%s: %d stages reached, want %d", c.status, done, c.done)
		}
		if nows != 1 {
			t.Errorf("%s: %d stages marked current, want exactly 1", c.status, nows)
		}
		if v.Settled() != c.settled {
			t.Errorf("%s: Settled() = %v", c.status, v.Settled())
		}
	}

	if (statusView{sellStatus: sellStatus{Status: "accepted"}}).Accepted() != true {
		t.Error("an accepted request does not report itself accepted")
	}
	if (statusView{sellStatus: sellStatus{Status: "declined"}}).Accepted() != false {
		t.Error("a declined request reports itself accepted")
	}
}

// The reference is read out over a telephone, so it is set in fours. The
// address itself stays unbroken.
func TestTheReferenceIsSpelledInFours(t *testing.T) {
	v := statusView{sellStatus: sellStatus{Token: "k7m2pq9x4rtbn6wz"}}
	if got := v.Grouped(); got != "k7m2 pq9x 4rtb n6wz" {
		t.Errorf("Grouped() = %q", got)
	}
	if v.Token != "k7m2pq9x4rtbn6wz" {
		t.Error("grouping changed the token itself")
	}
}

// Live means there is a published notice to send the owner to. A draft is
// withheld: a link to one is a 404, which reads as the institution having lost
// the file.
func TestLiveNeedsAPublishedNotice(t *testing.T) {
	slug := "alpha-house"
	for _, c := range []struct {
		slug *string
		want bool
	}{
		{nil, false},
		{strAddr(""), false},
		{&slug, true},
	} {
		v := statusView{sellStatus: sellStatus{PropertySlug: c.slug}}
		if v.Live() != c.want {
			t.Errorf("Live() with %v = %v, want %v", c.slug, v.Live(), c.want)
		}
	}
}

func strAddr(s string) *string { return &s }

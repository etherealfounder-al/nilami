package web

import "testing"

// A notice must publish the share it actually charges. The percentage column
// arrived after these pages did, so both paths have to stay right: a notice
// that carries one prints it, and one that does not keeps the figure derived
// from its two amounts, which is what it has always published.
func TestSecurityPercent(t *testing.T) {
	pct := func(f float64) *float64 { return &f }

	for _, c := range []struct {
		name string
		l    Listing
		want string
	}{
		{"stored percentage wins over the derived one",
			Listing{MinimumBid: 1_200_000, BidSecurityAmount: 100_000, BidSecurityPct: pct(10)}, "10"},
		{"ten per cent of a valuation under the opening bid",
			// 10% of a 1,000,000 valuation, opening at 1,200,000: deriving from
			// the minimum bid would publish 8.3 where the notice says 10.
			Listing{MinimumBid: 1_200_000, BidSecurityAmount: 100_000, BidSecurityPct: pct(10)}, "10"},
		{"a half-percent figure survives",
			Listing{MinimumBid: 1_000_000, BidSecurityAmount: 25_000, BidSecurityPct: pct(2.5)}, "2.5"},
		{"no stored percentage falls back to the derivation",
			Listing{MinimumBid: 1_000_000, BidSecurityAmount: 100_000}, "10"},
		{"derivation still guards a zero minimum bid",
			Listing{MinimumBid: 0, BidSecurityAmount: 50_000}, "0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.l.SecurityPercent(); got != c.want {
				t.Fatalf("SecurityPercent() = %q, want %q", got, c.want)
			}
		})
	}
}

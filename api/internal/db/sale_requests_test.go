package db

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/UjjwolKayastha/lilami/api/internal/auth"
	"github.com/google/uuid"
)

// queue is what one scope sees, unwrapped for decodeList: Go will spread a
// two-value call only when it is the whole argument list, and decodeList also
// takes the testing handle.
func queue(t *testing.T, d *DB, scope auth.Scope) []map[string]any {
	t.Helper()
	doc, err := d.SaleRequests(context.Background(), scope)
	return decodeList(t, doc, err)
}

func validRequest() SaleRequestInput {
	return SaleRequestInput{
		Kind: "property", FullName: "Sita Sharma", Phone: "9801234567",
		Headline: "4 aana with a house at Budhanilkantha",
		District: "Kathmandu", Municipality: "Budhanilkantha",
	}
}

func TestATokenIsUnguessableAndSpeakable(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		tok, err := newSaleToken()
		if err != nil {
			t.Fatalf("token: %v", err)
		}
		if len(tok) != 16 {
			t.Fatalf("token %q is %d characters", tok, len(tok))
		}
		if seen[tok] {
			t.Fatalf("token %q came up twice in 500", tok)
		}
		seen[tok] = true
		// The whole point of the alphabet: nothing in a token should be
		// ambiguous when it is read out over a telephone.
		for _, r := range tok {
			if !strings.ContainsRune(TokenAlphabet, r) {
				t.Fatalf("token %q contains %q, which is not in the alphabet", tok, r)
			}
		}
		if strings.ContainsAny(tok, "ilou01") {
			t.Fatalf("token %q contains a character that is ambiguous out loud", tok)
		}
	}
}

func TestFilingARequestAndReadingItBack(t *testing.T) {
	d := testDB(t)
	seed(t, d)
	ctx := context.Background()

	token, err := d.CreateSaleRequest(ctx, validRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	raw, err := d.SaleRequestByToken(ctx, token)
	if err != nil {
		t.Fatalf("by token: %v", err)
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row["status"] != "new" {
		t.Errorf("status = %v, want new", row["status"])
	}
	if row["headline"] != "4 aana with a house at Budhanilkantha" {
		t.Errorf("headline = %v", row["headline"])
	}
	// The owner's own view must not carry the internal remarks about them,
	// nor the telephone number, which is the one thing here worth harvesting
	// if a link ever leaks.
	for _, leaked := range []string{"staff_note", "phone", "email", "id"} {
		if _, ok := row[leaked]; ok {
			t.Errorf("the public view exposes %q", leaked)
		}
	}

	// A wrong token is a miss, not an error, and says nothing about whether
	// anything is there.
	raw, err = d.SaleRequestByToken(ctx, "zzzzzzzzzzzzzzzz")
	if err == nil && len(raw) > 0 && string(raw) != "null" {
		t.Errorf("a wrong token returned %s", raw)
	}
}

func TestARequestIsValidatedInTheStoreToo(t *testing.T) {
	d := testDB(t)
	seed(t, d)
	ctx := context.Background()

	for name, mutate := range map[string]func(*SaleRequestInput){
		"no name":        func(in *SaleRequestInput) { in.FullName = "" },
		"one letter":     func(in *SaleRequestInput) { in.FullName = "S" },
		"no phone":       func(in *SaleRequestInput) { in.Phone = "" },
		"short phone":    func(in *SaleRequestInput) { in.Phone = "123" },
		"no headline":    func(in *SaleRequestInput) { in.Headline = "  " },
		"bad email":      func(in *SaleRequestInput) { in.Email = "not-an-address" },
		"absurd price":   func(in *SaleRequestInput) { v := 9e14; in.ExpectedPrice = &v },
		"negative price": func(in *SaleRequestInput) { v := -1.0; in.ExpectedPrice = &v },
	} {
		in := validRequest()
		mutate(&in)
		if _, err := d.CreateSaleRequest(ctx, in); !errors.Is(err, ErrValidation) {
			t.Errorf("%s: want ErrValidation, got %v", name, err)
		}
	}

	// A number written the way people write them is not a validation failure.
	in := validRequest()
	in.Phone = "+977-9801-234567"
	if _, err := d.CreateSaleRequest(ctx, in); err != nil {
		t.Errorf("a formatted telephone number was refused: %v", err)
	}
}

func TestOneNumberCannotFloodTheQueue(t *testing.T) {
	d := testDB(t)
	seed(t, d)
	ctx := context.Background()

	for i := 0; i < maxDailyPerSalePhone; i++ {
		if _, err := d.CreateSaleRequest(ctx, validRequest()); err != nil {
			t.Fatalf("request %d: %v", i+1, err)
		}
	}
	if _, err := d.CreateSaleRequest(ctx, validRequest()); !errors.Is(err, ErrTooMany) {
		t.Errorf("the cap did not hold: %v", err)
	}

	// Another number is unaffected: the cap is per telephone, because a lead
	// has to leave a number somebody can ring back.
	other := validRequest()
	other.Phone = "9811111111"
	if _, err := d.CreateSaleRequest(ctx, other); err != nil {
		t.Errorf("a different number was caught by the per-number cap: %v", err)
	}
}

func TestAnUnapprovedInstitutionCannotBeAddressed(t *testing.T) {
	d := testDB(t)
	seed(t, d)
	ctx := context.Background()

	var pending uuid.UUID
	if err := d.Pool.QueryRow(ctx,
		`insert into organizations (slug, name, approved) values ('pending','Pending Bank',false) returning id`,
	).Scan(&pending); err != nil {
		t.Fatalf("org: %v", err)
	}

	in := validRequest()
	in.OrganizationID = &pending
	token, err := d.CreateSaleRequest(ctx, in)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	var org *uuid.UUID
	if err := d.Pool.QueryRow(ctx,
		`select organization_id from sale_requests where token = $1`, token).Scan(&org); err != nil {
		t.Fatalf("read back: %v", err)
	}
	if org != nil {
		// Filing it with an institution nobody has admitted yet would put the
		// lead somewhere no officer is looking.
		t.Errorf("the request was addressed to an unapproved institution")
	}
}

// Who sees a lead, which is the rule this feature turns on.
func TestTheQueueIsScopedAndReviewingClaims(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	ctx := context.Background()

	// One addressed to Alpha, one open to anybody.
	addressed := validRequest()
	addressed.OrganizationID = &f.orgA
	addressed.Headline = "Addressed to Alpha"
	addressed.Phone = "9801111111"
	if _, err := d.CreateSaleRequest(ctx, addressed); err != nil {
		t.Fatalf("addressed: %v", err)
	}
	open := validRequest()
	open.Headline = "Open to anybody"
	open.Phone = "9802222222"
	if _, err := d.CreateSaleRequest(ctx, open); err != nil {
		t.Fatalf("open: %v", err)
	}

	headlines := func(rows []map[string]any) []string {
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r["headline"].(string))
		}
		return out
	}

	alpha := queue(t, d, staffScope(f.staffA, f.orgA))
	if got := headlines(alpha); len(got) != 2 {
		t.Errorf("Alpha sees %v, want its own and the open one", got)
	}

	beta := queue(t, d, staffScope(f.staffB, f.orgB))
	if len(beta) != 1 || beta[0]["headline"] != "Open to anybody" {
		t.Errorf("Beta sees %v, want only the open one", beta)
	}

	all := queue(t, d, platformScope(f.platform))
	if len(all) != 2 {
		t.Errorf("the platform administrator sees %d, want 2", len(all))
	}

	// Beta reviews the open lead, which claims it. Alpha must stop seeing it.
	var openID uuid.UUID
	if err := d.Pool.QueryRow(ctx,
		`select id from sale_requests where headline = 'Open to anybody'`).Scan(&openID); err != nil {
		t.Fatalf("id: %v", err)
	}
	if err := d.UpdateSaleRequest(ctx, staffScope(f.staffB, f.orgB), openID, "reviewing", "Rang them, waiting on the lalpurja"); err != nil {
		t.Fatalf("review: %v", err)
	}

	alpha = queue(t, d, staffScope(f.staffA, f.orgA))
	if len(alpha) != 1 || alpha[0]["headline"] != "Addressed to Alpha" {
		t.Errorf("after Beta claimed the open lead, Alpha sees %v", alpha)
	}
	beta = queue(t, d, staffScope(f.staffB, f.orgB))
	if len(beta) != 1 || beta[0]["status"] != "reviewing" {
		t.Errorf("Beta's claimed lead reads %v", beta)
	}

	// And Alpha can no longer act on it either, which is the half that
	// matters: the predicate is in the statement, not in the list.
	if err := d.UpdateSaleRequest(ctx, staffScope(f.staffA, f.orgA), openID, "declined", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("Alpha declined a lead Beta had claimed: %v", err)
	}
}

func TestOnlyTheFourStatesAreAccepted(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	ctx := context.Background()

	token, err := d.CreateSaleRequest(ctx, validRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var id uuid.UUID
	if err := d.Pool.QueryRow(ctx,
		`select id from sale_requests where token = $1`, token).Scan(&id); err != nil {
		t.Fatalf("id: %v", err)
	}

	// Refused here rather than by the enum cast, so the answer is a 400 about
	// the request and not a 500 from Postgres.
	if err := d.UpdateSaleRequest(ctx, staffScope(f.staffA, f.orgA), id, "approved", ""); !errors.Is(err, ErrValidation) {
		t.Errorf("want ErrValidation for an unknown state, got %v", err)
	}
	for _, ok := range []string{"new", "reviewing", "accepted", "declined"} {
		if err := d.UpdateSaleRequest(ctx, staffScope(f.staffA, f.orgA), id, ok, ""); err != nil {
			t.Errorf("%s was refused: %v", ok, err)
		}
	}
}

func TestLinkingARequestToAListing(t *testing.T) {
	d := testDB(t)
	f := seed(t, d)
	ctx := context.Background()

	token, err := d.CreateSaleRequest(ctx, validRequest())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var id uuid.UUID
	if err := d.Pool.QueryRow(ctx,
		`select id from sale_requests where token = $1`, token).Scan(&id); err != nil {
		t.Fatalf("id: %v", err)
	}

	// Beta's listing is not Alpha's to attach — otherwise an officer could
	// point their own lead's status page at a stranger's notice.
	if err := d.LinkSaleRequestProperty(ctx, staffScope(f.staffA, f.orgA), id, f.propB); !errors.Is(err, ErrNotFound) {
		t.Errorf("Alpha attached Beta's listing: %v", err)
	}

	if err := d.LinkSaleRequestProperty(ctx, staffScope(f.staffA, f.orgA), id, f.propA); err != nil {
		t.Fatalf("link: %v", err)
	}

	raw, err := d.SaleRequestByToken(ctx, token)
	if err != nil {
		t.Fatalf("by token: %v", err)
	}
	var row map[string]any
	if err := json.Unmarshal(raw, &row); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if row["status"] != "accepted" {
		t.Errorf("status = %v, want accepted", row["status"])
	}
	// The reward for having filled the form in: the owner's own page links to
	// the notice their asset became.
	if row["property_slug"] != "alpha-house" {
		t.Errorf("property_slug = %v", row["property_slug"])
	}
	if row["organization_name"] != "Alpha Bank" {
		t.Errorf("the lead was not claimed on acceptance: %v", row["organization_name"])
	}

	// An unpublished listing is withheld, because a link to a draft notice is
	// a 404 and reads as the institution having lost the file.
	if _, err := d.Pool.Exec(ctx,
		`update properties set is_published = false where id = $1`, f.propA); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	raw, _ = d.SaleRequestByToken(ctx, token)
	_ = json.Unmarshal(raw, &row)
	if row["property_slug"] != nil {
		t.Errorf("an unpublished listing was offered to the owner: %v", row["property_slug"])
	}
}

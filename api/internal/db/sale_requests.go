package db

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/UjjwolKayastha/lilami/api/internal/auth"
	"github.com/google/uuid"
)

// Sale requests: the one row the public writes that is not a signup.
//
// The shape follows RequestOrganization in mutations.go, which is the only
// other unauthenticated write in this system, and for the same reasons: the
// limits live in the transaction that inserts, because a check performed
// beforehand is a check a second request can slip past.
//
// What the caller may ask for is deliberately small. A request is a lead, not
// a listing — it cannot publish itself, set a price anybody sees, or name a
// slug. Turning one into a notice is an officer opening the ordinary editor,
// which is where the documents get looked at.

var (
	// ErrTooMany is the flood cap, kept apart from ErrValidation because the
	// answer a reader needs is different: nothing about their form is wrong,
	// and telling them to check it would send them round a loop they cannot
	// get out of.
	ErrTooMany = errors.New("too many requests")

	// How many unreviewed requests may be waiting at once, and how many one
	// phone number may file in a day.
	//
	// The global cap is generous because this queue is the feature rather
	// than a side door: a tight one would be a denial of service against the
	// thing the page exists to do. The per-number cap is the tight one, since
	// a script filing a thousand leads has to vary the number it leaves for
	// someone to ring back, and a number that does not answer is a lead an
	// officer discards in a second.
	maxOpenSaleRequests  = 500
	maxDailyPerSalePhone = 5
)

// saleRequestStatuses is the lifecycle, and the set an officer may move a
// request into. Written here rather than relying on the enum cast to refuse a
// bad value, so the answer is 400 and not a 500 from Postgres.
var saleRequestStatuses = []string{"new", "reviewing", "accepted", "declined"}

// ValidSaleRequestStatus reports whether a status is one of the four.
func ValidSaleRequestStatus(s string) bool {
	for _, v := range saleRequestStatuses {
		if v == s {
			return true
		}
	}
	return false
}

// TokenAlphabet is what a status link is spelled with.
//
// Not base64 like a session token, because the two are read by different
// things. A session token is only ever copied by a browser, so its only job is
// to be long. This one gets read out over a telephone by an officer to an
// owner who has lost their link, so it leaves out everything that is ambiguous
// when spoken or written down: i and l and 1, o and 0, u against v. Sixteen
// characters of the remaining thirty-two is eighty bits, which is far past
// guessable and still short enough to say in four groups of four.
const TokenAlphabet = "23456789abcdefghjkmnpqrstvwxyz"

// TokenLength is how many of those characters a token is.
//
// Exported alongside the alphabet because the page that serves a status link
// checks a token's shape before making a query — so a crawler walking
// /sell/status/<anything> costs nothing — and that check has to agree with
// this generator exactly. If it did not, the only link an owner has would
// stop reaching their request, and nothing would say so.
//
// Sixteen of thirty symbols is a little over eighty bits.
const TokenLength = 16

// newSaleToken returns an unguessable, speakable token.
//
// The modulo bias here is the reason the alphabet is read from a byte masked
// to 5 bits and retried rather than taken as b%30: with 30 symbols the first
// two would otherwise come up slightly more often, which is a small bias but
// an avoidable one in a value whose whole job is to be unpredictable.
func newSaleToken() (string, error) {
	const n = TokenLength
	out := make([]byte, 0, n)
	buf := make([]byte, n*2)
	for len(out) < n {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			if len(out) == n {
				break
			}
			if i := int(b & 0x1f); i < len(TokenAlphabet) {
				out = append(out, TokenAlphabet[i])
			}
		}
	}
	return string(out), nil
}

// SaleRequestInput is the public form, after the page has had its say about
// the wording of any complaint.
type SaleRequestInput struct {
	Kind           string
	FullName       string
	Phone          string
	Email          string
	District       string
	Municipality   string
	Address        string
	Headline       string
	Details        string
	ExpectedPrice  *float64
	OrganizationID *uuid.UUID
}

// CreateSaleRequest files one and returns its token.
//
// Validated again here although the page validates first. The page's checks
// exist to write a useful message beside the right field; these exist because
// this method is reachable by anything that can speak HTTP, and a store that
// trusts its caller is a store with no rules.
func (d *DB) CreateSaleRequest(ctx context.Context, in SaleRequestInput) (string, error) {
	in.Kind = strings.TrimSpace(in.Kind)
	if in.Kind != "property" && in.Kind != "vehicle" {
		in.Kind = "property"
	}
	in.FullName = truncate(strings.TrimSpace(in.FullName), 120)
	in.Phone = truncate(strings.TrimSpace(in.Phone), 40)
	in.Email = truncate(strings.ToLower(strings.TrimSpace(in.Email)), 160)
	in.Headline = truncate(strings.TrimSpace(in.Headline), 200)
	in.Details = truncate(strings.TrimSpace(in.Details), 4000)
	in.District = truncate(strings.TrimSpace(in.District), 80)
	in.Municipality = truncate(strings.TrimSpace(in.Municipality), 120)
	in.Address = truncate(strings.TrimSpace(in.Address), 240)

	if len([]rune(in.FullName)) < 2 || len([]rune(in.Headline)) < 4 {
		return "", ErrValidation
	}
	if digits(in.Phone) < 7 {
		return "", ErrValidation
	}
	// Optional, but a malformed one is worse than none: it reads as a way to
	// reach this person and is not.
	if in.Email != "" && !emailPattern.MatchString(in.Email) {
		return "", ErrValidation
	}
	if in.ExpectedPrice != nil && (*in.ExpectedPrice < 0 || *in.ExpectedPrice > 1e13) {
		return "", ErrValidation
	}

	token, err := newSaleToken()
	if err != nil {
		return "", err
	}

	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)

	// Both caps in the inserting transaction, for the reason the pending-org
	// cap is: checked beforehand, two simultaneous requests both pass.
	var open, today int
	if err := tx.QueryRow(ctx, `
		select
			(select count(*) from sale_requests where status in ('new', 'reviewing')),
			(select count(*) from sale_requests
			  where phone = $1 and created_at > now() - interval '24 hours')`,
		in.Phone).Scan(&open, &today); err != nil {
		return "", err
	}
	if open >= maxOpenSaleRequests || today >= maxDailyPerSalePhone {
		return "", ErrTooMany
	}

	// The institution must exist and be approved. An unapproved one is not
	// yet operating, so addressing a request to it would file the lead
	// somewhere nobody is looking; null is the honest answer and means the
	// request is offered to everyone.
	var org *uuid.UUID
	if in.OrganizationID != nil && *in.OrganizationID != uuid.Nil {
		var ok bool
		if err := tx.QueryRow(ctx,
			`select exists (select 1 from organizations where id = $1 and approved)`,
			*in.OrganizationID).Scan(&ok); err != nil {
			return "", err
		}
		if ok {
			org = in.OrganizationID
		}
	}

	if _, err := tx.Exec(ctx, `
		insert into sale_requests (token, kind, full_name, phone, email,
			district, municipality, address, headline, details, expected_price,
			organization_id)
		values ($1, $2::asset_kind, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		token, in.Kind, in.FullName, in.Phone, in.Email,
		in.District, in.Municipality, in.Address, in.Headline, in.Details,
		in.ExpectedPrice, org,
	); err != nil {
		return "", classify(err)
	}
	return token, tx.Commit(ctx)
}

// saleRequestTenant is who may see a request.
//
// A platform administrator sees every one. Institution staff see the ones
// addressed to them, and the ones addressed to nobody — those are offered to
// the whole portal, and the first officer to move one out of 'new' stamps
// their institution on it, so from that moment it is theirs alone and no
// second institution is quietly working the same lead.
const saleRequestTenant = `($2 or sr.organization_id is null or sr.organization_id = $1)`

// saleRequestJSON is one row as the panel reads it. The token is included
// deliberately: an owner who has lost their link rings the institution, and
// the officer has to be able to read it back to them.
const saleRequestJSON = `
	jsonb_build_object(
		'id', sr.id, 'token', sr.token, 'kind', sr.kind,
		'status', sr.status,
		'full_name', sr.full_name, 'phone', sr.phone, 'email', sr.email,
		'district', sr.district, 'municipality', sr.municipality,
		'address', sr.address,
		'headline', sr.headline, 'details', sr.details,
		'expected_price', sr.expected_price,
		'staff_note', sr.staff_note,
		'organization_id', sr.organization_id,
		'organization_name', o.name,
		'property_id', sr.property_id,
		'property_slug', p.slug,
		'property_title', p.title,
		'created_at', sr.created_at, 'updated_at', sr.updated_at
	)`

const saleRequestFrom = `
	  from sale_requests sr
	  left join organizations o on o.id = sr.organization_id
	  left join properties p on p.id = sr.property_id`

// SaleRequests is the triage queue.
func (d *DB) SaleRequests(ctx context.Context, s auth.Scope) ([]byte, error) {
	org, all := s.Tenant()
	const q = `
		select coalesce(jsonb_agg(row order by row->>'created_at' desc), '[]'::jsonb)
		  from (
			select ` + saleRequestJSON + ` as row` + saleRequestFrom + `
			 where ` + saleRequestTenant + `
		  ) t`
	return d.JSON(ctx, q, org, all)
}

// SaleRequest is one row, for the detail panel.
func (d *DB) SaleRequest(ctx context.Context, s auth.Scope, id string) ([]byte, error) {
	org, all := s.Tenant()
	const q = `
		select ` + saleRequestJSON + saleRequestFrom + `
		 where sr.id = $3 and ` + saleRequestTenant
	return d.JSON(ctx, q, org, all, id)
}

// SaleRequestByToken is the owner's own view, which needs no account.
//
// A separate, much smaller projection than the panel's: whoever holds this
// link filled the form in, so they learn nothing from their own answers, but
// the staff note is an internal remark about them and the phone number is the
// one piece here that would be worth harvesting if a link ever leaked.
func (d *DB) SaleRequestByToken(ctx context.Context, token string) ([]byte, error) {
	const q = `
		select jsonb_build_object(
			'token', sr.token, 'kind', sr.kind, 'status', sr.status,
			'headline', sr.headline, 'full_name', sr.full_name,
			'district', sr.district, 'municipality', sr.municipality,
			'organization_name', o.name,
			'property_slug', case when p.is_published then p.slug end,
			'property_title', case when p.is_published then p.title end,
			'created_at', sr.created_at, 'updated_at', sr.updated_at
		)
		  from sale_requests sr
		  left join organizations o on o.id = sr.organization_id
		  left join properties p on p.id = sr.property_id
		 where sr.token = $1`
	return d.JSON(ctx, q, token)
}

// UpdateSaleRequest records a triage decision, and claims the lead.
//
// The claim is the coalesce: an unaddressed request becomes this institution's
// the first time one of its officers touches it, and an addressed one does not
// move. A platform administrator reviewing an unaddressed request leaves it
// unaddressed, because they have no institution to claim it for — which is
// correct, and is why the id is passed rather than read from the scope inside
// the statement.
func (d *DB) UpdateSaleRequest(ctx context.Context, s auth.Scope, id uuid.UUID, status, note string) error {
	if !ValidSaleRequestStatus(status) {
		return ErrValidation
	}
	org, all := s.Tenant()

	// Null for the platform administrator, whose scope carries no institution.
	var claim *uuid.UUID
	if !s.IsPlatformAdmin && org != uuid.Nil {
		claim = &org
	}

	tag, err := d.Pool.Exec(ctx, `
		update sale_requests sr
		   set status = $4::sale_request_status,
		       staff_note = $5,
		       organization_id = coalesce(sr.organization_id, $6),
		       updated_at = now()
		 where sr.id = $3 and `+saleRequestTenant,
		org, all, id, status, truncate(strings.TrimSpace(note), 2000), claim)
	if err := classify(err); err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// LinkSaleRequestProperty records which listing a request became.
//
// Called after the property is saved, so the two are separate writes: the
// editor is the ordinary one and knows nothing about requests, and a listing
// that saved but failed to be linked is a listing, which is the right way for
// that to fail. The property must be inside the caller's scope, or an officer
// could attach their institution's lead to a stranger's listing and publish a
// link to it from the owner's status page.
func (d *DB) LinkSaleRequestProperty(ctx context.Context, s auth.Scope, id, propertyID uuid.UUID) error {
	org, all := s.Tenant()
	tag, err := d.Pool.Exec(ctx, `
		update sale_requests sr
		   set property_id = $4,
		       status = 'accepted',
		       organization_id = coalesce(sr.organization_id, $5),
		       updated_at = now()
		 where sr.id = $3
		   and `+saleRequestTenant+`
		   and exists (select 1 from properties p where p.id = $4 and ($2 or p.organization_id = $1))`,
		org, all, id, propertyID, claimOrNil(s, org))
	if err := classify(err); err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func claimOrNil(s auth.Scope, org uuid.UUID) *uuid.UUID {
	if s.IsPlatformAdmin || org == uuid.Nil {
		return nil
	}
	return &org
}

// digits counts the digits in a string, which is how a telephone number is
// checked here. Matching a pattern would mean deciding whose formatting is
// correct: +977-9801-234567, 9801234567 and 01-4412345 are all numbers
// somebody will type, and refusing any of them refuses a real seller.
func digits(s string) int {
	n := 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			n++
		}
	}
	return n
}

// SellOrganizations is the institution picker on the public sale-request form.
//
// Approved institutions only, for the reason SignupOrganizations gives: an
// unreviewed request must not be able to advertise a name to every later
// visitor. The logo comes too, because the picker on that page is a row of
// marks rather than a dropdown — an owner recognises their bank by its logo
// faster than by its registered name.
func (d *DB) SellOrganizations(ctx context.Context) ([]byte, error) {
	return d.JSON(ctx, `
		select coalesce(jsonb_agg(jsonb_build_object(
			'id', id, 'name', name, 'name_np', name_np, 'logo_url', logo_url
		) order by name), '[]'::jsonb)
		  from organizations where approved`)
}

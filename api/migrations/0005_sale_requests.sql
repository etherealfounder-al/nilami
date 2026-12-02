-- Sale requests: an owner asking an institution to sell something for them.
--
-- Everything else on this portal flows one way. An institution publishes a
-- notice and the public reads it. This is the first row the public writes, and
-- it is modelled on the only other one — RequestOrganization in mutations.go,
-- which the signup form submits before an account exists.
--
-- It is deliberately not a listing. An accepted request becomes a property and
-- a notice through the ordinary editor, entered by an officer who has seen the
-- documents; until then it is a lead, and a lead that could publish itself
-- would be an unverified claim of ownership on a page that says an institution
-- is selling the thing.
--
-- No member accounts. Tracking a request needs an address to come back to, and
-- an account for that would need a password reset, an email verification and a
-- mailer — none of which this system has. The token below is that address
-- instead: one unguessable URL, shown once when the request is filed.

create type sale_request_status as enum ('new', 'reviewing', 'accepted', 'declined');

create table if not exists sale_requests (
  id              uuid primary key default gen_random_uuid(),

  -- The capability URL. Stored as issued rather than hashed, which is the one
  -- place this schema departs from how sessions.go treats a secret.
  --
  -- A session hash protects an account: anyone holding the token can act as
  -- its owner, so a leaked backup must not contain one. This token grants one
  -- thing — reading back a form the holder filled in themselves — and the
  -- panel needs to be able to read it out to someone who has lost their link,
  -- over the phone, which is the actual support call. Hashing it would mean
  -- the only copy lived in one browser's history.
  token           text not null unique,

  -- Whether they are offering real estate or a vehicle, so the triage queue
  -- and the editor it hands off to start on the right form.
  kind            asset_kind not null default 'property',

  full_name       text not null,
  phone           text not null,
  email           text not null default '',

  district        text not null default '',
  municipality    text not null default '',
  address         text not null default '',

  -- One line naming the thing, and as much prose as they care to write.
  headline        text not null,
  details         text not null default '',
  expected_price  numeric,

  -- Which institution it is addressed to, and null for "whoever will take it".
  --
  -- Null is not an orphan: the inbox shows unaddressed requests to every
  -- institution, and the first officer to move one out of 'new' stamps their
  -- own institution on it. That makes reviewing a lead the act of claiming
  -- it, so two institutions cannot both quietly work the same one.
  organization_id uuid references organizations (id) on delete set null,

  status          sale_request_status not null default 'new',
  staff_note      text not null default '',

  -- The listing it became, once an officer has created one. Set null rather
  -- than cascading: deleting a listing should not erase the record of who
  -- asked for it.
  property_id     uuid references properties (id) on delete set null,

  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now()
);

-- The inbox reads newest-first within a status, and the public status page
-- looks a row up by token alone (the unique constraint above indexes that).
create index if not exists sale_requests_status_idx on sale_requests (status, created_at desc);
create index if not exists sale_requests_org_idx    on sale_requests (organization_id, created_at desc);

-- The flood cap counts recent arrivals, and counts them by phone number for a
-- repeat submitter. Both are range scans over this.
create index if not exists sale_requests_created_idx on sale_requests (created_at desc);
create index if not exists sale_requests_phone_idx   on sale_requests (phone, created_at desc);

do $$ begin
  create trigger sale_requests_updated_at before update on sale_requests
    for each row execute function set_updated_at();
exception when duplicate_object then null; end $$;

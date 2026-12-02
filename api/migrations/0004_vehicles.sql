-- Vehicles.
--
-- A bank recovers vehicles as well as land, and sells them the same way: a
-- numbered notice, an appraised value, a minimum bid, a sealed-bid deadline
-- and an opening. Every one of those lives in `auctions` already and reads
-- identically for a tractor, so nothing in that table changes here.
--
-- What differs is the thing being sold, and the choice was between a second
-- asset table beside `properties` or one table that carries both.
--
-- One table, for a reason visible in public.go: every public query joins
-- `properties p`, the public address is /auctions/{slug}, and the sitemap is
-- keyed on that slug. A parallel table would mean a union in Listing,
-- HomeSummary, AuctionsIndex, cardJSON and Sitemap, a second slug namespace
-- competing for the same URL space, and twins of property_images and
-- property_view_stats. That is five rewrites of the page definitions this
-- repository keeps deliberately single, to avoid one left join.
--
-- The particulars go in their own table rather than as more nullable columns
-- on `properties`, which is the other half of the choice. A vehicle must have
-- a make; `properties` could never say so, because a plot of land must not.
-- Twelve more nullable columns would also take the row to thirty-odd fields
-- of which any one listing uses half, and a schema that wide stops describing
-- what it holds.
--
-- `properties` therefore now holds assets that are not property. The name
-- stays: it is in every query, every handler, the panel and the API's URLs,
-- and renaming it is whole-repository churn for no change in behaviour. If it
-- is ever renamed it should be its own commit and nothing else's.

-- The coarse question, answered in one indexed comparison.
--
-- Derivable from `type` — eight values mean vehicle, four mean property — but
-- a set test is not something the register's filter, the fact table or a
-- template should each re-implement, and getting it wrong in one of them
-- shows a bidder bedrooms for a bus.
create type asset_kind as enum ('property', 'vehicle');

alter table properties add column if not exists kind asset_kind not null default 'property';

-- Every existing row is real estate, which is the column default, so there is
-- no backfill. Rows arriving as vehicles set it explicitly in SaveProperty.
create index if not exists properties_kind_idx on properties (kind);

-- Three small vocabularies rather than free text, so the fact table can print
-- "Diesel" in English and "डिजल" in Nepali from the same stored row. Free text
-- here would be whatever each officer typed, in whichever script, and the
-- notice would read like a dozen different people wrote it — which it would.
create type vehicle_fuel as enum ('petrol', 'diesel', 'electric', 'hybrid', 'lpg', 'cng');
create type vehicle_transmission as enum ('manual', 'automatic');

-- Whether it runs, which is the first thing anyone asks about a recovered
-- vehicle and the last thing a photograph answers.
create type vehicle_condition as enum ('running', 'needs_repair', 'not_running');

create table if not exists vehicle_details (
  property_id       uuid primary key references properties (id) on delete cascade,

  -- Required, and genuinely so: a notice that does not say what the vehicle
  -- is cannot be bid on. This is the constraint a widened properties table
  -- could not have expressed.
  make              text not null,
  model             text not null default '',
  manufacture_year  smallint,

  -- The number plate, the chassis and the engine. A Nepali notice carries all
  -- three because they are what the transfer paperwork is checked against,
  -- and a bidder compares them to the vehicle in the yard before bidding.
  registration_no   text not null default '',
  chassis_no        text not null default '',
  engine_no         text not null default '',

  engine_cc         integer,
  odometer_km       integer,
  seats             smallint,
  fuel              vehicle_fuel,
  transmission      vehicle_transmission,
  colour            text not null default '',
  condition         vehicle_condition,

  -- Road tax and insurance follow the vehicle to its new owner in Nepal, so
  -- an unpaid year is part of the price. A notice that omits these is asking
  -- a bidder to discover the liability afterwards.
  insurance_until   date,
  tax_cleared_until date,

  -- Where it can be seen. Land has an address and a map pin; a vehicle sits
  -- in whichever yard the institution parked it in, which is rarely the
  -- address of anything else on the notice.
  inspection_at     text not null default '',

  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now()
);

do $$ begin
  create trigger vehicle_details_updated_at before update on vehicle_details
    for each row execute function set_updated_at();
exception when duplicate_object then null; end $$;

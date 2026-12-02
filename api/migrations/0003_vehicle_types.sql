-- The asset types a vehicle can be, and nothing else.
--
-- This file holds one kind of statement and must keep holding only that kind,
-- for a reason that is not obvious and fails at boot rather than in review.
--
-- Migrate() runs each file inside a single transaction (see migrate.go), and
-- Postgres refuses to *use* an enum value in the same transaction that added
-- it:
--
--   ERROR:  unsafe use of new value "car" of enum type property_type
--   HINT:   New enum values must be committed before they can be used.
--
-- So nothing below may reference these names: no backfill, no check
-- constraint, no partial index, no default. There is nothing to backfill
-- today — every existing row is real estate and keeps the type it has — and
-- the tables that do use these values are in 0004, which is a later
-- transaction and therefore free to.
--
-- A type created from scratch has no such restriction, which is why 0004 can
-- create its own enums and use them in the same breath. The restriction is
-- specific to adding to a type that already existed.
--
-- Why extend property_type at all rather than give vehicles a column of their
-- own: `type` already means "what kind of thing is this" to the register's
-- filter, the card's eyebrow, the no-photograph monogram and both
-- dictionaries. One column carrying both vocabularies keeps all four working
-- untouched. The coarser question — property or vehicle — is answered by
-- properties.kind in 0004, because "show me every vehicle" should be one
-- indexed comparison and not a list of eight.
alter type property_type add value if not exists 'car';
alter type property_type add value if not exists 'suv';
alter type property_type add value if not exists 'van';
alter type property_type add value if not exists 'motorcycle';
alter type property_type add value if not exists 'truck';
alter type property_type add value if not exists 'bus';
alter type property_type add value if not exists 'tractor';
alter type property_type add value if not exists 'machinery';

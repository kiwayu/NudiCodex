# 3. Database schema: names, accepted taxa and what the schema refuses

Date: 2026-12-03. Status: accepted.

## Context

ADR 0001 made the AphiaID the key. This records how the first schema
(`internal/db/migrations/0001_init.sql`) uses it, and which rules live in the
database instead of in application code.

## Decisions

**A name and a taxon share one table.** WoRMS gives every name its own
AphiaID and points each at the accepted one. `taxon` mirrors that: one row per
name, `accepted_aphia_id` pointing at itself for an accepted name and at
another row for a synonym. Searching by an old name and resolving it is then
one indexed join, and a WoRMS revision is an update to rows, not a restructure.

**A species entry cannot sit on a synonym.** `species` carries a generated
column equal to its own `aphia_id` and a composite foreign key to
`taxon (aphia_id, accepted_aphia_id)`. That pair exists only where a name is
its own accepted name. The key is deferred, so the ingest can demote a name and
move its entry in one transaction, and cannot commit having done only half.

**An image cannot be stored without a licence and a credit.** `licence_id` is
a required foreign key to a table of known licences and `credit` must be
non-empty. The requirement that CI fail on an unlicensed image is met by the
seed failing, not by a separate checker that could drift from the data.

**Slugs survive renames.** `species.slug` keeps the slug from the curated
list. Seven entries now resolve to a different accepted name than their slug
suggests; collections saved in browsers under the old slugs still resolve.

**Provenance is per row where a row has one source.** Every column of a
`species` row comes from the curated list, so it has one `source_id`,
`source_ref` and `recorded_on`. `taxon` rows are WoRMS by definition: the
AphiaID is the source id and `fetched_on` the date. Values that will come from
other sources (depth and range from occurrence records) get their own tables
with their own provenance when those sources arrive, instead of a generic
per-field provenance table built before there is a second source to justify it.

**Migrations are plain SQL run by goose, embedded in the binary.** The
runner is a library call, so the API can migrate on start and tests migrate a
fresh database each run.

## What was tried

- The generated-column foreign key was run on Postgres 18.6: inserting an entry
  on a synonym fails with `species_aphia_id_accepted_aphia_id_fkey`.
- The seed was run twice against an empty database. Row counts and content
  hashes of all five seeded tables were identical after the second run.
- Loading the real data found a value the first draft rejected: one species
  has a minimum depth of 0.5 m, so depth is `numeric(6, 1)`, not `integer`.

Result of the seed: 149 species, 156 names (7 synonyms), 257 species-region
links, 149 images. `Doriprismatica rufomarginata` is left out because WoRMS
does not resolve it; the taxonomy ingest slice has to settle that name.

## Not decided here

sqlc against hand-written pgx. The seed is a handful of upserts and tells
nothing about either. The comparison moves to the read API, where the queries
that matter exist.

## Reverse this if

Occurrence-derived values end up overriding curated ones column by column. At
that point per-row provenance on `species` stops being true and the entry
should split into sourced facts.

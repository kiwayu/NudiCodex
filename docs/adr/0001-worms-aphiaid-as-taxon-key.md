# 1. WoRMS is the taxonomic authority and AphiaID is the taxon key

Date: 2026-12-03. Status: accepted.

## Context

Species are identified by a slug built from the scientific name, and user data
references that slug. Sea slug names change often. An audit of the 150 curated
species against WoRMS found seven whose name is no longer the accepted one and
twelve whose family has changed (`docs/audit/worms-reconciliation.md`). A key
that changes when a taxonomist publishes a revision cannot anchor user data.

## Options

1. Keep the name-derived slug as the key and rename by hand.
2. Use the GBIF backbone key.
3. Use the WoRMS AphiaID.

## What was tried

`cmd/wormsaudit` resolved all 150 curated names through the WoRMS
`AphiaRecordsByMatchNames` endpoint. 148 matched exactly, one matched as a
near-miss spelling, one did not resolve. Every unaccepted name came back with
the AphiaID of its accepted replacement, which is the lookup option 1 lacks.
GBIF takes its marine mollusc taxonomy from WoRMS, so option 2 is a later copy
of the same data under a different key.

The endpoint refused connections on roughly half of the manual requests made
while building the tool (five of nine). The client retries with backoff.

## Decision

- AphiaID identifies a taxon. Slugs remain as URL names and may change; they
  are not keys.
- A name and a taxon are different things. The schema will store every name
  with its own AphiaID and a pointer to the accepted one.
- Raw WoRMS answers are committed in `data/worms/matches.json` with the date
  fetched. Reports and seeds are built from that file, so they are reproducible
  offline, a rerun only fetches names not yet seen, and a taxonomy change shows
  up as a reviewable diff.
- CI regenerates the report from the committed cache and fails on any
  difference.

## Consequences

- The project depends on a service that is unreliable to reach. The cache makes
  that a problem for refreshes only, never for builds or tests.
- AphiaRecords omit ranks WoRMS does not assign: six curated species have no
  order. The full hierarchy needs the classification endpoint, which the ingest
  pipeline will add.
- Species not yet in WoRMS (undescribed, or the one unmatched name) cannot be
  keyed. They stay out of the database until they resolve.

## Reverse this if

WoRMS stops offering a free API, or the project takes on non-marine taxa.

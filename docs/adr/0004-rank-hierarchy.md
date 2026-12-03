# 4. Rank hierarchy: every rank is a taxon row with a parent pointer

Date: 2026-12-03. Status: accepted.

## Context

The curated list carried order, family and genus as three strings per species,
typed by hand. The WoRMS audit found 12 families that differ from WoRMS and 6
species for which WoRMS assigns no order at all. The API has to serve the
classification, and it should serve what WoRMS says, at whatever ranks WoRMS
uses.

WoRMS returns a species' classification as a chain of 16 ranks, from
superdomain to species. Each rank has its own AphiaID.

## Options

1. **Columns on `species`** (`family`, `order`). One join fewer, but it fixes
   the set of ranks in the schema, and a family that WoRMS moves has to be
   rewritten on every species under it.
2. **Parent pointer.** Each rank is a row in `taxon`; `parent_aphia_id` points
   one rank up. The column has been in the schema since migration 0001. A
   lineage is a recursive query.
3. **`ltree` path or closure table.** Fast subtree queries ("everything in
   Chromodorididae") at the cost of a second structure to keep in step with
   the pointers.

## Decision

Option 2. It is the shape WoRMS itself has, so a revision upstream is an
update to one row. Options 1 and 3 were not built: the measurement below
leaves nothing for them to win at this size.

Only accepted species get a lineage. A synonym row keeps a null parent; its
classification is that of the name it points at.

Rows for the higher ranks have an empty authority. The classification
endpoint returns id, rank and name only, and nothing reads the authority of a
family yet.

## Measurement

Seeded from the committed caches into Postgres 18.6: 150 species, 305 taxon
rows (157 species names, 72 genera, 34 families, 4 orders, 38 rows at other
ranks). Eight rows have no parent: the 7 synonyms and the root.

Walking one species to the root with a recursive CTE returns 16 rows in
0.9 ms (`EXPLAIN ANALYZE`, execution time, warm cache, local machine). The
planner hash-joins against a sequential scan of `taxon` at each step, which
is the right plan for 305 rows. The primary key is there for when it is not.

`go test ./internal/seed` asserts that all 150 species reach class Gastropoda
by parent pointers, on a database migrated and seeded from scratch.

## Also settled here

`Doriprismatica rufomarginata`, the one curated name WoRMS did not resolve,
is `Glossodoris rufomarginata` (Bergh, 1890), AphiaID 559960, accepted. The
curated entry was wrong, not WoRMS; the image it cites is even filed under
the correct name. The entry is corrected and keeps its slug. All 150 curated
species now load.

## Reverse this if

Subtree listings ("all species in a family", with counts per family on one
page) show up in the API's slow queries. Then add a materialised path beside
the pointers, measured against the recursive query on the same data.

# 6. Data access: hand-written pgx, not sqlc

Date: 2026-12-03. Status: accepted.

## Context

The read API has six queries (`internal/store`). Two are recursive, the list
query aggregates over a recursive CTE, and the species detail sends four
queries in one batch. The question was whether to generate the Go side of
these with sqlc or keep writing it by hand on pgx.

Decided before measuring: adopt sqlc if it expresses all six queries with
correct types and no extra round trips, and costs no speed beyond the
run-to-run spread. The SQL is the same on both sides, so query plans cannot
differ; the comparison is about the Go around them.

## What was tried

`experiments/sqlc-vs-pgx` holds the same queries annotated for sqlc 1.31.1,
the generated code, and a benchmark of both against one seeded Postgres 18.6
(150 species, loopback, AMD Ryzen 5 5500).

**Types.** sqlc inferred `interface{}` for three result columns: the two
`max(...) filter (where ...)` aggregates (family, order) and the
`array(select ...)` of regions. With a `::text` cast added it inferred
`string`, not a nullable type. Six species have no order in WoRMS, and the
generated code then failed at run time on real data:

    can't scan into dest[7] (col: order): cannot scan NULL into *string

The workaround is `coalesce(..., '')` in SQL and turning the empty string
back into "absent" in Go. sqlc's overrides apply to table columns, not to
computed ones.

**Round trips.** sqlc's batch support runs one query over many arguments. It
cannot send four different queries together, so a species detail is four
round trips instead of one.

**Speed**, six runs each, median and range:

| Benchmark | pgx by hand | sqlc |
|---|---|---|
| List, 50 species | 2.29 ms (2.15 to 2.43) | 2.43 ms (2.18 to 3.32) |
| Species detail | 0.62 ms (0.61 to 0.75) | 0.89 ms (0.82 to 2.04) |

The list numbers overlap: no difference. `EXPLAIN ANALYZE` puts the query's
own execution at about 3 ms with instrumentation on, so the time is
Postgres's and the Go layer cannot move it. The detail is slower through sqlc
on every run; the three extra round trips are the cause, and on loopback they
are as cheap as they will ever be.

The hand-written list allocates more per call (1,434 against 917) because it
scans nullable columns through pointers. It does not show in the timings.

**Size.** By hand: 286 lines in one file, of which roughly 90 are Go that runs
queries and scans rows. sqlc: 76 lines of SQL written, 444 lines generated,
and the generated row types are flat, so a mapping layer to the API's nested
shapes (image with licence, ranges) would still be written by hand. That
layer was not built.

## Decision

Keep hand-written pgx. sqlc got a column's nullability wrong in a way that
only real data exposed, cannot batch the detail, and does not remove the
hand-written mapping. What it offers in return, checking SQL against the
schema at build time, the integration tests already do against a real
Postgres on every pull request.

## Found along the way

In the list query's plan, the per-row subquery for regions scans
`species_region` sequentially 51 times, about 1.4 ms of the 3 ms. With 257
rows the planner is right to ignore the index. It is the first thing to look
at when the table grows.

## Reverse this if

The accounts and sightings slices add many flat single-table queries, where
sqlc's inference is reliable and its batching limits do not bite. Generated
code for those and hand-written code for the catalogue can coexist.

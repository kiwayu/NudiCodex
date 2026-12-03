# Roadmap

Each slice is one pull request that is deployable on its own, has tests and
leaves CI green. Order is riskiest unknown first: data correctness, then the
schema that everything hangs from, then serving it, then scaling questions that
need a running system to measure.

| # | Slice | Proof it is done |
|---|---|---|
| 1 | **WoRMS audit.** Export the curated list, reconcile it with WoRMS, commit the tool, cache and report. | Report regenerates byte-identical in CI. |
| 2 | **Schema and migrations.** Postgres schema for taxa, names and synonyms, rank hierarchy, images with a required licence, per-field provenance. Seed from the curated list and the WoRMS cache. Commit the Supabase schema that is missing today. Prototype sqlc against hand-written pgx. | Migrations apply to an empty Postgres in CI; seed is idempotent; ADR with query plans. |
| 3 | **Read API.** Go service, OpenAPI first: species list, species detail, health and readiness, structured logs, graceful shutdown. Container image. | Contract tests against the spec; integration tests against real Postgres. |
| 4 | **Frontend reads from the API** through a client generated from the spec. `species.ts` is deleted. Playwright end-to-end, Lighthouse and axe budgets in CI. | Budgets hold against the baseline in `docs/audit/current-state.md`. |
| 5 | **Taxonomy ingest.** WoRMS classification and synonyms for every taxon; the 45 audit findings are resolved by the pipeline, not by hand edits. Scheduled rerun. | Reconciliation report shows zero findings or lists each exception with a reason. |
| 6 | **Search.** tsvector against pg_trgm against both, on accepted names, synonyms, common names and misspellings. | ADR with recall and `EXPLAIN ANALYZE` per option. |
| 7 | **Photos and occurrences.** iNaturalist research-grade photos with licence and attribution; GBIF and OBIS occurrences; ranges and depth derived from records. | CI fails on any image without a licence. |
| 8 | **Hosting.** Two platforms compared on cold start, deploy time and idle cost. Infrastructure as code, OIDC from CI, preview environment per pull request, canary with automatic rollback. | Public URL with an external uptime check. |
| 9 | **Accounts through the API.** Verify Supabase tokens in Go against moving auth; collection endpoints; existing accounts and collections migrated and re-keyed to AphiaID. | Row counts and checksums match before and after. |
| 10 | **Caching.** HTTP caching and CDN against in-process against Redis. | k6 p50, p95, p99 and hit rate per option. |
| 11 | **Load balancing.** One instance against several; kill one mid-test. | k6 throughput, tail latency and error count through the kill. |
| 12 | **Operations.** Metrics, traces, SLOs, dashboard, alerts, runbook, rate limiting. | An alert fires in a staged failure. |
| 13 | **Product.** Range maps, sighting logging, species detail, filtering. | Before and after screenshots per pull request. |

Slices 8 and 9 wait on decisions that are not technical: the cloud budget and
account, and access to the existing Supabase project.

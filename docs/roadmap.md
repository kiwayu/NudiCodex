# Roadmap

Each slice is one pull request that is deployable on its own, has tests and
leaves CI green. Order is riskiest unknown first: data correctness, then the
schema that everything hangs from, then serving it, then scaling questions that
need a running system to measure.

| # | Slice | Proof it is done |
|---|---|---|
| 1 | **WoRMS audit.** Export the curated list, reconcile it with WoRMS, commit the tool, cache and report. | Report regenerates byte-identical in CI. |
| 2 | **Schema and seed.** Postgres schema for names and accepted taxa, species entries, regions, and images with a required licence and credit. Seed from the curated list and the WoRMS cache. | Migrations apply to an empty Postgres in CI; a second seed run changes nothing; the schema rejects an unlicensed image and an entry on a synonym. |
| 3 | **Read API.** Go service, OpenAPI first: species list, species detail, health and readiness, structured logs, graceful shutdown (done, ADR 0005). sqlc against hand-written pgx measured on these queries: pgx kept (ADR 0006). Container image built and run in CI. | Contract tests against the spec; integration tests against real Postgres; ADR with query plans and code size. |
| 4 | **Frontend reads from the API** through types generated from the spec; `species.ts` is deleted (done). Still to come: Playwright end-to-end, Lighthouse and axe budgets in CI. | Budgets hold against the baseline in `docs/audit/current-state.md`. |
| 5 | **Taxonomy ingest.** Runs before slice 3 so the API can serve family and order. Done: the WoRMS classification of every species is in `taxon` as parent pointers (ADR 0004), and the one unresolved name is corrected. The API serves authority and classification from `taxon`, which is where the remaining audit findings stop mattering. Left for slice 7, with the other scheduled sources: the scheduled rerun. | All 150 species reach class Gastropoda by parent pointers, asserted in CI. |
| 6 | **Search.** tsvector against pg_trgm against both, on accepted names, synonyms, common names and misspellings. | ADR with recall and `EXPLAIN ANALYZE` per option. |
| 7 | **Photos and occurrences.** iNaturalist research-grade photos with licence and attribution; GBIF and OBIS occurrences; ranges and depth derived from records. | CI fails on any image without a licence. |
| 8 | **Local production stack.** Compose file with the API, Postgres and a reverse proxy, so every later measurement runs on the same topology that will ship. Hosting candidates compared on free tiers only: cold start, deploy time, idle cost. Infrastructure as code written and planned, not applied. | `docker compose up` serves the app; `terraform plan` is clean. |
| 9 | **Accounts.** OAuth sign-in (OpenID Connect) handled by the Go API, server-side sessions, collection endpoints keyed by AphiaID, import of a browser-held collection on first sign-in. | Integration tests against a fake identity provider; a collection survives sign-in from a second browser. |
| 10 | **Caching.** HTTP caching and CDN against in-process against Redis. | k6 p50, p95, p99 and hit rate per option. |
| 11 | **Load balancing.** One instance against several; kill one mid-test. | k6 throughput, tail latency and error count through the kill. |
| 12 | **Operations.** Metrics, traces, SLOs, dashboard, alerts, runbook, rate limiting. | An alert fires in a staged failure. |
| 13 | **Public features.** Public profiles, shared sightings with location and date, leaderboards, moderation basics. | End-to-end tests for each flow. |
| 14 | **Interface.** Range maps, sighting logging, species detail, filtering. Keep the Pokédex identity; replace the generic dark-gradient styling with a designed system. | Before and after screenshots per pull request. |
| 15 | **Launch.** Apply the infrastructure, OIDC from CI, preview environment per pull request, canary with automatic rollback, uptime check. | Public URL with an external uptime check. |

Nothing is deployed to paid infrastructure before slice 15. Until then every
measurement runs on the local stack from slice 8, and each result says so.

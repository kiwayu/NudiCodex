# 5. Read API: the spec is the contract, held by tests

Date: 2026-12-03. Status: accepted.

## Context

The frontend will stop bundling the species list and read it from a Go
service. The TypeScript client is to be generated from an OpenAPI document,
so that document has to be true: a spec the server has drifted from generates
a client that is wrong with full type safety.

## Decisions

**The spec is written by hand, first, in `api/openapi.yaml`.** It is the
source for the generated TypeScript client (next slice) and the reference for
the Go handlers.

**Go handlers are hand-written; contract tests bind them to the spec.** The
alternative was generating the server interface and types with oapi-codegen.
For five operations the generated layer is larger than the handlers, and it
only fixes the Go types: it does not check what the handler writes at run
time. `TestResponsesMatchTheSpec` checks that instead. It sends real requests
through the handler to a seeded Postgres and validates each response against
the spec with kin-openapi. Every object schema sets
`additionalProperties: false`, so an undocumented field fails. The test also
fails if any status the spec documents is never exercised, and if the handler
and the spec disagree on whether a request is valid.

The test was checked by breaking it on purpose: renaming one JSON field in
the Go type fails the `regions` case.

**Standard library router.** `net/http` matches method and path patterns
since Go 1.22. No framework is needed for five routes.

**Keyset pagination on the dex number.** `GET /v1/species?after=N&limit=M`
returns `next` while more rows exist. An offset would scan and discard the
skipped rows and shift under concurrent inserts; the dex number is unique,
indexed and already the display order. The default page is 50, the maximum
200.

**Errors are RFC 9457 problem documents.** One shape for every failure, with
`X-Request-Id` on every response and the same id in the log line. A 500 never
carries the underlying error.

**Liveness and readiness are separate.** `/healthz` answers whenever the
process runs. `/readyz` pings the database. The pool connects lazily, so the
process starts without a database and reports 503 on `/readyz` rather than
exiting; an orchestrator can then hold traffic without a restart loop. Checked
by starting the binary against a closed port.

**Shutdown drains.** On SIGINT or SIGTERM the server stops accepting
connections and gives requests in flight 15 seconds.
`TestServeLetsARequestInFlightFinishOnShutdown` holds a request open across
the shutdown and asserts it completes.

**Taxonomy in responses is WoRMS's, not the curated list's.** Name,
authority, family, order and the full classification come from `taxon`. The
species the curated list calls *Okenia rosacea* is served as *Ceratodoris
rosacea* under its old slug, with the old name in `synonyms`.

## Measurement

Built binary, Postgres 18.6 on the same machine, 150 species, three warm
requests each over loopback with curl: the default list page took 3.9 to
5.8 ms and a species detail 2.4 to 3.7 ms, end to end. The full catalogue at
`limit=200` is 86 KiB of JSON uncompressed. These are single requests on a
developer machine; load behaviour is measured in the caching slice.

## Not decided here

- sqlc against hand-written pgx. The queries now exist in `internal/store`;
  the comparison is the next pull request.
- Compression, caching headers, rate limiting, metrics and traces. Each has
  its own slice and its own measurement.
- CORS. The frontend will reach the API through the same origin.

## Reverse this if

The operation count grows to where hand-written request parsing repeats
itself across handlers. Then generate the server layer and keep the contract
test.

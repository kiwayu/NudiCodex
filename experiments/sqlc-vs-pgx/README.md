# sqlc against hand-written pgx

A throwaway comparison, kept as the evidence for
[ADR 0006](../../docs/adr/0006-data-access.md). Nothing here is used by the
application and CI does not build it.

- `queries.sql`, `sqlc.yaml`: the queries of `internal/store`, annotated for sqlc.
- `gen/`: what `sqlc generate` (v1.31.1) produced from them.
- `bench_test.go`: both implementations against the same seeded database.
- `bench.txt`: raw benchmark output, six runs each.
- `explain-list-species.txt`: `EXPLAIN (ANALYZE, BUFFERS)` of the list query.

To rerun, against a database that `nudictl migrate` and `nudictl seed` have filled:

```bash
cd experiments/sqlc-vs-pgx
go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.31.1 generate
EXPERIMENT_DATABASE_URL=postgres://... go test -bench . -benchmem -count 6 .
```

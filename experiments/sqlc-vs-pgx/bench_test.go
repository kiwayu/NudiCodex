// Throwaway comparison of the hand-written store against sqlc-generated code
// for the same queries. Results and the decision are in
// docs/adr/0006-data-access.md.
//
//	EXPERIMENT_DATABASE_URL=postgres://... go test -bench . -benchmem -count 6
package experiment

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kiwayu/nudicodex/experiments/sqlc-vs-pgx/gen"
	"github.com/kiwayu/nudicodex/internal/store"
)

func pool(tb testing.TB) *pgxpool.Pool {
	tb.Helper()
	url := os.Getenv("EXPERIMENT_DATABASE_URL")
	if url == "" {
		tb.Skip("set EXPERIMENT_DATABASE_URL to a seeded database")
	}
	p, err := pgxpool.New(context.Background(), url)
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(p.Close)
	return p
}

// Both sides must return the whole catalogue, or the benchmark compares
// different work.
func TestBothReturnEverySpecies(t *testing.T) {
	p := pool(t)
	ctx := context.Background()

	page, err := store.New(p).ListSpecies(ctx, store.ListParams{Limit: 200})
	if err != nil {
		t.Fatalf("pgx: %v", err)
	}
	rows, err := gen.New(p).ListSpecies(ctx, gen.ListSpeciesParams{PageSize: 200})
	if err != nil {
		t.Fatalf("sqlc: %v", err)
	}
	if len(page.Items) != 150 || len(rows) != 150 {
		t.Errorf("pgx returned %d species, sqlc %d, want 150 from each", len(page.Items), len(rows))
	}
}

func BenchmarkListPgx(b *testing.B) {
	st := store.New(pool(b))
	ctx := context.Background()
	for b.Loop() {
		if _, err := st.ListSpecies(ctx, store.ListParams{Limit: 50}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkListSqlc(b *testing.B) {
	q := gen.New(pool(b))
	ctx := context.Background()
	for b.Loop() {
		if _, err := q.ListSpecies(ctx, gen.ListSpeciesParams{PageSize: 50}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkDetailPgx(b *testing.B) {
	st := store.New(pool(b))
	ctx := context.Background()
	for b.Loop() {
		if _, err := st.GetSpecies(ctx, "chromodoris-annae"); err != nil {
			b.Fatal(err)
		}
	}
}

// sqlc has no way to send different queries in one batch, so the detail is
// four round trips.
func BenchmarkDetailSqlc(b *testing.B) {
	q := gen.New(pool(b))
	ctx := context.Background()
	const slug = "chromodoris-annae"
	for b.Loop() {
		if _, err := q.SpeciesBySlug(ctx, slug); err != nil {
			b.Fatal(err)
		}
		if _, err := q.LineageBySlug(ctx, slug); err != nil {
			b.Fatal(err)
		}
		if _, err := q.SynonymsBySlug(ctx, slug); err != nil {
			b.Fatal(err)
		}
		if _, err := q.ImagesBySlug(ctx, slug); err != nil {
			b.Fatal(err)
		}
	}
}

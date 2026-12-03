package seed_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kiwayu/nudicodex/internal/db"
	"github.com/kiwayu/nudicodex/internal/seed"
	"github.com/kiwayu/nudicodex/internal/worms"
)

// freshDatabase creates an empty, migrated database on the server named by
// NUDICODEX_TEST_DATABASE_URL and drops it when the test ends.
func freshDatabase(t *testing.T) *pgx.Conn {
	t.Helper()
	base := os.Getenv("NUDICODEX_TEST_DATABASE_URL")
	if base == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("NUDICODEX_TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("set NUDICODEX_TEST_DATABASE_URL to run database tests")
	}
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("nudicodex_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(ctx, "drop database "+name+" with (force)")
		admin.Close(ctx)
	})

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	if err := db.Migrate(ctx, u.String()); err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(ctx) })
	return conn
}

func load(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}

// committedPlan builds the plan from the data files in the repository.
func committedPlan(t *testing.T) ([]seed.Region, seed.Plan) {
	t.Helper()
	var curated []seed.Curated
	load(t, "../../data/legacy/species.json", &curated)
	var regions []seed.Region
	load(t, "../../data/legacy/regions.json", &regions)
	cache, err := worms.LoadCache("../../data/worms/matches.json")
	if err != nil {
		t.Fatal(err)
	}
	lineages, err := worms.LoadLineages("../../data/worms/classification.json")
	if err != nil {
		t.Fatal(err)
	}
	return regions, seed.Build(curated, cache, lineages)
}

var seededTables = []string{"region", "taxon", "species", "species_region", "image"}

// snapshot returns the row count and a content hash for each seeded table.
func snapshot(t *testing.T, conn *pgx.Conn) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range seededTables {
		var n int
		var hash string
		q := fmt.Sprintf(`select count(*), coalesce(md5(string_agg(r::text, '|' order by r::text)), '') from %s r`, table)
		if err := conn.QueryRow(context.Background(), q).Scan(&n, &hash); err != nil {
			t.Fatal(err)
		}
		out[table] = fmt.Sprintf("%d rows %s", n, hash)
	}
	return out
}

func TestSeedLoadsTheCommittedDataAndIsIdempotent(t *testing.T) {
	conn := freshDatabase(t)
	ctx := context.Background()
	regions, plan := committedPlan(t)

	if err := seed.Apply(ctx, conn, regions, plan); err != nil {
		t.Fatal(err)
	}
	first := snapshot(t, conn)
	if err := seed.Apply(ctx, conn, regions, plan); err != nil {
		t.Fatal(err)
	}
	if second := snapshot(t, conn); fmt.Sprint(first) != fmt.Sprint(second) {
		t.Errorf("second run changed the database:\n first %v\nsecond %v", first, second)
	}

	var species, images, synonyms int
	err := conn.QueryRow(ctx, `select
		(select count(*) from species),
		(select count(*) from image),
		(select count(*) from taxon where aphia_id <> accepted_aphia_id)`).Scan(&species, &images, &synonyms)
	if err != nil {
		t.Fatal(err)
	}
	if species != len(plan.Species) || images != species {
		t.Errorf("species = %d, images = %d, want %d of each", species, images, len(plan.Species))
	}
	if synonyms != 7 {
		t.Errorf("synonyms = %d, want the 7 the WoRMS audit found", synonyms)
	}

	if len(plan.Skipped) != 0 || species != 150 {
		t.Errorf("species = %d, skipped = %+v, want all 150 curated entries loaded", species, plan.Skipped)
	}

	// Every entry can be walked up the tree to its class, so family and order
	// are answerable from the database alone.
	var rooted int
	err = conn.QueryRow(ctx, `
		with recursive up as (
			select s.aphia_id as species, t.parent_aphia_id as parent from species s join taxon t using (aphia_id)
			union all
			select up.species, t.parent_aphia_id from up join taxon t on t.aphia_id = up.parent
		)
		select count(distinct up.species) from up join taxon t on t.aphia_id = up.parent
		where t.rank = 'Class' and t.scientific_name = 'Gastropoda'`).Scan(&rooted)
	if err != nil || rooted != species {
		t.Errorf("%d of %d species reach class Gastropoda (%v)", rooted, species, err)
	}

	// A renamed species keeps its old slug, so saved collections still resolve.
	var name string
	err = conn.QueryRow(ctx, `select t.scientific_name from species s join taxon t using (aphia_id)
		where s.slug = 'okenia-rosacea'`).Scan(&name)
	if err != nil || name != "Ceratodoris rosacea" {
		t.Errorf("okenia-rosacea resolves to %q (%v), want Ceratodoris rosacea", name, err)
	}
}

func TestSchemaRejectsWhatMustNotBeStored(t *testing.T) {
	conn := freshDatabase(t)
	ctx := context.Background()
	regions, plan := committedPlan(t)
	if err := seed.Apply(ctx, conn, regions, plan); err != nil {
		t.Fatal(err)
	}

	const newSpecies = `insert into species (aphia_id, slug, dex_number, common_name, description,
		id_characteristics, habitat, diet, distribution, fun_fact, size_min_mm, size_max_mm,
		depth_min_m, depth_max_m, temp_min_c, temp_max_c, source_id, source_ref, recorded_on)
		select aphia_id, 'new-entry', 9999, '', '', '{}', '', '', '', '', 1, 2, 0, 1, 0, 1, 'curated', 'test', current_date
		from taxon where %s limit 1`

	tests := []struct {
		name, sql, wantErr string
	}{
		{
			"image without a licence",
			`insert into image (aphia_id, position, url, credit, source_id)
			 select aphia_id, 1, 'https://example.org/a.jpg', 'A. Diver', 'curated' from species limit 1`,
			"licence_id",
		},
		{
			"image with an unknown licence",
			`insert into image (aphia_id, position, url, credit, licence_id, source_id)
			 select aphia_id, 1, 'https://example.org/a.jpg', 'A. Diver', 'all-rights-reserved', 'curated' from species limit 1`,
			"image_licence_id_fkey",
		},
		{
			"image without a credit",
			`insert into image (aphia_id, position, url, credit, licence_id, source_id)
			 select aphia_id, 1, 'https://example.org/a.jpg', '', 'cc-by-4.0', 'curated' from species limit 1`,
			"image_credit_check",
		},
		{
			"species entry on a synonym",
			fmt.Sprintf(newSpecies, "aphia_id <> accepted_aphia_id"),
			"species_aphia_id_accepted_aphia_id_fkey",
		},
		{
			"accepted taxon that points at another name",
			`insert into taxon (aphia_id, scientific_name, authority, rank, status, accepted_aphia_id, fetched_on)
			 select -1, 'A b', '', 'Species', 'accepted', aphia_id, current_date from taxon limit 1`,
			"taxon_check",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := conn.Exec(ctx, tt.sql)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want one naming %s", err, tt.wantErr)
			}
		})
	}
}

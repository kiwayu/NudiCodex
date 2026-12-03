package seed

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Apply writes the plan in one transaction. Every statement is an upsert, so
// a second run with the same plan changes nothing.
//
// shortcut: entries removed from the curated list are not deleted here;
// replace with a full reconcile when the ingest pipeline owns this table.
func Apply(ctx context.Context, conn *pgx.Conn, regions []Region, plan Plan) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after a successful commit

	batch := &pgx.Batch{}
	for _, r := range regions {
		batch.Queue(`
			insert into region (id, name, ocean, blurb, accent) values ($1, $2, $3, $4, $5)
			on conflict (id) do update set
				name = excluded.name, ocean = excluded.ocean, blurb = excluded.blurb, accent = excluded.accent`,
			r.ID, r.Name, r.Ocean, r.Blurb, r.Accent)
	}
	for _, t := range plan.Taxa {
		batch.Queue(`
			insert into taxon (aphia_id, scientific_name, authority, rank, status, accepted_aphia_id,
				parent_aphia_id, fetched_on)
			values ($1, $2, $3, $4, $5, $6, $7, $8)
			on conflict (aphia_id) do update set
				scientific_name = excluded.scientific_name, authority = excluded.authority, rank = excluded.rank,
				status = excluded.status, accepted_aphia_id = excluded.accepted_aphia_id,
				parent_aphia_id = excluded.parent_aphia_id, fetched_on = excluded.fetched_on`,
			t.AphiaID, t.ScientificName, t.Authority, t.Rank, t.Status, t.AcceptedAphiaID, t.ParentAphiaID, t.FetchedOn)
	}
	for _, s := range plan.Species {
		batch.Queue(`
			insert into species (aphia_id, slug, dex_number, common_name, description, id_characteristics,
				habitat, diet, distribution, fun_fact, size_min_mm, size_max_mm, depth_min_m, depth_max_m,
				temp_min_c, temp_max_c, source_id, source_ref, recorded_on)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, 'curated', $17, $18)
			on conflict (aphia_id) do update set
				slug = excluded.slug, dex_number = excluded.dex_number, common_name = excluded.common_name,
				description = excluded.description, id_characteristics = excluded.id_characteristics,
				habitat = excluded.habitat, diet = excluded.diet, distribution = excluded.distribution,
				fun_fact = excluded.fun_fact, size_min_mm = excluded.size_min_mm, size_max_mm = excluded.size_max_mm,
				depth_min_m = excluded.depth_min_m, depth_max_m = excluded.depth_max_m,
				temp_min_c = excluded.temp_min_c, temp_max_c = excluded.temp_max_c,
				source_id = excluded.source_id, source_ref = excluded.source_ref, recorded_on = excluded.recorded_on`,
			s.AphiaID, s.ID, s.DexNumber, s.CommonName, s.Description, s.IDCharacters,
			s.Habitat, s.Diet, s.Distribution, s.FunFact, s.Size.MinMm, s.Size.MaxMm, s.Depth.MinM, s.Depth.MaxM,
			s.WaterTemp.MinC, s.WaterTemp.MaxC, CuratedRef, CuratedDate)

		batch.Queue(`delete from species_region where aphia_id = $1 and region_id <> all($2)`, s.AphiaID, s.Regions)
		batch.Queue(`
			insert into species_region (aphia_id, region_id) select $1, unnest($2::text[])
			on conflict do nothing`, s.AphiaID, s.Regions)

		batch.Queue(`
			insert into image (aphia_id, position, url, credit, licence_id, source_id)
			values ($1, 0, $2, $3, $4, 'wikimedia-commons')
			on conflict (aphia_id, position) do update set
				url = excluded.url, credit = excluded.credit, licence_id = excluded.licence_id,
				source_id = excluded.source_id`,
			s.AphiaID, s.ImageURL, s.ImageCredit, s.LicenceID)
	}

	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	return tx.Commit(ctx)
}

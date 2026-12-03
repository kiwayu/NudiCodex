// Package store reads the species catalogue from Postgres.
package store

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound reports that no row matches.
var ErrNotFound = errors.New("not found")

// The JSON forms of these types are the response bodies described in
// api/openapi.yaml; the contract tests in internal/api hold the two together.

type Region struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Ocean  string `json:"ocean"`
	Blurb  string `json:"blurb"`
	Accent string `json:"accent"`
}

type Range struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

type Licence struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	URL  *string `json:"url,omitempty"`
}

type Image struct {
	URL     string  `json:"url"`
	Credit  string  `json:"credit"`
	Licence Licence `json:"licence"`
	Source  string  `json:"source"`
}

type TaxonRef struct {
	AphiaID        int    `json:"aphiaId"`
	Rank           string `json:"rank"`
	ScientificName string `json:"scientificName"`
}

type Synonym struct {
	AphiaID        int    `json:"aphiaId"`
	ScientificName string `json:"scientificName"`
	Authority      string `json:"authority"`
}

type SpeciesSummary struct {
	Slug           string   `json:"slug"`
	DexNumber      int      `json:"dexNumber"`
	AphiaID        int      `json:"aphiaId"`
	ScientificName string   `json:"scientificName"`
	Authority      string   `json:"authority"`
	CommonName     string   `json:"commonName"`
	Family         *string  `json:"family,omitempty"`
	Order          *string  `json:"order,omitempty"`
	Group          string   `json:"group"`
	Regions        []string `json:"regions"`
	Image          *Image   `json:"image,omitempty"`
	SizeMm         Range    `json:"sizeMm"`
	DepthM         Range    `json:"depthM"`
	WaterTempC     Range    `json:"waterTempC"`
}

// groupRanks are tried in turn to name a species' group: its order, or where
// WoRMS assigns none, the nearest rank above.
var groupRanks = [...]string{"Order", "Superorder", "Subterclass", "Subclass"}

type SpeciesPage struct {
	Items []SpeciesSummary `json:"items"`
	// Next is the cursor for the following page, nil on the last one.
	Next *int `json:"next,omitempty"`
}

type Provenance struct {
	EntrySource       string `json:"entrySource"`
	EntryReference    string `json:"entryReference"`
	EntryRecordedOn   string `json:"entryRecordedOn"`
	TaxonomySource    string `json:"taxonomySource"`
	TaxonomyFetchedOn string `json:"taxonomyFetchedOn"`
}

type SpeciesDetail struct {
	Slug              string     `json:"slug"`
	DexNumber         int        `json:"dexNumber"`
	AphiaID           int        `json:"aphiaId"`
	ScientificName    string     `json:"scientificName"`
	Authority         string     `json:"authority"`
	CommonName        string     `json:"commonName"`
	Group             string     `json:"group"`
	Regions           []string   `json:"regions"`
	SizeMm            Range      `json:"sizeMm"`
	DepthM            Range      `json:"depthM"`
	WaterTempC        Range      `json:"waterTempC"`
	Description       string     `json:"description"`
	IDCharacteristics []string   `json:"idCharacteristics"`
	Habitat           string     `json:"habitat"`
	Diet              string     `json:"diet"`
	Distribution      string     `json:"distribution"`
	FunFact           string     `json:"funFact"`
	Classification    []TaxonRef `json:"classification"`
	Synonyms          []Synonym  `json:"synonyms"`
	Images            []Image    `json:"images"`
	Provenance        Provenance `json:"provenance"`
}

// ListParams selects one page of species.
type ListParams struct {
	// Region restricts the page to one region; empty means all.
	Region string
	// After is the dex number the page starts after.
	After int
	Limit int
}

// Store runs the catalogue queries on a connection pool.
type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping reports whether the database answers.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *Store) ListRegions(ctx context.Context) ([]Region, error) {
	rows, err := s.pool.Query(ctx, `select id, name, ocean, blurb, accent from region order by id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Region])
}

// listSpecies reads one row more than the page holds, to learn whether
// another page follows. Family and order are found by walking each species
// on the page up its parent pointers.
const listSpecies = `
with recursive page as (
	select s.aphia_id, s.slug, s.dex_number, s.common_name,
		s.size_min_mm, s.size_max_mm, s.depth_min_m, s.depth_max_m, s.temp_min_c, s.temp_max_c,
		t.scientific_name, t.authority, t.parent_aphia_id
	from species s
	join taxon t using (aphia_id)
	where s.dex_number > $1
		and ($2 = '' or exists (
			select 1 from species_region sr where sr.aphia_id = s.aphia_id and sr.region_id = $2))
	order by s.dex_number
	limit $3 + 1
), up as (
	select aphia_id as species, parent_aphia_id as parent, null::text as rank, null::text as name from page
	union all
	select up.species, t.parent_aphia_id, t.rank, t.scientific_name
	from up join taxon t on t.aphia_id = up.parent
), ranks as (
	select species,
		max(name) filter (where rank = 'Family') as family,
		max(name) filter (where rank = 'Order') as "order",
		max(name) filter (where rank = 'Superorder') as superorder,
		max(name) filter (where rank = 'Subterclass') as subterclass,
		max(name) filter (where rank = 'Subclass') as subclass
	from up group by species
)
select p.slug, p.dex_number, p.aphia_id, p.scientific_name, p.authority, p.common_name,
	r.family, r."order", r.superorder, r.subterclass, r.subclass,
	array(select region_id from species_region sr where sr.aphia_id = p.aphia_id order by region_id),
	p.size_min_mm, p.size_max_mm, p.depth_min_m::float8, p.depth_max_m::float8, p.temp_min_c, p.temp_max_c,
	i.url, i.credit, i.source_id, l.id, l.name, l.url
from page p
join ranks r on r.species = p.aphia_id
left join image i on i.aphia_id = p.aphia_id and i.position = 0
left join licence l on l.id = i.licence_id
order by p.dex_number`

func (s *Store) ListSpecies(ctx context.Context, p ListParams) (SpeciesPage, error) {
	rows, err := s.pool.Query(ctx, listSpecies, p.After, p.Region, p.Limit)
	if err != nil {
		return SpeciesPage{}, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SpeciesSummary, error) {
		var sp SpeciesSummary
		var img struct{ url, credit, source, licenceID, licenceName, licenceURL *string }
		// The ranks above order, in the order of groupRanks.
		var above [len(groupRanks) - 1]*string
		err := row.Scan(&sp.Slug, &sp.DexNumber, &sp.AphiaID, &sp.ScientificName, &sp.Authority, &sp.CommonName,
			&sp.Family, &sp.Order, &above[0], &above[1], &above[2], &sp.Regions,
			&sp.SizeMm.Min, &sp.SizeMm.Max, &sp.DepthM.Min, &sp.DepthM.Max, &sp.WaterTempC.Min, &sp.WaterTempC.Max,
			&img.url, &img.credit, &img.source, &img.licenceID, &img.licenceName, &img.licenceURL)
		for _, name := range append([]*string{sp.Order}, above[:]...) {
			if name != nil {
				sp.Group = *name
				break
			}
		}
		if img.url != nil {
			sp.Image = &Image{
				URL: *img.url, Credit: *img.credit, Source: *img.source,
				Licence: Licence{ID: *img.licenceID, Name: *img.licenceName, URL: img.licenceURL},
			}
		}
		return sp, err
	})
	if err != nil {
		return SpeciesPage{}, err
	}
	page := SpeciesPage{Items: items}
	if len(items) > p.Limit {
		page.Items = items[:p.Limit]
		page.Next = &page.Items[p.Limit-1].DexNumber
	}
	return page, nil
}

const (
	speciesBySlug = `
select s.slug, s.dex_number, s.aphia_id, t.scientific_name, t.authority, s.common_name,
	array(select region_id from species_region sr where sr.aphia_id = s.aphia_id order by region_id),
	s.size_min_mm, s.size_max_mm, s.depth_min_m::float8, s.depth_max_m::float8, s.temp_min_c, s.temp_max_c,
	s.description, s.id_characteristics, s.habitat, s.diet, s.distribution, s.fun_fact,
	s.source_id, s.source_ref, s.recorded_on::text, t.fetched_on::text
from species s
join taxon t using (aphia_id)
where s.slug = $1`

	// lineageBySlug returns the species and every rank above it, root first.
	lineageBySlug = `
with recursive up as (
	select t.aphia_id, t.rank, t.scientific_name, t.parent_aphia_id, 0 as height
	from species s join taxon t using (aphia_id)
	where s.slug = $1
	union all
	select t.aphia_id, t.rank, t.scientific_name, t.parent_aphia_id, up.height + 1
	from up join taxon t on t.aphia_id = up.parent_aphia_id
)
select aphia_id, rank, scientific_name from up order by height desc`

	synonymsBySlug = `
select t.aphia_id, t.scientific_name, t.authority
from species s
join taxon t on t.accepted_aphia_id = s.aphia_id and t.aphia_id <> s.aphia_id
where s.slug = $1
order by t.scientific_name`

	imagesBySlug = `
select i.url, i.credit, l.id, l.name, l.url, i.source_id
from species s
join image i using (aphia_id)
join licence l on l.id = i.licence_id
where s.slug = $1
order by i.position`
)

// GetSpecies returns ErrNotFound when no species has the slug.
func (s *Store) GetSpecies(ctx context.Context, slug string) (SpeciesDetail, error) {
	// One round trip for the four queries.
	batch := &pgx.Batch{}
	for _, q := range []string{speciesBySlug, lineageBySlug, synonymsBySlug, imagesBySlug} {
		batch.Queue(q, slug)
	}
	results := s.pool.SendBatch(ctx, batch)
	defer results.Close()

	var d SpeciesDetail
	err := results.QueryRow().Scan(&d.Slug, &d.DexNumber, &d.AphiaID, &d.ScientificName, &d.Authority, &d.CommonName,
		&d.Regions,
		&d.SizeMm.Min, &d.SizeMm.Max, &d.DepthM.Min, &d.DepthM.Max, &d.WaterTempC.Min, &d.WaterTempC.Max,
		&d.Description, &d.IDCharacteristics, &d.Habitat, &d.Diet, &d.Distribution, &d.FunFact,
		&d.Provenance.EntrySource, &d.Provenance.EntryReference, &d.Provenance.EntryRecordedOn,
		&d.Provenance.TaxonomyFetchedOn)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, err
	}
	d.Provenance.TaxonomySource = "worms"

	rows, _ := results.Query()
	if d.Classification, err = pgx.CollectRows(rows, pgx.RowToStructByPos[TaxonRef]); err != nil {
		return d, err
	}
	for _, rank := range groupRanks {
		if i := slices.IndexFunc(d.Classification, func(t TaxonRef) bool { return t.Rank == rank }); i >= 0 {
			d.Group = d.Classification[i].ScientificName
			break
		}
	}
	rows, _ = results.Query()
	if d.Synonyms, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Synonym]); err != nil {
		return d, err
	}
	rows, _ = results.Query()
	d.Images, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Image, error) {
		var img Image
		err := row.Scan(&img.URL, &img.Credit, &img.Licence.ID, &img.Licence.Name, &img.Licence.URL, &img.Source)
		return img, err
	})
	return d, err
}

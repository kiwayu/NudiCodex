-- The queries of internal/store, unchanged except for sqlc's annotations.

-- name: ListRegions :many
select id, name, ocean, blurb, accent from region order by id;

-- name: ListSpecies :many
with recursive page as (
	select s.aphia_id, s.slug, s.dex_number, s.common_name,
		s.size_min_mm, s.size_max_mm, s.depth_min_m, s.depth_max_m,
		t.scientific_name, t.authority, t.parent_aphia_id
	from species s
	join taxon t using (aphia_id)
	where s.dex_number > sqlc.arg(after)
		and (sqlc.arg(region)::text = '' or exists (
			select 1 from species_region sr where sr.aphia_id = s.aphia_id and sr.region_id = sqlc.arg(region)))
	order by s.dex_number
	limit sqlc.arg(page_size)::int + 1
), up as (
	select aphia_id as species, parent_aphia_id as parent, null::text as rank, null::text as name from page
	union all
	select up.species, t.parent_aphia_id, t.rank, t.scientific_name
	from up join taxon t on t.aphia_id = up.parent
), ranks as (
	select species,
		coalesce(max(name) filter (where rank = 'Family'), '')::text as family,
		coalesce(max(name) filter (where rank = 'Order'), '')::text as "order"
	from up group by species
)
select p.slug, p.dex_number, p.aphia_id, p.scientific_name, p.authority, p.common_name,
	r.family, r."order",
	array(select region_id from species_region sr where sr.aphia_id = p.aphia_id order by region_id)::text[] as regions,
	p.size_min_mm, p.size_max_mm, p.depth_min_m::float8 as depth_min_m, p.depth_max_m::float8 as depth_max_m,
	i.url as image_url, i.credit as image_credit, i.source_id as image_source,
	l.id as licence_id, l.name as licence_name, l.url as licence_url
from page p
join ranks r on r.species = p.aphia_id
left join image i on i.aphia_id = p.aphia_id and i.position = 0
left join licence l on l.id = i.licence_id
order by p.dex_number;

-- name: SpeciesBySlug :one
select s.slug, s.dex_number, s.aphia_id, t.scientific_name, t.authority, s.common_name,
	array(select region_id from species_region sr where sr.aphia_id = s.aphia_id order by region_id)::text[] as regions,
	s.size_min_mm, s.size_max_mm, s.depth_min_m::float8 as depth_min_m, s.depth_max_m::float8 as depth_max_m,
	s.temp_min_c, s.temp_max_c,
	s.description, s.id_characteristics, s.habitat, s.diet, s.distribution, s.fun_fact,
	s.source_id, s.source_ref, s.recorded_on::text as recorded_on, t.fetched_on::text as fetched_on
from species s
join taxon t using (aphia_id)
where s.slug = $1;

-- name: LineageBySlug :many
with recursive up as (
	select t.aphia_id, t.rank, t.scientific_name, t.parent_aphia_id, 0 as height
	from species s join taxon t using (aphia_id)
	where s.slug = $1
	union all
	select t.aphia_id, t.rank, t.scientific_name, t.parent_aphia_id, up.height + 1
	from up join taxon t on t.aphia_id = up.parent_aphia_id
)
select aphia_id, rank, scientific_name from up order by height desc;

-- name: SynonymsBySlug :many
select t.aphia_id, t.scientific_name, t.authority
from species s
join taxon t on t.accepted_aphia_id = s.aphia_id and t.aphia_id <> s.aphia_id
where s.slug = $1
order by t.scientific_name;

-- name: ImagesBySlug :many
select i.url, i.credit, l.id as licence_id, l.name as licence_name, l.url as licence_url, i.source_id
from species s
join image i using (aphia_id)
join licence l on l.id = i.licence_id
where s.slug = $1
order by i.position;

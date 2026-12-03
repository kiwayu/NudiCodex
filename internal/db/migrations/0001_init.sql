-- +goose Up

-- Where a row's content came from.
create table source (
    id   text primary key,
    name text not null,
    url  text not null
);

insert into source (id, name, url) values
    ('worms', 'World Register of Marine Species', 'https://marinespecies.org'),
    ('curated', 'NudiCodex curated species list', 'https://github.com/kiwayu/NudiCodex'),
    ('wikimedia-commons', 'Wikimedia Commons', 'https://commons.wikimedia.org');

create table licence (
    id   text primary key,
    name text not null,
    -- null only for works with no licence deed, such as the public domain
    url  text
);

insert into licence (id, name, url) values
    ('cc-by-2.0', 'CC BY 2.0', 'https://creativecommons.org/licenses/by/2.0/'),
    ('cc-by-2.5', 'CC BY 2.5', 'https://creativecommons.org/licenses/by/2.5/'),
    ('cc-by-3.0', 'CC BY 3.0', 'https://creativecommons.org/licenses/by/3.0/'),
    ('cc-by-4.0', 'CC BY 4.0', 'https://creativecommons.org/licenses/by/4.0/'),
    ('cc-by-sa-2.0', 'CC BY-SA 2.0', 'https://creativecommons.org/licenses/by-sa/2.0/'),
    ('cc-by-sa-2.5', 'CC BY-SA 2.5', 'https://creativecommons.org/licenses/by-sa/2.5/'),
    ('cc-by-sa-3.0', 'CC BY-SA 3.0', 'https://creativecommons.org/licenses/by-sa/3.0/'),
    ('cc-by-sa-4.0', 'CC BY-SA 4.0', 'https://creativecommons.org/licenses/by-sa/4.0/'),
    ('public-domain', 'Public domain', null);

-- One row per name WoRMS knows, keyed by its AphiaID. A synonym is a row whose
-- accepted_aphia_id points at another row; an accepted name points at itself.
create table taxon (
    aphia_id          integer primary key,
    scientific_name   text not null check (scientific_name <> ''),
    authority         text not null,
    rank              text not null,
    status            text not null,
    accepted_aphia_id integer not null,
    parent_aphia_id   integer references taxon,
    fetched_on        date not null,
    -- Lets other tables reference "this AphiaID, and it is the accepted one".
    unique (aphia_id, accepted_aphia_id),
    -- Deferred so a batch can insert a synonym before its accepted name.
    foreign key (accepted_aphia_id) references taxon deferrable initially deferred,
    check (status <> 'accepted' or accepted_aphia_id = aphia_id)
);

create index taxon_accepted_idx on taxon (accepted_aphia_id);
create index taxon_parent_idx on taxon (parent_aphia_id);

create table region (
    id     text primary key,
    name   text not null,
    ocean  text not null,
    blurb  text not null,
    accent text not null check (accent ~ '^#[0-9a-f]{6}$')
);

-- The field-guide entry for a species. Every column of a row comes from the
-- same source, so provenance is recorded once per row.
create table species (
    aphia_id           integer primary key,
    -- Always equal to aphia_id. With the foreign key below it makes an entry
    -- on a synonym unrepresentable: the pair only exists in taxon when the
    -- name is its own accepted name.
    accepted_aphia_id  integer generated always as (aphia_id) stored,
    slug               text not null unique check (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    dex_number         integer not null unique check (dex_number > 0),
    common_name        text not null,
    description        text not null,
    id_characteristics text[] not null,
    habitat            text not null,
    diet               text not null,
    distribution       text not null,
    fun_fact           text not null,
    size_min_mm        integer not null,
    size_max_mm        integer not null,
    depth_min_m        numeric(6, 1) not null,
    depth_max_m        numeric(6, 1) not null,
    temp_min_c         integer not null,
    temp_max_c         integer not null,
    source_id          text not null references source,
    source_ref         text not null,
    recorded_on        date not null,
    -- Deferred so the ingest can re-point an entry in the same transaction
    -- that demotes its name to a synonym.
    foreign key (aphia_id, accepted_aphia_id)
        references taxon (aphia_id, accepted_aphia_id) deferrable initially deferred,
    check (size_min_mm > 0 and size_min_mm <= size_max_mm),
    check (depth_min_m >= 0 and depth_min_m <= depth_max_m),
    check (temp_min_c <= temp_max_c)
);

create table species_region (
    aphia_id  integer not null references species on delete cascade,
    region_id text not null references region,
    primary key (aphia_id, region_id)
);

create index species_region_region_idx on species_region (region_id);

-- An image cannot be stored without a licence and a credit.
create table image (
    id         bigint generated always as identity primary key,
    aphia_id   integer not null references species on delete cascade,
    position   integer not null default 0,
    url        text not null unique check (url ~ '^https://'),
    credit     text not null check (credit <> ''),
    licence_id text not null references licence,
    source_id  text not null references source,
    unique (aphia_id, position)
);

-- +goose Down
drop table image, species_region, species, region, taxon, licence, source;

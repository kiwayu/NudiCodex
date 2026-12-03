# NudiCodex

[![CI](https://github.com/kiwayu/NudiCodex/actions/workflows/ci.yml/badge.svg)](https://github.com/kiwayu/NudiCodex/actions/workflows/ci.yml)

A "Pokédex" for nudibranchs and sea slugs. Browse a catalogue of the ocean's most
extravagant animals, read a clean field entry for each one, and track how many
species you've logged across the world's dive regions.

<img src="docs/screenshot-dex.png" alt="NudiCodex grid of sea slug species" width="480" />

## What it does

- **Codex grid**: every species as a numbered card with its photo, names and region tags.
- **Search & filter**: instant text search plus filters by taxonomic family and ocean region.
- **Species entries**: each entry has a specimen readout (size, depth, water temperature,
  order), taxonomy, "how to identify" field marks, habitat, diet, distribution and a fun fact.
- **One-tap logging**: tick any species straight from its grid card (no need to open the
  page); it's recorded against the species' main region, which you can refine on the detail page.
- **Region tracker**: mark a species as seen and record which region you saw it in. A
  progress page shows per-region completion and your overall codex percentage.
- **Achievements**: nineteen milestone badges that unlock as you collect: count goals
  (1/5/10/25/50/75/all logged), region goals (a sighting in every region, completing one or every
  region), taxonomy goals (all three orders, 12 and 20 families, 10 chromodorids), and trait goals
  (a giant, a tiny species, a deep-water one, a sacoglossan, a cold-water one).
- **Favourites & bucket-list**: heart the species you love and star the ones you want to see,
  from the grid card or the detail page.
- **Profile**: metrics and graphs for your collection: sightings over time, a breakdown by
  order, per-region progress, and your favourites and bucket-list galleries.
- **No sign-up**: ships with a curated 150-species dataset and keeps your collection in the
  browser (localStorage). Accounts return with the API, see the roadmap.

## Project status

The app is being rebuilt from a client-only site into a Go API on Postgres with
a data pipeline fed from primary sources. Start with:

- [docs/audit/current-state.md](docs/audit/current-state.md): what the code does today, measured.
- [docs/audit/worms-reconciliation.md](docs/audit/worms-reconciliation.md): the curated species checked against WoRMS.
- [docs/roadmap.md](docs/roadmap.md): the order of work and what proves each step.
- [docs/adr/](docs/adr/): decisions, with what was tried and what would reverse them.

Regenerate the reconciliation report with `go run ./cmd/wormsaudit` (Go 1.27).

### Database

Needs Go 1.27 and a Postgres 18 server.

```bash
export DATABASE_URL=postgres://postgres:postgres@localhost:5432/nudicodex
go run ./cmd/nudictl migrate   # apply schema migrations
go run ./cmd/nudictl seed      # load the curated species; safe to rerun
go run ./cmd/nudictl lineages  # fetch WoRMS classifications missing from data/worms/ (no database needed)

DATABASE_URL=$DATABASE_URL go run ./cmd/api   # serve the API on :8080
curl localhost:8080/v1/species/chromodoris-annae

# or as a container; the image also carries nudictl and the species data
docker build -t nudicodex-api .
docker run --rm -e DATABASE_URL --entrypoint nudictl nudicodex-api migrate
docker run --rm -e DATABASE_URL -p 8080:8080 nudicodex-api

# database tests create and drop their own databases on this server
NUDICODEX_TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres   go test ./cmd/... ./internal/...
```

## Tech stack

Frontend: React 18 · TypeScript (strict) · Vite · React Router · TanStack Query · Zustand · Recharts.
Backend: Go · Postgres 18 · OpenAPI. The frontend's API types are generated from
`api/openapi.yaml` (`npm run gen:api`).

## Quick start

The frontend reads species from the API, so start that first (see Database above):

```bash
DATABASE_URL=postgres://... go run ./cmd/api   # :8080
cd frontend
npm install
npm run dev                                    # :3000, proxies /v1 to the API
```

Open http://localhost:3000.

### Checks

```bash
cd frontend
npm run type-check
npm run lint
npm test
npm run build
```

## Project structure

```
NudiCodex/
├── frontend/src/      # the app: data, pages, components, store, hooks
├── cmd/wormsaudit/    # reconciles the curated species with WoRMS
├── cmd/nudictl/       # database migrations and seed
├── cmd/api/           # the HTTP API
├── api/openapi.yaml   # the API contract
├── internal/          # Go packages: WoRMS client, audit, schema, seed, store, API handlers
├── experiments/       # throwaway comparisons kept as evidence for decisions
├── data/              # exported species list and cached WoRMS answers
├── scripts/           # export-regions.mjs
└── docs/              # audit, roadmap, decision records
```

## Data & credits

Species summaries are original text; taxonomy follows the World Register of Marine
Species (WoRMS). Photographs are from **Wikimedia Commons** under the Creative Commons
licences credited on each entry and listed in
[`frontend/src/data/attribution.md`](frontend/src/data/attribution.md). Reference for
species content: [Sea Slugs of the World](https://en.seaslug.world/).

## Extending the codex

Add a species by appending an entry to `data/legacy/species.json` (give it the next
`dexNumber`, tag its `regions`, and add the image credit to `attribution.md`). Then run
`go run ./cmd/wormsaudit` and `go run ./cmd/nudictl lineages` to resolve its name and
classification through WoRMS, and `go run ./cmd/nudictl seed` to load it.

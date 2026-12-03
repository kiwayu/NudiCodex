# Current state, December 2026

What the repository and the running app actually do, read from the code and
measured, before any rebuild work. Numbers are labelled with how they were taken.

## What exists

- A client-only React 18 + TypeScript + Vite single-page app in `frontend/`.
- 150 species in one TypeScript array, `frontend/src/data/species.ts` (172 KB
  source). It is compiled into the main bundle.
- Optional Supabase for accounts. The browser talks to Supabase directly and
  writes three tables: `sightings`, `favourites`, `bucket_list`, keyed by
  `(user_id, species_id)` where `species_id` is the species slug.
- Without Supabase keys the app runs as a guest and keeps the collection in
  `localStorage`.
- CI runs ESLint and the production build.

## Findings

### Data

1. **45 of 150 species disagree with WoRMS.** See
   [worms-reconciliation.md](worms-reconciliation.md). Seven use a name that is
   no longer accepted, twelve are filed under a family WoRMS has since changed,
   sixteen have a different author or year, one does not resolve at all, and
   one is a misspelling. The header of `species.ts` says taxonomy follows WoRMS.
   Nothing checked that claim until now.
2. **The species slug is the primary key and it is derived from the name.**
   User rows reference it. A species that is renamed (seven already need it)
   cannot change slug without orphaning user data.
3. **No provenance.** Size, depth, temperature, habitat and distribution are
   hand-written with no source or date.
4. **One image per species, hotlinked.** All 150 have a credit and a licence
   string. The licence is free text, there is no link to the licence or to the
   source page, and nothing fails if one goes missing.
5. **Regions are six hand-assigned tags per species**, not derived from
   occurrence records.

### Code

6. **No tests.** `npm test` is wired to Vitest and there are zero test files.
7. **The Supabase schema is not in the repository.** The README points to
   `supabase/migrations/0001_init.sql`. The file was never committed because
   `.gitignore` excludes `*.sql`. Tables, constraints and row-level security
   policies exist only in whichever Supabase project was set up by hand.
8. **Collection writes are fire-and-forget.** `collectionStore.ts` updates local
   state, then calls Supabase with `void`. A failed write is never surfaced or
   retried, so the device and the account drift apart silently.
9. **Dead code from an abandoned backend.** `services/api.ts` (Axios client
   pointing at `localhost:8000`), the `IdentificationResult` types and the
   `axios` dependency are unused.
10. **`.gitignore` is 5.5 KB of generic boilerplate**, which is how finding 7
    happened.

### Runtime

Single Lighthouse 12.8.2 run, mobile emulation with simulated throttling,
against `vite preview` on a developer laptop. One run is a baseline, not a
benchmark; expect several points of noise.

| Metric | Value |
|---|---|
| Performance / Accessibility / Best practices / SEO | 79 / 94 / 79 / 92 |
| First and largest contentful paint | 3.9 s |
| Total transfer for the Dex page | 4,906 KiB |
| of which Wikimedia images | 4,476 KiB in 78 requests |
| of which the app itself | 287 KiB in 6 requests |
| JavaScript, gzip (from `vite build`) | 286 KiB, of which charts 112 KiB |

11. **Images are 91% of page weight.** 52 of the image requests are redirects
    through `Special:FilePath`. The app controls neither the size nor the
    caching of what it shows.
12. **The chart library is 39% of the JavaScript** and is loaded on every page,
    though only the Progress and Profile pages draw charts.
13. **Accessibility failures:** colour contrast and heading order.

## Not verified

- The live Supabase schema and row-level security policies. There are no
  project credentials in the repository or on the machine used for this audit,
  and no deployed URL is recorded. Until the schema is exported, "preserve
  existing accounts and collections" has no baseline to test against.

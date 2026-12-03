# 2. Drop Supabase; accounts move to the Go API

Date: 2026-12-03. Status: accepted.

## Context

The frontend had optional accounts through Supabase: the browser signed in with
Supabase Auth and wrote three tables directly, protected by row-level security.
No Supabase project was ever created for this repository and there are no
users. The SQL for the tables and policies was never committed
(`docs/audit/current-state.md`, finding 7).

The project is getting its own Postgres and a Go API, and it will get public
features: shared sightings, public profiles, leaderboards.

## Options

1. Keep Supabase for auth and user tables beside the new database.
2. Keep Supabase Auth only and verify its tokens in the Go API.
3. Remove Supabase. The Go API owns sign-in and user data.

## Decision

Option 3.

- There is nothing to preserve: no project, no users, no schema.
- Public features join user rows to taxon rows (who saw which accepted taxon,
  where). With option 1 that join crosses two databases. With options 1 and 2
  authorisation is split between row-level security and API code.
- One database means one migration history, one backup and one place to test.
- Option 2 keeps a second hosted dependency for a feature the standard
  OpenID Connect flow covers.

Until the accounts slice lands the app is guest-only and the collection stays
in `localStorage`, which is what every visitor has had so far. The accounts
slice imports that browser-held collection on first sign-in.

## Consequences

- Sign-in, sessions and their security are this project's code to write and
  test. The plan is OAuth with OpenID Connect providers and server-side
  sessions, with no passwords stored.
- The frontend loses 57 KiB of gzipped JavaScript in the main chunk (101 to
  44 KiB, `vite build`), from the Supabase client and an unused Axios client.

## Reverse this if

The project needs phone or enterprise sign-in, which are expensive to build and
which a hosted identity service already provides.

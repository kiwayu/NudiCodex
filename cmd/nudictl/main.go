// Command nudictl administers the NudiCodex database.
//
//	nudictl migrate   apply pending schema migrations
//	nudictl seed      load the curated species list (safe to rerun)
//
// Both read the connection string from DATABASE_URL.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5"

	"github.com/kiwayu/nudicodex/internal/db"
	"github.com/kiwayu/nudicodex/internal/seed"
	"github.com/kiwayu/nudicodex/internal/worms"
)

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "nudictl:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: nudictl migrate|seed")
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	switch args[0] {
	case "migrate":
		return db.Migrate(ctx, url)
	case "seed":
		return runSeed(ctx, url)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runSeed(ctx context.Context, url string) error {
	var curated []seed.Curated
	if err := readJSON("data/legacy/species.json", &curated); err != nil {
		return err
	}
	var regions []seed.Region
	if err := readJSON("data/legacy/regions.json", &regions); err != nil {
		return err
	}
	cache, err := worms.LoadCache("data/worms/matches.json")
	if err != nil {
		return err
	}

	plan := seed.Build(curated, cache)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if err := seed.Apply(ctx, conn, regions, plan); err != nil {
		return err
	}

	fmt.Printf("seeded %d species and %d taxa\n", len(plan.Species), len(plan.Taxa))
	for _, s := range plan.Skipped {
		fmt.Printf("skipped %s (%s): %s\n", s.Slug, s.ScientificName, s.Reason)
	}
	return nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

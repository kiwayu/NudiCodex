// Command nudictl administers the NudiCodex database.
//
//	nudictl migrate   apply pending schema migrations
//	nudictl seed      load the curated species list (safe to rerun)
//	nudictl lineages  fetch the WoRMS classification of species not yet cached
//
// migrate and seed read the connection string from DATABASE_URL.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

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
		return errors.New("usage: nudictl migrate|seed|lineages")
	}
	if args[0] == "lineages" {
		return runLineages(ctx)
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

const lineagesPath = "data/worms/classification.json"

// loadPlan builds the seed plan from the data files in the repository.
func loadPlan() ([]seed.Region, seed.Plan, worms.Lineages, error) {
	var curated []seed.Curated
	if err := readJSON("data/legacy/species.json", &curated); err != nil {
		return nil, seed.Plan{}, worms.Lineages{}, err
	}
	var regions []seed.Region
	if err := readJSON("data/legacy/regions.json", &regions); err != nil {
		return nil, seed.Plan{}, worms.Lineages{}, err
	}
	cache, err := worms.LoadCache("data/worms/matches.json")
	if err != nil {
		return nil, seed.Plan{}, worms.Lineages{}, err
	}
	lineages, err := worms.LoadLineages(lineagesPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, seed.Plan{}, worms.Lineages{}, err
	}
	return regions, seed.Build(curated, cache, lineages), lineages, nil
}

// runLineages brings the classification cache in line with the seed plan:
// it fetches the species the cache lacks and drops the ones no longer seeded.
// What was fetched is saved even when a later request fails, so a rerun
// resumes instead of starting over.
func runLineages(ctx context.Context) error {
	_, plan, lineages, err := loadPlan()
	if err != nil {
		return err
	}
	client := worms.NewClient()
	old := lineages.Lineages
	lineages = worms.Lineages{
		Source:   client.BaseURL + "/AphiaClassificationByAphiaID",
		Lineages: make(map[int]worms.Lineage, len(plan.Species)),
	}
	today := time.Now().UTC().Format(time.DateOnly)
	fetched := 0
	var fetchErr error
	for _, s := range plan.Species {
		if l, ok := old[s.AphiaID]; ok {
			lineages.Lineages[s.AphiaID] = l
			continue
		}
		if fetchErr != nil {
			continue
		}
		var steps []worms.Step
		if steps, fetchErr = client.Classification(ctx, s.AphiaID); fetchErr == nil {
			lineages.Lineages[s.AphiaID] = worms.Lineage{FetchedAt: today, Steps: steps}
			fetched++
		}
	}
	if err := lineages.Save(lineagesPath); err != nil {
		return err
	}
	fmt.Printf("fetched %d lineages, %d of %d species cached\n", fetched, len(lineages.Lineages), len(plan.Species))
	return fetchErr
}

func runSeed(ctx context.Context, url string) error {
	regions, plan, _, err := loadPlan()
	if err != nil {
		return err
	}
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

// Command wormsaudit reconciles the curated species list with WoRMS.
//
// WoRMS answers are cached in a file that is committed, so the report is
// reproducible offline and a rerun only fetches names it has not seen.
//
//	go run ./cmd/wormsaudit            # fetch missing names, write the report
//	go run ./cmd/wormsaudit -refresh   # refetch every name
//	go run ./cmd/wormsaudit -offline   # fail instead of calling WoRMS
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"time"

	"github.com/kiwayu/nudicodex/internal/taxaudit"
	"github.com/kiwayu/nudicodex/internal/worms"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "wormsaudit:", err)
		os.Exit(1)
	}
}

func run() error {
	speciesPath := flag.String("species", "data/legacy/species.json", "curated species list")
	cachePath := flag.String("cache", "data/worms/matches.json", "WoRMS response cache")
	outPath := flag.String("out", "docs/audit/worms-reconciliation.md", "report to write")
	refresh := flag.Bool("refresh", false, "refetch every name from WoRMS")
	offline := flag.Bool("offline", false, "fail if any name is missing from the cache")
	flag.Parse()

	var species []taxaudit.Species
	if err := readJSON(*speciesPath, &species); err != nil {
		return err
	}

	client := worms.NewClient()
	c, err := worms.LoadCache(*cachePath)
	if errors.Is(err, fs.ErrNotExist) {
		c = worms.Cache{Source: client.BaseURL + "/AphiaRecordsByMatchNames", Matches: map[string]worms.Entry{}}
	} else if err != nil {
		return err
	}

	// Names that have left the curated list leave the cache too.
	listed := make(map[string]bool, len(species))
	for _, s := range species {
		listed[s.ScientificName] = true
	}
	pruned := 0
	for name := range c.Matches {
		if !listed[name] {
			delete(c.Matches, name)
			pruned++
		}
	}

	var missing []string
	for _, s := range species {
		if _, ok := c.Matches[s.ScientificName]; !ok || *refresh {
			missing = append(missing, s.ScientificName)
		}
	}
	if *offline && pruned+len(missing) > 0 {
		return fmt.Errorf("%s is out of date: %d names to fetch, %d to remove", *cachePath, len(missing), pruned)
	}
	if len(missing) > 0 {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		fetched, err := client.MatchNames(ctx, missing)
		if err != nil {
			return err
		}
		today := time.Now().UTC().Format(time.DateOnly)
		for name, records := range fetched {
			c.Matches[name] = worms.Entry{FetchedAt: today, Records: records}
		}
		fmt.Printf("fetched %d names from WoRMS\n", len(missing))
	}
	if pruned+len(missing) > 0 {
		if err := c.Save(*cachePath); err != nil {
			return err
		}
	}

	matches := make(map[string][]worms.Record, len(species))
	oldest, newest := "", ""
	for _, s := range species {
		e := c.Matches[s.ScientificName]
		matches[s.ScientificName] = e.Records
		if oldest == "" || e.FetchedAt < oldest {
			oldest = e.FetchedAt
		}
		if e.FetchedAt > newest {
			newest = e.FetchedAt
		}
	}
	fetched := newest
	if oldest != newest {
		fetched = "between " + oldest + " and " + newest
	}

	results := taxaudit.Audit(species, matches)
	var report bytes.Buffer
	if err := taxaudit.WriteMarkdown(&report, results, fetched); err != nil {
		return err
	}
	if err := os.WriteFile(*outPath, report.Bytes(), 0o644); err != nil {
		return err
	}

	withFindings := 0
	for _, r := range results {
		if len(r.Findings) > 0 {
			withFindings++
		}
	}
	fmt.Printf("%d species, %d with findings, report at %s\n", len(results), withFindings, *outPath)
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

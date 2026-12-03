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

// cache is the on-disk record of what WoRMS returned for each name.
type cache struct {
	Source  string           `json:"source"`
	Matches map[string]entry `json:"matches"`
}

type entry struct {
	FetchedAt string         `json:"fetchedAt"`
	Records   []worms.Record `json:"records"`
}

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
	c := cache{Source: client.BaseURL + "/AphiaRecordsByMatchNames", Matches: map[string]entry{}}
	if err := readJSON(*cachePath, &c); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	var missing []string
	for _, s := range species {
		if _, ok := c.Matches[s.ScientificName]; !ok || *refresh {
			missing = append(missing, s.ScientificName)
		}
	}
	if len(missing) > 0 {
		if *offline {
			return fmt.Errorf("%d names are not in %s, first: %q", len(missing), *cachePath, missing[0])
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		fetched, err := client.MatchNames(ctx, missing)
		if err != nil {
			return err
		}
		today := time.Now().UTC().Format(time.DateOnly)
		for name, records := range fetched {
			c.Matches[name] = entry{FetchedAt: today, Records: records}
		}
		if err := writeJSON(*cachePath, c); err != nil {
			return err
		}
		fmt.Printf("fetched %d names from WoRMS\n", len(missing))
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

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

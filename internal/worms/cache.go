package worms

import (
	"encoding/json"
	"fmt"
	"os"
)

// Cache is the committed record of what WoRMS returned for each name
// (data/worms/matches.json).
type Cache struct {
	Source  string           `json:"source"`
	Matches map[string]Entry `json:"matches"`
}

// Entry holds the match candidates for one name and the day they were fetched.
type Entry struct {
	FetchedAt string   `json:"fetchedAt"`
	Records   []Record `json:"records"`
}

// LoadCache reads a cache file.
func LoadCache(path string) (Cache, error) {
	var c Cache
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// Save writes the cache with stable formatting, so a refresh diffs cleanly.
func (c Cache) Save(path string) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// Best chooses the candidate that stands for a name: an accepted exact match
// if there is one, then any exact match, then whatever WoRMS ranked first.
// It reports false when there are no candidates.
func Best(candidates []Record) (Record, bool) {
	for _, c := range candidates {
		if c.MatchType == "exact" && c.Status == "accepted" {
			return c, true
		}
	}
	for _, c := range candidates {
		if c.MatchType == "exact" {
			return c, true
		}
	}
	if len(candidates) == 0 {
		return Record{}, false
	}
	return candidates[0], true
}

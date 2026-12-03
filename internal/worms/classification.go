package worms

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
)

// Step is one rank in a taxon's classification.
type Step struct {
	AphiaID        int    `json:"AphiaID"`
	Rank           string `json:"rank"`
	ScientificName string `json:"scientificname"`
}

// Classification returns the lineage of a taxon from the root of the tree
// down to the taxon itself.
func (c *Client) Classification(ctx context.Context, aphiaID int) ([]Step, error) {
	var lineage []Step
	err := c.retry(ctx, func() (err error) {
		lineage, err = c.classification(ctx, aphiaID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("classification of %d: %w", aphiaID, err)
	}
	return lineage, nil
}

func (c *Client) classification(ctx context.Context, aphiaID int) ([]Step, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/AphiaClassificationByAphiaID/%d", c.BaseURL, aphiaID), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}

	// WoRMS nests each rank inside its parent's "child" field.
	type node struct {
		Step
		Child *node `json:"child"`
	}
	var root *node
	if err := json.NewDecoder(resp.Body).Decode(&root); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	var lineage []Step
	for n := root; n != nil; n = n.Child {
		lineage = append(lineage, n.Step)
	}
	if len(lineage) == 0 || lineage[len(lineage)-1].AphiaID != aphiaID {
		return nil, fmt.Errorf("lineage does not end at %d", aphiaID)
	}
	return lineage, nil
}

// Lineages is the committed record of the classification WoRMS returned for
// each taxon (data/worms/classification.json), keyed by AphiaID.
type Lineages struct {
	Source   string          `json:"source"`
	Lineages map[int]Lineage `json:"lineages"`
}

// Lineage is one taxon's classification and the day it was fetched.
type Lineage struct {
	FetchedAt string `json:"fetchedAt"`
	Steps     []Step `json:"steps"`
}

// LoadLineages reads a classification cache file.
func LoadLineages(path string) (Lineages, error) {
	var l Lineages
	data, err := os.ReadFile(path)
	if err != nil {
		return l, err
	}
	if err := json.Unmarshal(data, &l); err != nil {
		return l, fmt.Errorf("%s: %w", path, err)
	}
	return l, nil
}

// Save writes the cache with stable formatting, so a refresh diffs cleanly.
func (l Lineages) Save(path string) error {
	data, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

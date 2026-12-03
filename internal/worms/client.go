// Package worms is a minimal client for the World Register of Marine Species
// REST API (https://marinespecies.org/rest/).
package worms

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Record is the subset of a WoRMS AphiaRecord that NudiCodex uses.
type Record struct {
	AphiaID        int    `json:"AphiaID"`
	ScientificName string `json:"scientificname"`
	Authority      string `json:"authority"`
	Status         string `json:"status"`
	Rank           string `json:"rank"`
	ValidAphiaID   int    `json:"valid_AphiaID"`
	ValidName      string `json:"valid_name"`
	ValidAuthority string `json:"valid_authority"`
	Order          string `json:"order"`
	Family         string `json:"family"`
	Genus          string `json:"genus"`
	MatchType      string `json:"match_type"`
}

// maxNamesPerRequest is the batch limit documented for AphiaRecordsByMatchNames.
const maxNamesPerRequest = 50

// Client calls the WoRMS REST API. The zero value is not usable; use NewClient.
type Client struct {
	BaseURL string
	HTTP    *http.Client
	// Attempts per batch. WoRMS intermittently refuses connections, so a
	// single attempt is not enough for an unattended run.
	Attempts int
	// Backoff before the second attempt; it doubles on each further attempt.
	Backoff time.Duration
}

func NewClient() *Client {
	return &Client{
		BaseURL:  "https://marinespecies.org/rest",
		HTTP:     &http.Client{Timeout: 60 * time.Second},
		Attempts: 5,
		Backoff:  2 * time.Second,
	}
}

// MatchNames resolves scientific names with the WoRMS taxon matcher. The
// result has an entry for every input name; a name WoRMS cannot match maps to
// an empty slice.
func (c *Client) MatchNames(ctx context.Context, names []string) (map[string][]Record, error) {
	out := make(map[string][]Record, len(names))
	for start := 0; start < len(names); start += maxNamesPerRequest {
		batch := names[start:min(start+maxNamesPerRequest, len(names))]
		matches, err := c.matchBatchWithRetry(ctx, batch)
		if err != nil {
			return nil, fmt.Errorf("match names %d-%d: %w", start, start+len(batch)-1, err)
		}
		for i, name := range batch {
			out[name] = matches[i]
		}
	}
	return out, nil
}

func (c *Client) matchBatchWithRetry(ctx context.Context, batch []string) ([][]Record, error) {
	var err error
	backoff := c.Backoff
	for attempt := 1; ; attempt++ {
		var matches [][]Record
		if matches, err = c.matchBatch(ctx, batch); err == nil {
			return matches, nil
		}
		if attempt >= c.Attempts {
			return nil, fmt.Errorf("after %d attempts: %w", attempt, err)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
		backoff *= 2
	}
}

func (c *Client) matchBatch(ctx context.Context, batch []string) ([][]Record, error) {
	q := url.Values{"marine_only": {"false"}}
	for _, name := range batch {
		q.Add("scientificnames[]", name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/AphiaRecordsByMatchNames?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	// 204 means no name in the batch matched.
	if resp.StatusCode == http.StatusNoContent {
		return make([][]Record, len(batch)), nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status %s", resp.Status)
	}
	var matches [][]Record
	if err := json.NewDecoder(resp.Body).Decode(&matches); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	if len(matches) != len(batch) {
		return nil, fmt.Errorf("got %d result lists for %d names", len(matches), len(batch))
	}
	return matches, nil
}

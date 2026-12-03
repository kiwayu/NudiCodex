package worms

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(url string) *Client {
	return &Client{BaseURL: url, HTTP: http.DefaultClient, Attempts: 3, Backoff: time.Millisecond}
}

// echoServer answers like WoRMS: one result list per requested name, in order.
func echoServer(t *testing.T, requests *atomic.Int32, failFirst int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) <= failFirst {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		names := r.URL.Query()["scientificnames[]"]
		out := make([][]Record, len(names))
		for i, n := range names {
			if n != "Nomen nudum" {
				out[i] = []Record{{AphiaID: i + 1, ScientificName: n, Status: "accepted"}}
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestMatchNamesBatchesAndKeysByName(t *testing.T) {
	var requests atomic.Int32
	srv := echoServer(t, &requests, 0)

	names := make([]string, 120)
	for i := range names {
		names[i] = fmt.Sprintf("Genus species%d", i)
	}
	names[7] = "Nomen nudum"

	got, err := testClient(srv.URL).MatchNames(context.Background(), names)
	if err != nil {
		t.Fatal(err)
	}
	if requests.Load() != 3 {
		t.Errorf("requests = %d, want 3 batches of at most 50", requests.Load())
	}
	if len(got) != len(names) {
		t.Fatalf("got %d names, want %d", len(got), len(names))
	}
	if len(got["Nomen nudum"]) != 0 {
		t.Errorf("unmatched name has records: %v", got["Nomen nudum"])
	}
	if r := got["Genus species119"]; len(r) != 1 || r[0].ScientificName != "Genus species119" {
		t.Errorf("last name mapped to %v", r)
	}
}

func TestMatchNamesRetriesTransientFailure(t *testing.T) {
	var requests atomic.Int32
	srv := echoServer(t, &requests, 2)

	got, err := testClient(srv.URL).MatchNames(context.Background(), []string{"Chromodoris annae"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got["Chromodoris annae"]) != 1 {
		t.Errorf("got %v", got)
	}
}

func TestMatchNamesGivesUpAfterAttempts(t *testing.T) {
	var requests atomic.Int32
	srv := echoServer(t, &requests, 100)

	if _, err := testClient(srv.URL).MatchNames(context.Background(), []string{"Chromodoris annae"}); err == nil {
		t.Fatal("want error when every attempt fails")
	}
	if requests.Load() != 3 {
		t.Errorf("requests = %d, want 3", requests.Load())
	}
}

func TestMatchNamesNoContentMeansNoMatches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	got, err := testClient(srv.URL).MatchNames(context.Background(), []string{"Nomen nudum"})
	if err != nil {
		t.Fatal(err)
	}
	if recs, ok := got["Nomen nudum"]; !ok || len(recs) != 0 {
		t.Errorf("got %v, want the name present with no records", got)
	}
}

func TestClassificationFlattensTheNestedLineageAndRetries(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		fmt.Fprint(w, `{"AphiaID":1762,"rank":"Order","scientificname":"Nudibranchia","child":
			{"AphiaID":137782,"rank":"Genus","scientificname":"Chromodoris","child":
			{"AphiaID":558229,"rank":"Species","scientificname":"Chromodoris annae","child":null}}}`)
	}))
	t.Cleanup(srv.Close)

	got, err := testClient(srv.URL).Classification(context.Background(), 558229)
	if err != nil {
		t.Fatal(err)
	}
	want := []Step{
		{1762, "Order", "Nudibranchia"},
		{137782, "Genus", "Chromodoris"},
		{558229, "Species", "Chromodoris annae"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("lineage = %v, want %v", got, want)
	}

	// A lineage for some other taxon is an error, not a silent mismatch.
	if _, err := testClient(srv.URL).Classification(context.Background(), 1); err == nil {
		t.Error("no error for a lineage that does not end at the requested taxon")
	}
}

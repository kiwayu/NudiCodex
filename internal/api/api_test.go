package api_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kiwayu/nudicodex/internal/api"
	"github.com/kiwayu/nudicodex/internal/dbtest"
	"github.com/kiwayu/nudicodex/internal/seed"
	"github.com/kiwayu/nudicodex/internal/store"
)

func handlerOn(t *testing.T, dbURL string) http.Handler {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return api.New(store.New(pool), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// seededAPI serves the committed species data from a database of its own.
func seededAPI(t *testing.T) http.Handler {
	t.Helper()
	return handlerOn(t, dbtest.Seeded(t, "../.."))
}

func get(t *testing.T, h http.Handler, path string, into any) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			t.Fatalf("GET %s: %v in %s", path, err, rec.Body)
		}
	}
	return rec
}

func specRouter(t *testing.T) (*openapi3.T, routers.Router) {
	t.Helper()
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("the spec is not valid OpenAPI: %v", err)
	}
	// Match on path alone; the spec's server URL is not where tests listen.
	doc.Servers = nil
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	return doc, router
}

// Every response the API gives is checked against the spec, and every
// operation and status the spec documents is exercised at least once. A field
// added to a response without the spec, or the reverse, fails here.
func TestResponsesMatchTheSpec(t *testing.T) {
	seeded := seededAPI(t)
	// A database that refuses connections, for the not-ready answer.
	down := handlerOn(t, "postgres://nobody@127.0.0.1:1/none?connect_timeout=1")
	doc, router := specRouter(t)

	tests := []struct {
		name    string
		handler http.Handler
		path    string
		status  int
		// badRequest marks a request the spec itself must reject.
		badRequest bool
	}{
		{"liveness", seeded, "/healthz", 200, false},
		{"ready", seeded, "/readyz", 200, false},
		{"not ready", down, "/readyz", 503, false},
		{"regions", seeded, "/v1/regions", 200, false},
		{"regions, database down", down, "/v1/regions", 500, false},
		{"first page", seeded, "/v1/species", 200, false},
		{"last page", seeded, "/v1/species?after=140&limit=200", 200, false},
		{"one region", seeded, "/v1/species?region=coral-triangle&limit=5", 200, false},
		{"unknown region", seeded, "/v1/species?region=atlantis", 200, false},
		{"limit of zero", seeded, "/v1/species?limit=0", 400, true},
		{"limit over the maximum", seeded, "/v1/species?limit=201", 400, true},
		{"limit not a number", seeded, "/v1/species?limit=many", 400, true},
		{"negative cursor", seeded, "/v1/species?after=-1", 400, true},
		{"malformed region", seeded, "/v1/species?region=Coral%20Triangle", 400, true},
		{"species, database down", down, "/v1/species", 500, false},
		{"species detail", seeded, "/v1/species/chromodoris-annae", 200, false},
		{"species under a former name", seeded, "/v1/species/okenia-rosacea", 200, false},
		{"unknown species", seeded, "/v1/species/no-such-slug", 404, false},
		{"species detail, database down", down, "/v1/species/chromodoris-annae", 500, false},
	}

	covered := map[string]bool{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()
			tt.handler.ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body)
			}

			route, pathParams, err := router.FindRoute(req)
			if err != nil {
				t.Fatalf("the spec has no route for %s: %v", tt.path, err)
			}
			covered[fmt.Sprintf("%s %d", route.Operation.OperationID, rec.Code)] = true

			in := &openapi3filter.RequestValidationInput{Request: req, PathParams: pathParams, Route: route}
			err = openapi3filter.ValidateRequest(req.Context(), in)
			if (err != nil) != tt.badRequest {
				t.Errorf("spec says request valid = %t, handler answered %d (%v)", err == nil, rec.Code, err)
			}
			err = openapi3filter.ValidateResponse(req.Context(), &openapi3filter.ResponseValidationInput{
				RequestValidationInput: in,
				Status:                 rec.Code,
				Header:                 rec.Header(),
				Body:                   io.NopCloser(rec.Body),
				Options:                &openapi3filter.Options{IncludeResponseStatus: true},
			})
			if err != nil {
				t.Errorf("response does not match the spec: %v", err)
			}
		})
	}

	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			for status := range op.Responses.Map() {
				if !covered[op.OperationID+" "+status] {
					t.Errorf("%s %s: documented status %s is never exercised", method, path, status)
				}
			}
		}
	}
}

func TestSpeciesPagesCoverEverySpeciesOnceInDexOrder(t *testing.T) {
	h := seededAPI(t)
	_, plan, _, err := seed.Load("../..")
	if err != nil {
		t.Fatal(err)
	}

	var dex []int
	seen := map[string]bool{}
	path := "/v1/species?limit=40"
	for pages := 0; path != ""; pages++ {
		if pages > 10 {
			t.Fatal("paging does not end")
		}
		var page store.SpeciesPage
		get(t, h, path, &page)
		for _, sp := range page.Items {
			if seen[sp.Slug] {
				t.Errorf("%s appears twice", sp.Slug)
			}
			seen[sp.Slug] = true
			dex = append(dex, sp.DexNumber)
			if sp.Image == nil || sp.Image.Credit == "" || sp.Image.Licence.ID == "" {
				t.Errorf("%s has no credited, licensed image: %+v", sp.Slug, sp.Image)
			}
		}
		path = ""
		if page.Next != nil {
			path = fmt.Sprintf("/v1/species?limit=40&after=%d", *page.Next)
		}
	}
	if len(dex) != len(plan.Species) {
		t.Errorf("paged through %d species, seeded %d", len(dex), len(plan.Species))
	}
	for i := 1; i < len(dex); i++ {
		if dex[i] <= dex[i-1] {
			t.Fatalf("dex numbers out of order: %d then %d", dex[i-1], dex[i])
		}
	}
}

func TestRegionFilterReturnsExactlyTheSpeciesOfThatRegion(t *testing.T) {
	h := seededAPI(t)
	_, plan, _, err := seed.Load("../..")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{}
	for _, sp := range plan.Species {
		for _, r := range sp.Regions {
			if r == "coral-triangle" {
				want[sp.ID] = true
			}
		}
	}

	var page store.SpeciesPage
	get(t, h, "/v1/species?region=coral-triangle&limit=200", &page)
	if len(page.Items) != len(want) || len(want) == 0 {
		t.Fatalf("got %d species, want %d", len(page.Items), len(want))
	}
	for _, sp := range page.Items {
		if !want[sp.Slug] {
			t.Errorf("%s is not recorded in the Coral Triangle", sp.Slug)
		}
	}
}

func TestSpeciesDetailServesTaxonomyFromWoRMS(t *testing.T) {
	h := seededAPI(t)

	// The curated list calls this species Okenia rosacea. WoRMS accepts it
	// as Ceratodoris rosacea, so that is the name served, with the old one
	// listed as a synonym and the old slug still resolving.
	var d store.SpeciesDetail
	get(t, h, "/v1/species/okenia-rosacea", &d)
	if d.ScientificName != "Ceratodoris rosacea" {
		t.Errorf("scientificName = %q", d.ScientificName)
	}
	if len(d.Synonyms) != 1 || d.Synonyms[0].ScientificName != "Okenia rosacea" {
		t.Errorf("synonyms = %+v", d.Synonyms)
	}

	c := d.Classification
	if len(c) < 5 || c[0].ScientificName != "Biota" || c[len(c)-1].AphiaID != d.AphiaID {
		t.Fatalf("classification does not run from the root to the species: %+v", c)
	}
	ranks := map[string]string{}
	for _, step := range c {
		ranks[step.Rank] = step.ScientificName
	}
	if ranks["Class"] != "Gastropoda" || ranks["Order"] != "Nudibranchia" || ranks["Genus"] != "Ceratodoris" {
		t.Errorf("ranks = %v", ranks)
	}

	// Sacoglossans have no order in WoRMS. They are grouped by their
	// superorder, and the list and the detail agree on it.
	var slug store.SpeciesDetail
	get(t, h, "/v1/species/elysia-crispata", &slug)
	var one store.SpeciesPage
	get(t, h, fmt.Sprintf("/v1/species?after=%d&limit=1", slug.DexNumber-1), &one)
	if slug.Group != "Sacoglossa" || len(one.Items) != 1 || one.Items[0].Group != "Sacoglossa" || one.Items[0].Order != nil {
		t.Errorf("detail group = %q, list = %+v", slug.Group, one.Items)
	}
	if d.Group != "Nudibranchia" {
		t.Errorf("group of a nudibranch = %q", d.Group)
	}

	// The list gives the same family as the detail's classification.
	var page store.SpeciesPage
	get(t, h, fmt.Sprintf("/v1/species?after=%d&limit=1", d.DexNumber-1), &page)
	if len(page.Items) != 1 || page.Items[0].Family == nil || *page.Items[0].Family != ranks["Family"] {
		t.Errorf("list family = %+v, detail family = %q", page.Items, ranks["Family"])
	}
}

func TestErrorsAreProblemDocumentsWithARequestID(t *testing.T) {
	h := seededAPI(t)
	for _, path := range []string{"/v1/species/no-such-slug", "/nowhere", "/v1/species?limit=0"} {
		var problem struct {
			Title, Detail string
			Status        int
		}
		rec := get(t, h, path, &problem)
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Errorf("%s: Content-Type = %q", path, ct)
		}
		if problem.Status != rec.Code || problem.Title == "" || problem.Detail == "" {
			t.Errorf("%s: problem = %+v, status %d", path, problem, rec.Code)
		}
		if rec.Header().Get("X-Request-Id") == "" {
			t.Errorf("%s: no X-Request-Id", path)
		}
	}
}

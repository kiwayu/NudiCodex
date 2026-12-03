package seed

import (
	"fmt"
	"testing"

	"github.com/kiwayu/nudicodex/internal/worms"
)

func curated(slug, name string) Curated {
	return Curated{ID: slug, ScientificName: name, ImageLicense: "CC BY-SA 2.0"}
}

func cacheOf(records map[string][]worms.Record) worms.Cache {
	c := worms.Cache{Matches: map[string]worms.Entry{}}
	for name, recs := range records {
		c.Matches[name] = worms.Entry{FetchedAt: "2026-12-03", Records: recs}
	}
	return c
}

func record(id int, name, status string, validID int, validName string) worms.Record {
	return worms.Record{
		AphiaID: id, ScientificName: name, Authority: "Author, 1900", Status: status, Rank: "Species",
		ValidAphiaID: validID, ValidName: validName, ValidAuthority: "(Author, 1900)", MatchType: "exact",
	}
}

func TestBuildKeysAnAcceptedNameByItsAphiaID(t *testing.T) {
	plan := Build(
		[]Curated{curated("chromodoris-annae", "Chromodoris annae")},
		cacheOf(map[string][]worms.Record{
			"Chromodoris annae": {record(558229, "Chromodoris annae", "accepted", 558229, "Chromodoris annae")},
		}), worms.Lineages{})

	if len(plan.Skipped) != 0 || len(plan.Taxa) != 1 || len(plan.Species) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	if s := plan.Species[0]; s.AphiaID != 558229 || s.LicenceID != "cc-by-sa-2.0" {
		t.Errorf("species = %+v", s)
	}
	if got := plan.Taxa[0]; got.AcceptedAphiaID != 558229 || got.FetchedOn != "2026-12-03" {
		t.Errorf("taxon = %+v", got)
	}
}

func TestBuildAttachesASynonymToItsAcceptedName(t *testing.T) {
	plan := Build(
		[]Curated{curated("okenia-rosacea", "Okenia rosacea")},
		cacheOf(map[string][]worms.Record{
			"Okenia rosacea": {record(599485, "Okenia rosacea", "unaccepted", 1723348, "Ceratodoris rosacea")},
		}), worms.Lineages{})

	if len(plan.Taxa) != 2 {
		t.Fatalf("taxa = %+v, want the accepted name and the synonym", plan.Taxa)
	}
	accepted, synonym := plan.Taxa[0], plan.Taxa[1]
	if accepted.AphiaID != 1723348 || accepted.ScientificName != "Ceratodoris rosacea" ||
		accepted.Status != "accepted" || accepted.AcceptedAphiaID != 1723348 || accepted.Authority != "(Author, 1900)" {
		t.Errorf("accepted = %+v", accepted)
	}
	if synonym.AphiaID != 599485 || synonym.AcceptedAphiaID != 1723348 || synonym.Status != "unaccepted" {
		t.Errorf("synonym = %+v", synonym)
	}
	if s := plan.Species[0]; s.AphiaID != 1723348 || s.ID != "okenia-rosacea" {
		t.Errorf("species = %+v, want the old slug on the accepted AphiaID", s)
	}
}

func TestBuildSkipsWhatItCannotKey(t *testing.T) {
	genus := record(137000, "Doris", "accepted", 137000, "Doris")
	genus.Rank = "Genus"

	plan := Build(
		[]Curated{
			curated("unknown", "Nomen nudum"),
			curated("a-genus", "Doris"),
			curated("antiopella-cristata", "Antiopella cristata"),
			curated("janolus-cristatus", "Janolus cristatus"),
		},
		cacheOf(map[string][]worms.Record{
			"Nomen nudum":         nil,
			"Doris":               {genus},
			"Antiopella cristata": {record(162687, "Antiopella cristata", "accepted", 162687, "Antiopella cristata")},
			"Janolus cristatus":   {record(140855, "Janolus cristatus", "unaccepted", 162687, "Antiopella cristata")},
		}), worms.Lineages{})

	want := map[string]string{
		"unknown":           "no WoRMS match",
		"a-genus":           "WoRMS match has rank Genus",
		"janolus-cristatus": "same accepted taxon (AphiaID 162687) as antiopella-cristata",
	}
	if len(plan.Skipped) != len(want) {
		t.Fatalf("skipped = %+v", plan.Skipped)
	}
	for _, s := range plan.Skipped {
		if want[s.Slug] != s.Reason {
			t.Errorf("%s skipped for %q, want %q", s.Slug, s.Reason, want[s.Slug])
		}
	}
	if len(plan.Species) != 1 || len(plan.Taxa) != 1 {
		t.Errorf("a skipped entry left rows behind: %+v", plan)
	}
}

func TestLicenceID(t *testing.T) {
	for name, want := range map[string]string{
		"CC BY-SA 2.0":  "cc-by-sa-2.0",
		"CC BY 4.0":     "cc-by-4.0",
		"Public domain": "public-domain",
	} {
		if got := LicenceID(name); got != want {
			t.Errorf("LicenceID(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestBuildPutsEachRankBeforeItsChildren(t *testing.T) {
	lineages := worms.Lineages{Lineages: map[int]worms.Lineage{
		1723348: {FetchedAt: "2026-12-04", Steps: []worms.Step{
			{AphiaID: 1762, Rank: "Order", ScientificName: "Nudibranchia"},
			{AphiaID: 1723347, Rank: "Genus", ScientificName: "Ceratodoris"},
			{AphiaID: 1723348, Rank: "Species", ScientificName: "Ceratodoris rosacea"},
		}},
	}}
	plan := Build(
		[]Curated{curated("okenia-rosacea", "Okenia rosacea")},
		cacheOf(map[string][]worms.Record{
			"Okenia rosacea": {record(599485, "Okenia rosacea", "unaccepted", 1723348, "Ceratodoris rosacea")},
		}), lineages)

	type row struct {
		id     int
		parent int
	}
	var got []row
	for _, taxon := range plan.Taxa {
		r := row{id: taxon.AphiaID}
		if taxon.ParentAphiaID != nil {
			r.parent = *taxon.ParentAphiaID
		}
		got = append(got, r)
	}
	// Order, genus, accepted species, then the synonym, which has no lineage of its own.
	want := []row{{1762, 0}, {1723347, 1762}, {1723348, 1723347}, {599485, 0}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("taxa = %v, want %v", got, want)
	}
	if plan.Taxa[0].FetchedOn != "2026-12-04" || plan.Taxa[0].Status != "accepted" {
		t.Errorf("order row = %+v", plan.Taxa[0])
	}
}

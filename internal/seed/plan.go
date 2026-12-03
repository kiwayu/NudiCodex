// Package seed loads the curated species list into the database, keyed by
// the AphiaIDs that WoRMS assigned to its names.
package seed

import (
	"fmt"
	"strings"

	"github.com/kiwayu/nudicodex/internal/worms"
)

// Provenance of the curated list: the commit that last changed
// frontend/src/data/species.ts, and the day of that commit.
const (
	CuratedRef  = "frontend/src/data/species.ts@921b116"
	CuratedDate = "2026-07-10"
)

// Curated is one entry of data/legacy/species.json.
type Curated struct {
	ID             string   `json:"id"`
	DexNumber      int      `json:"dexNumber"`
	CommonName     string   `json:"commonName"`
	ScientificName string   `json:"scientificName"`
	Description    string   `json:"description"`
	IDCharacters   []string `json:"idCharacteristics"`
	Habitat        string   `json:"habitat"`
	Diet           string   `json:"diet"`
	Distribution   string   `json:"distribution"`
	Regions        []string `json:"regions"`
	Size           struct{ MinMm, MaxMm int }
	Depth          struct{ MinM, MaxM float64 }
	WaterTemp      struct{ MinC, MaxC int }
	FunFact        string `json:"funFact"`
	ImageURL       string `json:"imageUrl"`
	ImageCredit    string `json:"imageCredit"`
	ImageLicense   string `json:"imageLicense"`
}

// Region is one entry of data/legacy/regions.json.
type Region struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Ocean  string `json:"ocean"`
	Blurb  string `json:"blurb"`
	Accent string `json:"accent"`
}

// Taxon is a row of the taxon table.
type Taxon struct {
	AphiaID         int
	ScientificName  string
	Authority       string
	Rank            string
	Status          string
	AcceptedAphiaID int
	// ParentAphiaID is the next rank up, or nil when WoRMS gave no lineage.
	ParentAphiaID *int
	FetchedOn     string
}

// Species is a curated entry resolved to the AphiaID of its accepted name.
type Species struct {
	AphiaID   int
	LicenceID string
	Curated
}

// Skip records a curated entry that cannot be loaded, and why.
type Skip struct {
	Slug           string
	ScientificName string
	Reason         string
}

// Plan is everything one seed run writes.
type Plan struct {
	Taxa    []Taxon
	Species []Species
	Skipped []Skip
}

// Build resolves each curated entry through the WoRMS cache. An entry whose
// name is a synonym is attached to the accepted name, and both names become
// taxon rows. Entries that cannot be keyed are reported, never guessed.
//
// Each accepted name is preceded by the ranks above it, taken from lineages,
// so every taxon row is written after its parent.
func Build(curated []Curated, cache worms.Cache, lineages worms.Lineages) Plan {
	var plan Plan
	taxa := map[int]bool{}
	owner := map[int]string{}
	addTaxon := func(t Taxon) {
		if !taxa[t.AphiaID] {
			taxa[t.AphiaID] = true
			plan.Taxa = append(plan.Taxa, t)
		}
	}
	skip := func(c Curated, reason string) {
		plan.Skipped = append(plan.Skipped, Skip{Slug: c.ID, ScientificName: c.ScientificName, Reason: reason})
	}

	for _, c := range curated {
		entry := cache.Matches[c.ScientificName]
		rec, ok := worms.Best(entry.Records)
		switch {
		case !ok:
			skip(c, "no WoRMS match")
			continue
		case rec.Rank != "Species":
			skip(c, "WoRMS match has rank "+rec.Rank)
			continue
		case rec.ValidAphiaID == 0:
			skip(c, "WoRMS gives no accepted name")
			continue
		case owner[rec.ValidAphiaID] != "":
			skip(c, fmt.Sprintf("same accepted taxon (AphiaID %d) as %s", rec.ValidAphiaID, owner[rec.ValidAphiaID]))
			continue
		}
		owner[rec.ValidAphiaID] = c.ID

		var parent *int
		if lineage := lineages.Lineages[rec.ValidAphiaID]; len(lineage.Steps) > 1 {
			for _, step := range lineage.Steps[:len(lineage.Steps)-1] {
				// The classification endpoint does not return authorities.
				addTaxon(Taxon{
					AphiaID: step.AphiaID, ScientificName: step.ScientificName, Rank: step.Rank,
					Status: "accepted", AcceptedAphiaID: step.AphiaID, ParentAphiaID: parent,
					FetchedOn: lineage.FetchedAt,
				})
				parent = &step.AphiaID
			}
		}

		// The accepted name goes first so that a synonym's reference resolves.
		accepted := taxonOf(rec, entry.FetchedAt)
		if rec.ValidAphiaID != rec.AphiaID {
			accepted = Taxon{
				AphiaID: rec.ValidAphiaID, ScientificName: rec.ValidName, Authority: rec.ValidAuthority,
				Rank: rec.Rank, Status: "accepted", AcceptedAphiaID: rec.ValidAphiaID, FetchedOn: entry.FetchedAt,
			}
		}
		accepted.ParentAphiaID = parent
		addTaxon(accepted)
		if rec.ValidAphiaID != rec.AphiaID {
			addTaxon(taxonOf(rec, entry.FetchedAt))
		}
		plan.Species = append(plan.Species, Species{
			AphiaID:   rec.ValidAphiaID,
			LicenceID: LicenceID(c.ImageLicense),
			Curated:   c,
		})
	}
	return plan
}

func taxonOf(r worms.Record, fetchedOn string) Taxon {
	return Taxon{
		AphiaID: r.AphiaID, ScientificName: r.ScientificName, Authority: r.Authority,
		Rank: r.Rank, Status: r.Status, AcceptedAphiaID: r.ValidAphiaID, FetchedOn: fetchedOn,
	}
}

// LicenceID maps a licence name as written in the curated list, such as
// "CC BY-SA 2.0", to the id used in the licence table, "cc-by-sa-2.0".
func LicenceID(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), "-"))
}

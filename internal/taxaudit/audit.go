// Package taxaudit compares the hand-curated species list against WoRMS
// match results and reports every disagreement.
package taxaudit

import (
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/kiwayu/nudicodex/internal/worms"
)

// Species is the taxonomic part of an entry in data/legacy/species.json.
type Species struct {
	ID             string `json:"id"`
	DexNumber      int    `json:"dexNumber"`
	ScientificName string `json:"scientificName"`
	Authority      string `json:"authority"`
	Taxonomy       struct {
		Order  string `json:"order"`
		Family string `json:"family"`
		Genus  string `json:"genus"`
	} `json:"taxonomy"`
}

type Kind string

const (
	Unmatched    Kind = "unmatched"
	Ambiguous    Kind = "ambiguous"
	InexactMatch Kind = "inexact match"
	NotSpecies   Kind = "not species rank"
	Synonym      Kind = "not the accepted name"
	Authority    Kind = "authority differs"
	Initials     Kind = "authority differs only in initials or punctuation"
	Order        Kind = "order differs"
	NoOrder      Kind = "WoRMS assigns no order"
	Family       Kind = "family differs"
	Genus        Kind = "genus differs"
)

// kinds lists every Kind in report order.
var kinds = []Kind{Unmatched, Ambiguous, InexactMatch, NotSpecies, Synonym, Authority, Initials, Order, NoOrder, Family, Genus}

// Finding is one disagreement between the curated entry and WoRMS.
type Finding struct {
	Kind   Kind
	Legacy string
	WoRMS  string
}

// Result is the audit outcome for one species. Record is nil when WoRMS
// returned no match.
type Result struct {
	Species  Species
	Record   *worms.Record
	Findings []Finding
}

// Audit checks each species against its WoRMS matches. Results keep the order
// of the input.
func Audit(species []Species, matches map[string][]worms.Record) []Result {
	results := make([]Result, len(species))
	for i, s := range species {
		results[i] = auditOne(s, matches[s.ScientificName])
	}
	return results
}

func auditOne(s Species, candidates []worms.Record) Result {
	res := Result{Species: s}
	if len(candidates) == 0 {
		res.Findings = []Finding{{Kind: Unmatched, Legacy: s.ScientificName}}
		return res
	}
	rec := pick(candidates)
	res.Record = &rec
	add := func(k Kind, legacy, worms string) {
		res.Findings = append(res.Findings, Finding{Kind: k, Legacy: legacy, WoRMS: worms})
	}

	if len(candidates) > 1 {
		ids := make([]string, len(candidates))
		for i, c := range candidates {
			ids[i] = fmt.Sprintf("%d %s %s (%s)", c.AphiaID, c.ScientificName, c.Authority, c.Status)
		}
		add(Ambiguous, s.ScientificName, strings.Join(ids, "; "))
	}
	if rec.MatchType != "exact" {
		add(InexactMatch, s.ScientificName, fmt.Sprintf("%s (%s)", rec.ScientificName, rec.MatchType))
	}
	if rec.Rank != "Species" {
		add(NotSpecies, "Species", rec.Rank)
	}
	if rec.Status != "accepted" || rec.ValidAphiaID != rec.AphiaID {
		add(Synonym, s.ScientificName, fmt.Sprintf("%s %s, AphiaID %d (status of curated name: %s)",
			rec.ValidName, rec.ValidAuthority, rec.ValidAphiaID, rec.Status))
	}
	if a, b := normAuthority(s.Authority), normAuthority(rec.Authority); a != b {
		kind := Authority
		if initials.ReplaceAllString(a, "$1") == initials.ReplaceAllString(b, "$1") {
			kind = Initials
		}
		add(kind, s.Authority, rec.Authority)
	}
	// AphiaRecords carry only the ranks WoRMS assigns. Several sea slug groups
	// (Sacoglossa, Cephalaspidea) sit at superorder in WoRMS and have no order,
	// which is a gap to resolve from the full classification, not a curation error.
	switch {
	case rec.Order == "":
		add(NoOrder, s.Taxonomy.Order, "")
	case s.Taxonomy.Order != rec.Order:
		add(Order, s.Taxonomy.Order, rec.Order)
	}
	if s.Taxonomy.Family != rec.Family {
		add(Family, s.Taxonomy.Family, rec.Family)
	}
	if s.Taxonomy.Genus != rec.Genus {
		add(Genus, s.Taxonomy.Genus, rec.Genus)
	}
	return res
}

// pick chooses the candidate to compare against: an accepted exact match if
// there is one, then any exact match, then whatever WoRMS ranked first.
func pick(candidates []worms.Record) worms.Record {
	for _, c := range candidates {
		if c.MatchType == "exact" && c.Status == "accepted" {
			return c
		}
	}
	for _, c := range candidates {
		if c.MatchType == "exact" {
			return c
		}
	}
	return candidates[0]
}

// initials matches author initials such as "J. E. " or "Ev. " in a string
// that normAuthority has already lowercased.
var initials = regexp.MustCompile(`(^|[ (])(\p{L}\p{Ll}?\. )+`)

// normAuthority ignores differences in case, spacing, apostrophe style and
// "and" versus "&", which are styling, not taxonomy.
func normAuthority(a string) string {
	a = strings.ToLower(strings.Join(strings.Fields(a), " "))
	a = strings.ReplaceAll(a, "’", "'")
	return strings.ReplaceAll(a, " and ", " & ")
}

// WriteMarkdown renders the audit as a Markdown report. Output depends only on
// its arguments, so regenerating from the same inputs gives the same bytes.
func WriteMarkdown(w io.Writer, results []Result, fetched string) error {
	counts := map[Kind]int{}
	clean := 0
	for _, r := range results {
		if len(r.Findings) == 0 {
			clean++
		}
		for _, f := range r.Findings {
			counts[f.Kind]++
		}
	}

	var b strings.Builder
	b.WriteString("# WoRMS reconciliation of the curated species list\n\n")
	b.WriteString("Generated by `go run ./cmd/wormsaudit`. Do not edit by hand.\n\n")
	fmt.Fprintf(&b, "- Source: WoRMS `AphiaRecordsByMatchNames`, fetched %s, cached in `data/worms/matches.json`\n", fetched)
	fmt.Fprintf(&b, "- Species checked: %d\n", len(results))
	fmt.Fprintf(&b, "- Agree with WoRMS on name, authority, order, family and genus: %d\n", clean)
	fmt.Fprintf(&b, "- With at least one finding: %d\n\n", len(results)-clean)

	b.WriteString("| Finding | Count |\n|---|---|\n")
	for _, k := range kinds {
		fmt.Fprintf(&b, "| %s | %d |\n", k, counts[k])
	}

	b.WriteString("\n## Findings\n\n")
	if clean == len(results) {
		b.WriteString("None.\n")
	} else {
		b.WriteString("| Dex | Curated name | AphiaID | Finding | Curated | WoRMS |\n|---|---|---|---|---|---|\n")
		for _, r := range results {
			aphia := ""
			if r.Record != nil {
				aphia = fmt.Sprint(r.Record.AphiaID)
			}
			for _, f := range r.Findings {
				fmt.Fprintf(&b, "| %d | %s | %s | %s | %s | %s |\n",
					r.Species.DexNumber, r.Species.ScientificName, aphia, f.Kind, cell(f.Legacy), cell(f.WoRMS))
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

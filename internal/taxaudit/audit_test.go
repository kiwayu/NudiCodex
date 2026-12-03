package taxaudit

import (
	"strings"
	"testing"

	"github.com/kiwayu/nudicodex/internal/worms"
)

func species(name, authority, order, family, genus string) Species {
	s := Species{ID: strings.ToLower(strings.ReplaceAll(name, " ", "-")), DexNumber: 1, ScientificName: name, Authority: authority}
	s.Taxonomy.Order, s.Taxonomy.Family, s.Taxonomy.Genus = order, family, genus
	return s
}

func accepted(id int, name, authority, order, family, genus string) worms.Record {
	return worms.Record{
		AphiaID: id, ScientificName: name, Authority: authority, Status: "accepted", Rank: "Species",
		ValidAphiaID: id, ValidName: name, ValidAuthority: authority,
		Order: order, Family: family, Genus: genus, MatchType: "exact",
	}
}

func kindsOf(r Result) []Kind {
	var ks []Kind
	for _, f := range r.Findings {
		ks = append(ks, f.Kind)
	}
	return ks
}

func TestAudit(t *testing.T) {
	annae := species("Chromodoris annae", "Bergh, 1877", "Nudibranchia", "Chromodorididae", "Chromodoris")
	annaeRec := accepted(558229, "Chromodoris annae", "Bergh, 1877", "Nudibranchia", "Chromodorididae", "Chromodoris")

	synonym := accepted(214507, "Glossodoris atromarginata", "(Cuvier, 1804)", "Nudibranchia", "Chromodorididae", "Glossodoris")
	synonym.Status, synonym.ValidAphiaID, synonym.ValidName = "unaccepted", 558499, "Doriprismatica atromarginata"

	fuzzy := annaeRec
	fuzzy.MatchType = "near_1"

	genusRank := annaeRec
	genusRank.Rank = "Genus"

	tests := []struct {
		name    string
		species Species
		matches []worms.Record
		want    []Kind
	}{
		{"agrees", annae, []worms.Record{annaeRec}, nil},
		{"no match", annae, nil, []Kind{Unmatched}},
		{
			"authority styling is not a finding",
			species("Chromodoris annae", "bergh,  1877", "Nudibranchia", "Chromodorididae", "Chromodoris"),
			[]worms.Record{annaeRec}, nil,
		},
		{
			"and versus ampersand is not a finding",
			species("A b", "Rudman and Bergquist, 2007", "O", "F", "A"),
			[]worms.Record{accepted(1, "A b", "Rudman & Bergquist, 2007", "O", "F", "A")}, nil,
		},
		{
			"missing parentheses is a finding",
			species("A b", "Cuvier, 1804", "O", "F", "A"),
			[]worms.Record{accepted(1, "A b", "(Cuvier, 1804)", "O", "F", "A")}, []Kind{Authority},
		},
		{
			"missing initials are reported apart from real differences",
			species("A b", "(Marcus & Marcus, 1970)", "O", "F", "A"),
			[]worms.Record{accepted(1, "A b", "(Er. Marcus & Ev. Marcus, 1970)", "O", "F", "A")}, []Kind{Initials},
		},
		{
			"a different year is a real difference even with initials",
			species("A b", "(Stimpson, 1855)", "O", "F", "A"),
			[]worms.Record{accepted(1, "A b", "(W. Stimpson, 1856)", "O", "F", "A")}, []Kind{Authority},
		},
		{
			"typographic apostrophe is not a finding",
			species("A b", "(O’Donoghue, 1927)", "O", "F", "A"),
			[]worms.Record{accepted(1, "A b", "(O'Donoghue, 1927)", "O", "F", "A")}, nil,
		},
		{
			"WoRMS without an order is reported apart from a wrong order",
			species("Elysia crispata", "Mörch, 1863", "Sacoglossa", "Plakobranchidae", "Elysia"),
			[]worms.Record{accepted(1, "Elysia crispata", "Mörch, 1863", "", "Plakobranchidae", "Elysia")}, []Kind{NoOrder},
		},
		{
			"curated name is a synonym",
			species("Glossodoris atromarginata", "(Cuvier, 1804)", "Nudibranchia", "Chromodorididae", "Glossodoris"),
			[]worms.Record{synonym}, []Kind{Synonym},
		},
		{
			"wrong classification",
			species("Chromodoris annae", "Bergh, 1877", "Doridida", "Dorididae", "Doris"),
			[]worms.Record{annaeRec}, []Kind{Order, Family, Genus},
		},
		{"fuzzy match", annae, []worms.Record{fuzzy}, []Kind{InexactMatch}},
		{"matched a genus", annae, []worms.Record{genusRank}, []Kind{NotSpecies}},
		{
			"homonyms prefer the accepted record and are flagged",
			annae,
			[]worms.Record{synonym, annaeRec},
			[]Kind{Ambiguous},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Audit([]Species{tt.species}, map[string][]worms.Record{tt.species.ScientificName: tt.matches})
			if ks := kindsOf(got[0]); strings.Join(asStrings(ks), ",") != strings.Join(asStrings(tt.want), ",") {
				t.Errorf("findings = %v, want %v", ks, tt.want)
			}
		})
	}
}

func asStrings(ks []Kind) []string {
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = string(k)
	}
	return out
}

func TestWriteMarkdownReportsCountsAndRows(t *testing.T) {
	ok := species("Chromodoris annae", "Bergh, 1877", "Nudibranchia", "Chromodorididae", "Chromodoris")
	missing := species("Nomen nudum", "Nobody, 1900", "O", "F", "Nomen")
	missing.DexNumber = 2
	results := Audit([]Species{ok, missing}, map[string][]worms.Record{
		ok.ScientificName: {accepted(558229, "Chromodoris annae", "Bergh, 1877", "Nudibranchia", "Chromodorididae", "Chromodoris")},
	})

	var b strings.Builder
	if err := WriteMarkdown(&b, results, "2026-12-03"); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{
		"Species checked: 2",
		"genus: 1\n",
		"| unmatched | 1 |",
		"| 2 | Nomen nudum |  | unmatched | Nomen nudum |  |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q:\n%s", want, out)
		}
	}
}

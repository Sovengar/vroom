// Package group arranges projects into primary/secondary blocks while preserving appearance order; projects without a primary_group fall under the default Uncategorized primary.
package group

import "vroom/internal/scanner"

// DefaultPrimary collects every project whose manifest has no primary_group (including unconfigured directories), so they stay together instead of scattering inline.
const DefaultPrimary = "Uncategorized"

type Entry struct {
	Primary   string
	Secondary string
	Project   scanner.Project
}

// Each block is contiguous and anchored at its first member in appearance order; a secondary_group without a primary_group is ignored.
func Arrange(projects []scanner.Project) []Entry {
	primaries := make(map[string][]scanner.Project)
	for _, p := range projects {
		pr := effectivePrimary(p)
		primaries[pr] = append(primaries[pr], p)
	}

	out := make([]Entry, 0, len(projects))
	emitted := make(map[string]bool, len(primaries))
	for _, p := range projects {
		pr := effectivePrimary(p)
		if emitted[pr] {
			continue
		}
		emitted[pr] = true
		out = append(out, arrangeSecondary(primaries[pr])...)
	}
	return out
}

func arrangeSecondary(members []scanner.Project) []Entry {
	prim := PrimaryOf(members[0])
	if prim == "" {
		prim = DefaultPrimary
	}
	secs := make(map[string][]scanner.Project)
	for _, p := range members {
		if s := secondaryUnderPrimary(p); s != "" {
			secs[s] = append(secs[s], p)
		}
	}

	out := make([]Entry, 0, len(members))
	emitted := make(map[string]bool, len(secs))
	for _, p := range members {
		s := secondaryUnderPrimary(p)
		if s == "" {
			out = append(out, Entry{Primary: prim, Project: p})
			continue
		}
		if emitted[s] {
			continue
		}
		emitted[s] = true
		for _, m := range secs[s] {
			out = append(out, Entry{Primary: prim, Secondary: s, Project: m})
		}
	}
	return out
}

func effectivePrimary(p scanner.Project) string {
	if pr := PrimaryOf(p); pr != "" {
		return pr
	}
	return DefaultPrimary
}

// secondaryUnderPrimary keeps the rule that a secondary_group without a primary_group is ignored, even though such a project now has the default primary.
func secondaryUnderPrimary(p scanner.Project) string {
	if PrimaryOf(p) == "" {
		return ""
	}
	return SecondaryOf(p)
}

func PrimaryOf(p scanner.Project) string {
	if p.Manifest == nil {
		return ""
	}
	return p.Manifest.PrimaryGroup
}

func SecondaryOf(p scanner.Project) string {
	if p.Manifest == nil {
		return ""
	}
	return p.Manifest.SecondaryGroup
}

func IsPrimaryHeader(entries []Entry, i int) bool {
	return entries[i].Primary != "" && (i == 0 || entries[i-1].Primary != entries[i].Primary)
}

func IsSecondaryHeader(entries []Entry, i int) bool {
	return entries[i].Secondary != "" && (i == 0 ||
		entries[i-1].Primary != entries[i].Primary ||
		entries[i-1].Secondary != entries[i].Secondary)
}

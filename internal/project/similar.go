package project

import (
	"sort"
	"strings"
)

// ProjectMatch represents a project name that is similar to a query string.
type ProjectMatch struct {
	Name      string // The existing project name
	MatchType string // "case-insensitive", "substring", or "levenshtein"
	Distance  int    // Levenshtein distance (0 for case-insensitive and substring matches)
}

// FindSimilar finds projects similar to the given name from a list of existing
// project names. Similarity is determined by three criteria:
//
//  1. Case-insensitive exact match (different case, same letters)
//  2. Substring containment (query is a substring of candidate or vice-versa)
//  3. Levenshtein distance ≤ maxDistance
//
// Exact matches (identical strings) are always excluded.
//
// Results are ordered: case-insensitive matches first, then substring matches,
// then levenshtein matches sorted by distance ascending.
func FindSimilar(name string, existing []string, maxDistance int) []ProjectMatch {
	if maxDistance < 0 {
		maxDistance = 0
	}

	nameLower := strings.ToLower(strings.TrimSpace(name))

	// Scale maxDistance for short names to avoid noisy matches.
	// A 2-char name with maxDistance 3 would match almost everything.
	effectiveMax := maxDistance
	if len(nameLower) > 0 {
		halfLen := len(nameLower) / 2
		if halfLen < 1 {
			halfLen = 1
		}
		if effectiveMax > halfLen {
			effectiveMax = halfLen
		}
	}

	var caseMatches []ProjectMatch
	var subMatches []ProjectMatch
	var levMatches []ProjectMatch

	seen := make(map[string]bool)

	for _, candidate := range existing {
		// Skip exact match (same string, no drift)
		if candidate == name {
			continue
		}

		candidateLower := strings.ToLower(strings.TrimSpace(candidate))

		// Skip after case-fold too — that would be a normalized duplicate
		if candidateLower == nameLower {
			// Only add if the strings differ (different casing is still drift)
			if candidate != name {
				if !seen[candidate] {
					seen[candidate] = true
					caseMatches = append(caseMatches, ProjectMatch{
						Name:      candidate,
						MatchType: "case-insensitive",
						Distance:  0,
					})
				}
			}
			continue
		}

		// Substring match — skip for very short names (< 3 chars)
		// to avoid noisy matches like "go" matching "golang-tools"
		if len(nameLower) >= 3 {
			if strings.Contains(candidateLower, nameLower) || strings.Contains(nameLower, candidateLower) {
				if !seen[candidate] {
					seen[candidate] = true
					subMatches = append(subMatches, ProjectMatch{
						Name:      candidate,
						MatchType: "substring",
						Distance:  0,
					})
				}
				continue
			}
		}

		// Levenshtein distance (using scaled effectiveMax)
		dist := levenshtein(nameLower, candidateLower)
		if dist <= effectiveMax {
			if !seen[candidate] {
				seen[candidate] = true
				levMatches = append(levMatches, ProjectMatch{
					Name:      candidate,
					MatchType: "levenshtein",
					Distance:  dist,
				})
			}
		}
	}

	// Sort levenshtein results by distance ascending
	sort.Slice(levMatches, func(i, j int) bool {
		return levMatches[i].Distance < levMatches[j].Distance
	})

	result := make([]ProjectMatch, 0, len(caseMatches)+len(subMatches)+len(levMatches))
	result = append(result, caseMatches...)
	result = append(result, subMatches...)
	result = append(result, levMatches...)
	return result
}

// levenshtein computes the Levenshtein (edit) distance between strings a and b.
// Uses the standard dynamic-programming approach with O(min(|a|,|b|)) space
// by only keeping two rows of the DP table at a time.
func levenshtein(a, b string) int {
	ra := []rune(a)
	rb := []rune(b)
	la, lb := len(ra), len(rb)

	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}

	// Ensure a is the shorter string for space optimisation
	if la > lb {
		ra, rb = rb, ra
		la, lb = lb, la
	}

	prev := make([]int, la+1)
	curr := make([]int, la+1)

	for i := 0; i <= la; i++ {
		prev[i] = i
	}

	for j := 1; j <= lb; j++ {
		curr[0] = j
		for i := 1; i <= la; i++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			del := prev[i] + 1
			ins := curr[i-1] + 1
			sub := prev[i-1] + cost
			curr[i] = minOf3(del, ins, sub)
		}
		prev, curr = curr, prev
	}

	return prev[la]
}

// minOf3 returns the smallest of three integers.
func minOf3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}

// RankSimilarProjects returns up to limit names from existing that plausibly
// mean the same project as name, best first. Names are compared lowercased
// with '-', '_', '.' and spaces removed: an equal squashed form ranks first,
// then containment either way (only when the shorter form has 4+ characters),
// then a small edit distance (at most a third of the name, between 1 and 3).
// The name itself and names that are not plausibly similar are left out.
func RankSimilarProjects(name string, existing []string, limit int) []string {
	nameLower := strings.ToLower(strings.TrimSpace(name))
	squashedName := squashProjectName(nameLower)
	if squashedName == "" || limit <= 0 {
		return nil
	}
	maxDistance := max(1, min(3, len([]rune(squashedName))/3))

	type ranked struct {
		name     string
		tier     int
		distance int
	}
	var matches []ranked
	seen := make(map[string]bool)
	for _, candidate := range existing {
		trimmed := strings.TrimSpace(candidate)
		candidateLower := strings.ToLower(trimmed)
		if trimmed == "" || candidateLower == nameLower || seen[trimmed] {
			continue
		}
		squashed := squashProjectName(candidateLower)
		if squashed == "" {
			continue
		}
		tier := -1
		switch {
		case squashed == squashedName:
			tier = 0
		case min(len([]rune(squashed)), len([]rune(squashedName))) >= 4 &&
			(strings.Contains(squashed, squashedName) || strings.Contains(squashedName, squashed)):
			tier = 1
		case levenshtein(squashed, squashedName) <= maxDistance:
			tier = 2
		}
		if tier < 0 {
			continue
		}
		seen[trimmed] = true
		matches = append(matches, ranked{name: trimmed, tier: tier, distance: levenshtein(candidateLower, nameLower)})
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].tier != matches[j].tier {
			return matches[i].tier < matches[j].tier
		}
		if matches[i].distance != matches[j].distance {
			return matches[i].distance < matches[j].distance
		}
		return matches[i].name < matches[j].name
	})
	if len(matches) > limit {
		matches = matches[:limit]
	}
	result := make([]string, 0, len(matches))
	for _, m := range matches {
		result = append(result, m.name)
	}
	return result
}

// squashProjectName drops the separators people spell differently in project
// names, so "rpa-gil", "rpa_gil" and "rpagil" compare equal.
func squashProjectName(name string) string {
	return strings.NewReplacer("-", "", "_", "", ".", "", " ", "").Replace(name)
}

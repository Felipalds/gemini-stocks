package services

import (
	"sort"
	"strings"
	"time"
)

// parsePubDate handles the RFC-1123 variants RSS feeds use. Returns the zero time
// when the string is empty or in an unrecognized format.
func parsePubDate(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, "Mon, 02 Jan 2006 15:04:05 -0700", "Mon, 02 Jan 2006 15:04:05 MST"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// sortAndCap sorts news items newest-first and keeps at most n (0 = no cap).
func sortAndCap(items []NewsItem, n int) []NewsItem {
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].PubDate.After(items[j].PubDate)
	})
	if n > 0 && len(items) > n {
		items = items[:n]
	}
	return items
}

// DedupeNews drops items with a duplicate link, or — when the link is empty — a
// duplicate case-insensitive title. Preserves order; the input is not mutated.
// Shared by the service (per-symbol) and the handler (global) dedupe steps.
func DedupeNews(items []NewsItem) []NewsItem {
	seen := make(map[string]struct{}, len(items))
	out := make([]NewsItem, 0, len(items))
	for _, it := range items {
		key := it.Link
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(it.Title))
		}
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, it)
	}
	return out
}

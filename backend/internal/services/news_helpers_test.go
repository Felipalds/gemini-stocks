package services

import (
	"testing"
	"time"
)

func TestParsePubDate(t *testing.T) {
	valid := []string{
		"Mon, 08 Dec 2026 15:04:05 +0000",
		"Mon, 08 Dec 2026 15:04:05 GMT",
		"Mon, 08 Dec 2026 15:04:05 -0300",
	}
	for _, s := range valid {
		if parsePubDate(s).IsZero() {
			t.Errorf("parsePubDate(%q) returned zero time", s)
		}
	}
	if !parsePubDate("not a date").IsZero() {
		t.Errorf("parsePubDate of garbage should be zero")
	}
	if !parsePubDate("").IsZero() {
		t.Errorf("parsePubDate of empty should be zero")
	}
}

func TestSortAndCap(t *testing.T) {
	now := time.Now()
	items := []NewsItem{
		{Title: "old", PubDate: now.Add(-2 * time.Hour)},
		{Title: "new", PubDate: now},
		{Title: "mid", PubDate: now.Add(-1 * time.Hour)},
	}
	got := sortAndCap(items, 2)
	if len(got) != 2 {
		t.Fatalf("cap not applied: len=%d", len(got))
	}
	if got[0].Title != "new" || got[1].Title != "mid" {
		t.Errorf("not sorted newest-first: %v", got)
	}

	// n = 0 means no cap.
	if got := sortAndCap(items, 0); len(got) != 3 {
		t.Errorf("n=0 should not cap, got len=%d", len(got))
	}
}

func TestDedupeNews(t *testing.T) {
	items := []NewsItem{
		{Title: "A", Link: "http://x/1"},
		{Title: "A copy", Link: "http://x/1"}, // dup link
		{Title: "B", Link: "http://x/2"},
		{Title: "c", Link: ""},
		{Title: "C", Link: ""}, // dup title (case-insensitive)
		{Title: "", Link: ""},  // empty, dropped
	}
	got := DedupeNews(items)
	if len(got) != 3 {
		t.Fatalf("DedupeNews len = %d, want 3 (%v)", len(got), got)
	}

	// Input must not be mutated.
	if len(items) != 6 {
		t.Errorf("DedupeNews mutated its input: len=%d", len(items))
	}
}

package service

import (
	"testing"
	"time"
)

func TestScheduleFlashcardReview(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 30, 0, 0, time.FixedZone("WIB", 7*3600))
	wantNow := time.Date(2026, 12, 17, 3, 30, 0, 0, time.UTC)

	tests := []struct {
		name    string
		box     int
		rating  string
		wantBox int
		wantDue time.Time
		wantErr bool
	}{
		{
			name:    "again resets box to 0 and due now",
			box:     4,
			rating:  "again",
			wantBox: 0,
			wantDue: wantNow,
		},
		{
			name:    "again from box 0 stays due now",
			box:     0,
			rating:  "again",
			wantBox: 0,
			wantDue: wantNow,
		},
		{
			name:    "hard from box 0 moves to box 1 and minimum one day",
			box:     0,
			rating:  "hard",
			wantBox: 1,
			wantDue: wantNow.AddDate(0, 0, 1),
		},
		{
			name:    "hard keeps box 3 with 7 day interval",
			box:     3,
			rating:  "hard",
			wantBox: 3,
			wantDue: wantNow.AddDate(0, 0, 7),
		},
		{
			name:    "hard keeps max box 5 with 30 day interval",
			box:     5,
			rating:  "hard",
			wantBox: 5,
			wantDue: wantNow.AddDate(0, 0, 30),
		},
		{
			name:    "good from box 0 moves to box 1 with one day interval",
			box:     0,
			rating:  "good",
			wantBox: 1,
			wantDue: wantNow.AddDate(0, 0, 1),
		},
		{
			name:    "good moves to next box with interval",
			box:     2,
			rating:  "good",
			wantBox: 3,
			wantDue: wantNow.AddDate(0, 0, 7),
		},
		{
			name:    "good caps box at 5",
			box:     5,
			rating:  "good",
			wantBox: 5,
			wantDue: wantNow.AddDate(0, 0, 30),
		},
		{
			name:    "easy from box 0 moves to box 2 with three day interval",
			box:     0,
			rating:  "easy",
			wantBox: 2,
			wantDue: wantNow.AddDate(0, 0, 3),
		},
		{
			name:    "easy jumps two boxes",
			box:     2,
			rating:  "easy",
			wantBox: 4,
			wantDue: wantNow.AddDate(0, 0, 14),
		},
		{
			name:    "easy caps box at 5",
			box:     4,
			rating:  "easy",
			wantBox: 5,
			wantDue: wantNow.AddDate(0, 0, 30),
		},
		{
			name:    "easy at max box stays 5",
			box:     5,
			rating:  "easy",
			wantBox: 5,
			wantDue: wantNow.AddDate(0, 0, 30),
		},
		{
			name:    "invalid rating returns error",
			box:     2,
			rating:  "unknown",
			wantBox: 2,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotBox, gotDue, err := ScheduleFlashcardReview(tc.box, tc.rating, now)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotBox != tc.wantBox {
				t.Fatalf("box: got %d, want %d", gotBox, tc.wantBox)
			}
			if !gotDue.Equal(tc.wantDue) {
				t.Fatalf("due: got %s, want %s", gotDue, tc.wantDue)
			}
			if gotDue.Location() != time.UTC {
				t.Fatalf("due location: got %s, want UTC", gotDue.Location())
			}
		})
	}
}

func TestFlashcardDedupeKey(t *testing.T) {
	base := FlashcardDedupeKey("Rumus:  Hukum   Newton")
	same := FlashcardDedupeKey("  rumus: hukum newton  ")
	if base != same {
		t.Fatalf("expected normalized fronts to share dedupe key: %q != %q", base, same)
	}
	diff := FlashcardDedupeKey("Rumus: Hukum Ohm")
	if base == diff {
		t.Fatalf("expected different fronts to have different dedupe keys")
	}
	if len(base) != 64 {
		t.Fatalf("expected sha-256 hex length 64, got %d", len(base))
	}
}

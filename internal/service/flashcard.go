package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Flashcard intervals in days, indexed by box (0-5).
var flashcardIntervals = []int{0, 1, 3, 7, 14, 30}

var ErrInvalidFlashcardRating = errors.New("rating flashcard tidak valid")

// FlashcardIntervalDays returns the review interval in days for a box.
func FlashcardIntervalDays(box int) int {
	if box < 0 {
		box = 0
	}
	if box >= len(flashcardIntervals) {
		box = len(flashcardIntervals) - 1
	}
	return flashcardIntervals[box]
}

// ScheduleFlashcardReview computes the next Leitner box and due time (UTC)
// for a rating: again, hard, good, or easy.
func ScheduleFlashcardReview(box int, rating string, now time.Time) (int, time.Time, error) {
	if box < 0 {
		box = 0
	}
	if box > 5 {
		box = 5
	}
	nowUTC := now.UTC()

	switch rating {
	case "again":
		return 0, nowUTC, nil
	case "hard":
		nextBox := box
		if nextBox == 0 {
			nextBox = 1
		}
		days := FlashcardIntervalDays(nextBox)
		if days < 1 {
			days = 1
		}
		return nextBox, nowUTC.AddDate(0, 0, days), nil
	case "good":
		nextBox := box + 1
		if nextBox > 5 {
			nextBox = 5
		}
		return nextBox, nowUTC.AddDate(0, 0, FlashcardIntervalDays(nextBox)), nil
	case "easy":
		nextBox := box + 2
		if nextBox > 5 {
			nextBox = 5
		}
		return nextBox, nowUTC.AddDate(0, 0, FlashcardIntervalDays(nextBox)), nil
	default:
		return box, nowUTC, fmt.Errorf("%w: %s", ErrInvalidFlashcardRating, rating)
	}
}

// NormalizeFlashcardFront canonicalizes a card front for deduplication.
func NormalizeFlashcardFront(frontMD string) string {
	return strings.ToLower(strings.Join(strings.Fields(frontMD), " "))
}

// FlashcardDedupeKey is the SHA-256 hex digest of the normalized front text.
func FlashcardDedupeKey(frontMD string) string {
	sum := sha256.Sum256([]byte(NormalizeFlashcardFront(frontMD)))
	return hex.EncodeToString(sum[:])
}

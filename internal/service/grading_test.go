package service

import (
	"math"
	"testing"

	"nalik/internal/ai"
)

func TestParseNumber(t *testing.T) {
	cases := []struct {
		input   string
		want    float64
		wantErr bool
	}{
		{"3,14", 3.14, false},
		{"3.14", 3.14, false},
		{"1.250,5", 1250.5, false},
		{"1,250.5", 1250.5, false},
		{"-0,005", -0.005, false},
		{"1,5e-3", 0.0015, false},
		{"2,5E3", 2500, false},
		{"2,5 x 10^-3 m/s", 0.0025, false},
		{"9,81 m/s^2", 9.81, false},
		{"", 0, true},
		{"bukan angka", 0, true},
	}

	for _, tc := range cases {
		got, err := ParseNumber(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("ParseNumber(%q) expected error, got %v", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Fatalf("ParseNumber(%q) unexpected error: %v", tc.input, err)
		}
		if math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("ParseNumber(%q) = %v, want %v", tc.input, got, tc.want)
		}
	}
}

func TestGradeMCQ(t *testing.T) {
	idx := 2
	q := ai.GeneratedQuestion{
		Type:          "mcq",
		QuestionMD:    "Berapa $2+2$?",
		Options:       []string{"1", "2", "4", "5"},
		CorrectIndex:  &idx,
		ExplanationMD: "Dua tambah dua adalah empat.",
	}

	ok, score, fb := GradeMCQ(q, 2)
	if !ok || score != 100 || fb != q.ExplanationMD {
		t.Fatalf("expected correct MCQ (true, 100), got (%v, %v, %q)", ok, score, fb)
	}

	ok, score, _ = GradeMCQ(q, 0)
	if ok || score != 0 {
		t.Fatalf("expected wrong MCQ (false, 0), got (%v, %v)", ok, score)
	}
}

func TestGradeCalcLocal(t *testing.T) {
	q := ai.GeneratedQuestion{
		Type: "calc",
		FinalAnswer: &ai.CalcFinalAnswer{
			Value:        9.81,
			Unit:         "m/s^2",
			TolerancePct: 1.0,
		},
	}

	// Exact with Indonesian comma + unit
	ok, score, _, err := GradeCalcLocal(q, "9,81 m/s^2")
	if err != nil || !ok || score != 100 {
		t.Fatalf("expected 9,81 to pass, got ok=%v score=%v err=%v", ok, score, err)
	}

	// Within 1% tolerance (9.81 * 1.005 = 9.859)
	ok, score, _, err = GradeCalcLocal(q, "9,85")
	if err != nil || !ok || score != 100 {
		t.Fatalf("expected 9,85 within 1%% tolerance to pass, got ok=%v score=%v err=%v", ok, score, err)
	}

	// Outside 1% tolerance
	ok, score, _, err = GradeCalcLocal(q, "10,5")
	if err != nil || ok || score != 0 {
		t.Fatalf("expected 10,5 outside tolerance to fail, got ok=%v score=%v err=%v", ok, score, err)
	}
}

package service

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"nalik/internal/ai"
)

var (
	reSciMultiply = regexp.MustCompile(`(?i)^\s*([+-]?[0-9]+(?:[.,][0-9]+)*)\s*(?:[x×*]\s*10\s*\^?\s*([+-]?[0-9]+))`)
	reLeadingNum  = regexp.MustCompile(`(?i)^\s*([+-]?[0-9]+(?:[.,][0-9]+)*(?:e[+-]?[0-9]+)?)`)
)

// ParseNumber parses Indonesian decimal commas (3,14 / 1.250,5), standard dots,
// scientific notation (1,5e-3 or 2,5 x 10^-3), and ignores trailing units.
func ParseNumber(input string) (float64, error) {
	s := strings.TrimSpace(input)
	if s == "" {
		return 0, errors.New("jawaban angka kosong")
	}

	// Check "a x 10^b" / "a * 10^b" form first
	if m := reSciMultiply.FindStringSubmatch(s); len(m) == 3 {
		mantissa, err := normalizeNumberToken(m[1])
		if err != nil {
			return 0, err
		}
		exp, err := strconv.Atoi(m[2])
		if err != nil {
			return 0, errors.New("eksponen notasi ilmiah tidak valid")
		}
		val := mantissa * math.Pow10(exp)
		if math.IsNaN(val) || math.IsInf(val, 0) {
			return 0, errors.New("nilai angka di luar jangkauan")
		}
		return val, nil
	}

	m := reLeadingNum.FindStringSubmatch(s)
	if len(m) < 2 {
		return 0, errors.New("tidak ditemukan angka yang valid")
	}
	return normalizeNumberToken(m[1])
}

func normalizeNumberToken(tok string) (float64, error) {
	// Split scientific 'e'/'E' suffix if present
	mantissa := tok
	expPart := ""
	if idx := strings.IndexAny(tok, "eE"); idx != -1 {
		mantissa = tok[:idx]
		expPart = tok[idx:]
	}

	lastComma := strings.LastIndexByte(mantissa, ',')
	lastDot := strings.LastIndexByte(mantissa, '.')

	switch {
	case lastComma != -1 && lastDot != -1:
		if lastComma > lastDot {
			// Indonesian style: 1.250,5 -> 1250.5
			mantissa = strings.ReplaceAll(mantissa, ".", "")
			mantissa = strings.ReplaceAll(mantissa, ",", ".")
		} else {
			// US style: 1,250.5 -> 1250.5
			mantissa = strings.ReplaceAll(mantissa, ",", "")
		}
	case lastComma != -1:
		// Indonesian decimal comma: 3,14 -> 3.14
		mantissa = strings.ReplaceAll(mantissa, ",", ".")
	}

	val, err := strconv.ParseFloat(mantissa+expPart, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, errors.New("format angka tidak valid")
	}
	return val, nil
}

// CheckNumericTolerance compares actual against expected within tolerancePct (default 1%).
func CheckNumericTolerance(expected, actual, tolerancePct float64) bool {
	if tolerancePct <= 0 {
		tolerancePct = 1.0
	}
	diff := math.Abs(actual - expected)
	if expected == 0 {
		return diff <= tolerancePct/100.0
	}
	allowed := math.Abs(expected)*(tolerancePct/100.0) + 1e-12
	return diff <= allowed
}

// GradeMCQ evaluates a multiple-choice question locally without calling AI.
func GradeMCQ(q ai.GeneratedQuestion, selectedIndex int) (isCorrect bool, score float64, feedbackMD string) {
	if q.CorrectIndex != nil && selectedIndex == *q.CorrectIndex {
		return true, 100, q.ExplanationMD
	}
	return false, 0, q.ExplanationMD
}

// GradeCalcLocal parses the user's final numeric answer and checks it against tolerance.
func GradeCalcLocal(q ai.GeneratedQuestion, userAnswer string) (isCorrect bool, score float64, parsed float64, err error) {
	if q.FinalAnswer == nil {
		return false, 0, 0, errors.New("kunci jawaban hitungan tidak tersedia")
	}
	val, err := ParseNumber(userAnswer)
	if err != nil {
		return false, 0, 0, err
	}
	ok := CheckNumericTolerance(q.FinalAnswer.Value, val, q.FinalAnswer.TolerancePct)
	if ok {
		return true, 100, val, nil
	}
	return false, 0, val, nil
}

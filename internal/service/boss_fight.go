package service

import (
	"math"
	"strings"
)

const (
	DefaultPlayerHP = 100
	ContinueHealHP  = 50
	WrongAnswerDmg  = 20
	EssayPassScore  = 60.0
)

// QuestionWeight returns Boss HP weight for a difficulty label.
func QuestionWeight(difficulty string) int {
	switch strings.ToLower(strings.TrimSpace(difficulty)) {
	case "mudah", "easy":
		return 10
	case "sulit", "hard":
		return 20
	default:
		return 15
	}
}

// ComputeBossHPMax sums the weights of all active (non-reported) questions.
func ComputeBossHPMax(difficulties []string) int {
	total := 0
	for _, d := range difficulties {
		total += QuestionWeight(d)
	}
	return total
}

// AttackName returns the attack label for a question difficulty.
func AttackName(difficulty string) string {
	if QuestionWeight(difficulty) <= 10 {
		return "Basic Attack"
	}
	return "Heavy Strike"
}

// CalculateDamage computes player damage to the Boss for a given question difficulty
// and the new consecutive-correct streak (after incrementing for the current correct answer).
// Starting from the 3rd consecutive correct answer, damage is multiplied by 1.5 (rounded) as CRIT.
func CalculateDamage(difficulty string, newStreak int) (damage int, isCrit bool, attackType string) {
	base := QuestionWeight(difficulty)
	attackType = AttackName(difficulty)
	if newStreak >= 3 {
		return int(math.Round(float64(base) * 1.5)), true, attackType
	}
	return base, false, attackType
}

// IsAnswerCorrect determines whether an attempt counts as a hit on the Boss.
func IsAnswerCorrect(qType string, isCorrect *bool, score float64) bool {
	if qType == "essay" {
		return score >= EssayPassScore
	}
	if isCorrect != nil {
		return *isCorrect
	}
	return score >= EssayPassScore
}

// CombatStepInput represents one answered, non-reported question in chronological order.
type CombatStepInput struct {
	Difficulty string
	Correct    bool
	Score      float64
}

// CombatState holds recomputed combat stats for an exam session.
type CombatState struct {
	BossHPMax    int
	BossHP       int
	PlayerHP     int
	Streak       int
	CorrectCount int
	Score        float64
}

// RecomputeCombatState replays all non-reported attempts to derive Boss HP, Player HP,
// streak, correct count, and average score.
func RecomputeCombatState(activeDifficulties []string, steps []CombatStepInput, healsUsed int) CombatState {
	bossMax := ComputeBossHPMax(activeDifficulties)
	bossHP := bossMax
	playerHP := DefaultPlayerHP
	streak := 0
	correctCount := 0
	var scoreSum float64

	for _, st := range steps {
		scoreSum += st.Score
		if st.Correct {
			correctCount++
			streak++
			dmg, _, _ := CalculateDamage(st.Difficulty, streak)
			bossHP -= dmg
			if bossHP < 0 {
				bossHP = 0
			}
		} else {
			streak = 0
			playerHP -= WrongAnswerDmg
			if playerHP < 0 {
				playerHP = 0
			}
		}
	}

	if healsUsed > 0 && len(steps) > 0 {
		playerHP += healsUsed * ContinueHealHP
		if playerHP > DefaultPlayerHP {
			playerHP = DefaultPlayerHP
		}
	}

	avgScore := 0.0
	if len(steps) > 0 {
		avgScore = math.Round((scoreSum/float64(len(steps)))*100) / 100
	}

	return CombatState{
		BossHPMax:    bossMax,
		BossHP:       bossHP,
		PlayerHP:     playerHP,
		Streak:       streak,
		CorrectCount: correctCount,
		Score:        avgScore,
	}
}

// CalculateBossFightXP computes XP earned on exam submission:
// 20 base + 5 * correctCount + 30 bonus if Boss HP reached 0.
func CalculateBossFightXP(correctCount int, bossHP int) int {
	if correctCount < 0 {
		correctCount = 0
	}
	xp := 20 + 5*correctCount
	if bossHP <= 0 {
		xp += 30
	}
	return xp
}

// LevelInfo describes a course's XP level progress.
type LevelInfo struct {
	TotalXP     int `json:"total_xp"`
	Level       int `json:"level"`
	XPInLevel   int `json:"xp_in_level"`
	XPForNext   int `json:"xp_for_next"`
	ProgressPct int `json:"progress_pct"`
}

// ComputeLevel calculates level from total XP (100 XP per level, starting at Level 1).
func ComputeLevel(totalXP int) LevelInfo {
	if totalXP < 0 {
		totalXP = 0
	}
	const xpPerLevel = 100
	level := 1 + (totalXP / xpPerLevel)
	inLevel := totalXP % xpPerLevel
	return LevelInfo{
		TotalXP:     totalXP,
		Level:       level,
		XPInLevel:   inLevel,
		XPForNext:   xpPerLevel,
		ProgressPct: (inLevel * 100) / xpPerLevel,
	}
}

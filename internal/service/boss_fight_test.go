package service

import "testing"

func TestQuestionWeightAndBossHPMax(t *testing.T) {
	diffs := []string{"mudah", "sedang", "sulit", "mudah"}
	if got := ComputeBossHPMax(diffs); got != 10+15+20+10 {
		t.Fatalf("expected 55, got %d", got)
	}
	if got := QuestionWeight("unknown"); got != 15 {
		t.Fatalf("expected default weight 15, got %d", got)
	}
}

func TestCalculateDamageAndStreakCRIT(t *testing.T) {
	cases := []struct {
		diff       string
		streak     int
		wantDmg    int
		wantCrit   bool
		wantAttack string
	}{
		{"mudah", 1, 10, false, "Basic Attack"},
		{"sedang", 2, 15, false, "Heavy Strike"},
		{"mudah", 3, 15, true, "Basic Attack"},
		{"sedang", 3, 23, true, "Heavy Strike"},
		{"sulit", 4, 30, true, "Heavy Strike"},
	}

	for _, tc := range cases {
		dmg, crit, atk := CalculateDamage(tc.diff, tc.streak)
		if dmg != tc.wantDmg || crit != tc.wantCrit || atk != tc.wantAttack {
			t.Errorf("CalculateDamage(%q, %d) = (%d, %v, %q), want (%d, %v, %q)",
				tc.diff, tc.streak, dmg, crit, atk, tc.wantDmg, tc.wantCrit, tc.wantAttack)
		}
	}
}

func TestRecomputeCombatStateAfterReport(t *testing.T) {
	// Suppose 3 questions: mudah (10), sedang (15), sulit (20).
	// Player answered Q1 right, Q2 wrong (reported!), Q3 right.
	// With Q2 reported and excluded:
	activeDiffs := []string{"mudah", "sulit"}
	steps := []CombatStepInput{
		{Difficulty: "mudah", Correct: true, Score: 100},
		{Difficulty: "sulit", Correct: true, Score: 100},
	}

	state := RecomputeCombatState(activeDiffs, steps, 0)
	if state.BossHPMax != 30 {
		t.Fatalf("expected BossHPMax=30, got %d", state.BossHPMax)
	}
	if state.BossHP != 0 {
		t.Fatalf("expected BossHP=0, got %d", state.BossHP)
	}
	if state.PlayerHP != 100 {
		t.Fatalf("expected PlayerHP=100 after excluding wrong reported question, got %d", state.PlayerHP)
	}
	if state.Streak != 2 {
		t.Fatalf("expected Streak=2, got %d", state.Streak)
	}
	if state.Score != 100 {
		t.Fatalf("expected Score=100, got %v", state.Score)
	}
}

func TestCalculateBossFightXPAndLevel(t *testing.T) {
	if got := CalculateBossFightXP(4, 0); got != 20+20+30 {
		t.Fatalf("expected 70 XP when boss defeated with 4 correct, got %d", got)
	}
	if got := CalculateBossFightXP(4, 15); got != 20+20 {
		t.Fatalf("expected 40 XP when boss alive with 4 correct, got %d", got)
	}

	lvl1 := ComputeLevel(0)
	if lvl1.Level != 1 || lvl1.XPInLevel != 0 || lvl1.ProgressPct != 0 {
		t.Fatalf("unexpected level at 0 XP: %+v", lvl1)
	}
	lvl3 := ComputeLevel(245)
	if lvl3.Level != 3 || lvl3.XPInLevel != 45 || lvl3.ProgressPct != 45 {
		t.Fatalf("unexpected level at 245 XP: %+v", lvl3)
	}
}

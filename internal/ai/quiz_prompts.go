package ai

import (
	"encoding/json"
	"fmt"
	"strings"
)

const QuizPromptVersion = "v1"

type CalcFinalAnswer struct {
	Value        float64 `json:"value"`
	Unit         string  `json:"unit"`
	TolerancePct float64 `json:"tolerance_pct"`
}

type EssayRubricItem struct {
	Point  string `json:"point"`
	Weight int    `json:"weight"`
}

type GeneratedQuestion struct {
	Type          string `json:"type"`
	QuestionMD    string `json:"question_md"`
	Difficulty    string `json:"difficulty"`
	TopicTag      string `json:"topic_tag"`
	ExplanationMD string `json:"explanation_md"`

	// mcq
	Options      []string `json:"options,omitempty"`
	CorrectIndex *int     `json:"correct_index,omitempty"`

	// calc
	FinalAnswer     *CalcFinalAnswer `json:"final_answer,omitempty"`
	SolutionStepsMD string           `json:"solution_steps_md,omitempty"`

	// essay
	ModelAnswerMD string            `json:"model_answer_md,omitempty"`
	Rubric        []EssayRubricItem `json:"rubric,omitempty"`
}

type GeneratedQuiz struct {
	Questions []GeneratedQuestion `json:"questions"`
}

type GradeResult struct {
	Score         float64  `json:"score"`
	FeedbackMD    string   `json:"feedback_md"`
	MissingPoints []string `json:"missing_points"`
}

func BuildQuizPrompts(title, content string, count int, types []string, difficulty string) (string, string) {
	system := systemPromptBase + `
Buatlah soal latihan berdasarkan materi yang diberikan.
Keluarkan HANYA JSON valid dengan struktur:
{
  "questions": [
    {
      "type": "mcq" | "calc" | "essay",
      "question_md": "pertanyaan dalam Markdown + LaTeX",
      "difficulty": "mudah" | "sedang" | "sulit",
      "topic_tag": "sub-topik singkat (2-4 kata)",
      "explanation_md": "pembahasan singkat",
      "options": ["opsi A", "opsi B", "opsi C", "opsi D"],
      "correct_index": 0,
      "final_answer": { "value": 12.5, "unit": "m/s", "tolerance_pct": 1 },
      "solution_steps_md": "langkah perhitungan",
      "model_answer_md": "jawaban model",
      "rubric": [{ "point": "poin penilaian", "weight": 50 }]
    }
  ]
}
Aturan per tipe:
- Untuk "mcq": wajib isi "options" (tepat 4 opsi) dan "correct_index" (0-3).
- Untuk "calc": wajib isi "final_answer" ("value" angka, "unit" string, "tolerance_pct" angka default 1) dan "solution_steps_md".
- Untuk "essay": wajib isi "model_answer_md" dan "rubric" (daftar poin & bobot).`

	prompt := fmt.Sprintf(
		"Judul Materi: %s\nJumlah Soal: %d\nTipe Soal yang Diminta: %s\nTingkat Kesulitan: %s\n\n<MATERI_DATA>\n%s\n</MATERI_DATA>",
		title, count, strings.Join(types, ", "), difficulty, content,
	)
	return system, prompt
}

func ValidateQuizJSON(raw []byte) error {
	var q GeneratedQuiz
	if err := json.Unmarshal(raw, &q); err != nil {
		return err
	}
	if len(q.Questions) == 0 {
		return fmt.Errorf("questions kosong")
	}
	for i, item := range q.Questions {
		if strings.TrimSpace(item.QuestionMD) == "" {
			return fmt.Errorf("questions[%d].question_md kosong", i)
		}
		switch item.Type {
		case "mcq":
			if len(item.Options) != 4 {
				return fmt.Errorf("questions[%d].options harus 4 opsi", i)
			}
			if item.CorrectIndex == nil || *item.CorrectIndex < 0 || *item.CorrectIndex > 3 {
				return fmt.Errorf("questions[%d].correct_index tidak valid", i)
			}
		case "calc":
			if item.FinalAnswer == nil {
				return fmt.Errorf("questions[%d].final_answer kosong", i)
			}
		case "essay":
			if strings.TrimSpace(item.ModelAnswerMD) == "" {
				return fmt.Errorf("questions[%d].model_answer_md kosong", i)
			}
		default:
			return fmt.Errorf("questions[%d].type tidak dikenal: %s", i, item.Type)
		}
	}
	return nil
}

func BuildGradeEssayPrompts(questionMD, modelAnswerMD string, rubric []EssayRubricItem, userAnswer string) (string, string) {
	system := systemPromptBase + `
Nilai jawaban uraian mahasiswa berdasarkan kunci dan rubrik.
Keluarkan HANYA JSON valid:
{
  "score": 0..100,
  "feedback_md": "umpan balik konstruktif dalam Markdown + LaTeX",
  "missing_points": ["poin yang terlewat jika ada"]
}`

	rubricBytes, _ := json.Marshal(rubric)
	prompt := fmt.Sprintf(
		"Pertanyaan:\n%s\n\nJawaban Model:\n%s\n\nRubrik:\n%s\n\nJawaban Pengguna:\n%s",
		questionMD, modelAnswerMD, string(rubricBytes), userAnswer,
	)
	return system, prompt
}

func BuildGradeCalcStepsPrompts(questionMD, solutionStepsMD, expectedValue, userAnswer, userSteps string) (string, string) {
	system := systemPromptBase + `
Periksa langkah pengerjaan soal hitungan mahasiswa.
Keluarkan HANYA JSON valid:
{
  "score": 0..100,
  "feedback_md": "evaluasi langkah pengerjaan dalam Markdown + LaTeX",
  "missing_points": ["kesalahan atau langkah yang terlewat jika ada"]
}`

	prompt := fmt.Sprintf(
		"Pertanyaan:\n%s\n\nKunci Jawaban: %s\nLangkah Kunci:\n%s\n\nJawaban Akhir Pengguna: %s\nLangkah Pengguna:\n%s",
		questionMD, expectedValue, solutionStepsMD, userAnswer, userSteps,
	)
	return system, prompt
}

func ValidateGradeJSON(raw []byte) error {
	var g GradeResult
	if err := json.Unmarshal(raw, &g); err != nil {
		return err
	}
	if g.Score < 0 || g.Score > 100 {
		return fmt.Errorf("score harus antara 0 dan 100")
	}
	if strings.TrimSpace(g.FeedbackMD) == "" {
		return fmt.Errorf("feedback_md kosong")
	}
	if g.MissingPoints == nil {
		return fmt.Errorf("missing_points harus array")
	}
	return nil
}

func BuildChatPrompts(materialTitle, materialText string, history []struct{ Role, Content string }, userMessage string) (string, string) {
	system := systemPromptBase + `
Kamu sedang menjawab pertanyaan seputar materi kuliah tertentu.
Aturan khusus Tanya Jawab:
1. Utamakan menjawab berdasarkan isi materi yang diberikan.
2. Jika jawaban TIDAK terdapat di dalam materi, katakan dengan jelas terlebih dahulu bahwa informasi tersebut tidak ada di materi, lalu jika membantu, boleh tambahkan penjelasan umum dengan label tegas **[di luar materi]**.`

	const maxContextRunes = 30000
	runes := []rune(materialText)
	if len(runes) > maxContextRunes {
		materialText = string(runes[:maxContextRunes]) + "\n...(materi dipotong karena batas panjang)"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Judul Materi: %s\n\n<MATERI_DATA>\n%s\n</MATERI_DATA>\n\n", materialTitle, materialText)
	if len(history) > 0 {
		b.WriteString("Riwayat Percakapan Terakhir:\n")
		for _, msg := range history {
			roleLabel := "Pengguna"
			if msg.Role == "assistant" {
				roleLabel = "Asisten"
			}
			fmt.Fprintf(&b, "- %s: %s\n", roleLabel, msg.Content)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "Pertanyaan Pengguna Sekarang:\n%s", userMessage)
	return system, b.String()
}

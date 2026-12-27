package handlers

import (
	"database/sql"
	"net/http"
	"strings"

	"nalik/internal/auth"
)

type DashboardHandler struct {
	DB *sql.DB
}

func (h *DashboardHandler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())

	var doingCount, todayAttempts int
	_ = h.DB.QueryRow(`
		SELECT COUNT(1)
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE c.user_id = ? AND t.status = 'doing'
	`, user.ID).Scan(&doingCount)

	_ = h.DB.QueryRow(`
		SELECT COUNT(1)
		FROM attempts a
		JOIN questions qs ON qs.id = a.question_id
		JOIN quizzes qz ON qz.id = qs.quiz_id
		JOIN topics t ON t.id = qz.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE c.user_id = ? AND date(a.created_at) = date('now')
	`, user.ID).Scan(&todayAttempts)

	// Course progress (bar chart)
	type CourseProgress struct {
		ID          int64  `json:"id"`
		Name        string `json:"name"`
		Color       string `json:"color"`
		TotalTopics int    `json:"total_topics"`
		DoneTopics  int    `json:"done_topics"`
		Percent     int    `json:"percent"`
	}
	courseProgress := []CourseProgress{}
	cRows, err := h.DB.Query(`
		SELECT c.id, c.name, c.color,
		       COUNT(t.id) AS total_topics,
		       COALESCE(SUM(CASE WHEN t.status = 'done' THEN 1 ELSE 0 END), 0) AS done_topics
		FROM courses c
		LEFT JOIN units u ON u.course_id = c.id
		LEFT JOIN topics t ON t.unit_id = u.id
		WHERE c.user_id = ?
		GROUP BY c.id
		ORDER BY c.position ASC, c.id ASC
	`, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "server_error", "Gagal memuat progres mata kuliah.")
		return
	}
	for cRows.Next() {
		var cp CourseProgress
		if err := cRows.Scan(&cp.ID, &cp.Name, &cp.Color, &cp.TotalTopics, &cp.DoneTopics); err == nil {
			if cp.TotalTopics > 0 {
				cp.Percent = (cp.DoneTopics * 100) / cp.TotalTopics
			}
			courseProgress = append(courseProgress, cp)
		}
	}
	_ = cRows.Close()

	// Course accuracy (donut SVG, max 6)
	type CourseAccuracy struct {
		CourseID      int64  `json:"course_id"`
		CourseName    string `json:"course_name"`
		Color         string `json:"color"`
		TotalAttempts int    `json:"total_attempts"`
		CorrectCount  int    `json:"correct_count"`
		AccuracyPct   int    `json:"accuracy_pct"`
	}
	accuracyList := []CourseAccuracy{}
	aRows, err := h.DB.Query(`
		SELECT c.id, c.name, c.color,
		       COUNT(a.id) AS total_attempts,
		       COALESCE(SUM(CASE WHEN a.is_correct = 1 THEN 1 ELSE 0 END), 0) AS correct_count
		FROM courses c
		JOIN units u ON u.course_id = c.id
		JOIN topics t ON t.unit_id = u.id
		JOIN quizzes qz ON qz.topic_id = t.id
		JOIN questions qs ON qs.quiz_id = qz.id
		JOIN attempts a ON a.question_id = qs.id
		WHERE c.user_id = ? AND a.is_correct IS NOT NULL
		GROUP BY c.id
		ORDER BY total_attempts DESC, c.id ASC
		LIMIT 6
	`, user.ID)
	if err == nil {
		for aRows.Next() {
			var ca CourseAccuracy
			if err := aRows.Scan(&ca.CourseID, &ca.CourseName, &ca.Color, &ca.TotalAttempts, &ca.CorrectCount); err == nil {
				if ca.TotalAttempts > 0 {
					ca.AccuracyPct = (ca.CorrectCount * 100) / ca.TotalAttempts
				}
				accuracyList = append(accuracyList, ca)
			}
		}
		_ = aRows.Close()
	}

	// Recent 3 opened topics
	type RecentTopic struct {
		ID           int64  `json:"id"`
		Name         string `json:"name"`
		Status       string `json:"status"`
		CourseName   string `json:"course_name"`
		CourseColor  string `json:"course_color"`
		LastOpenedAt string `json:"last_opened_at"`
	}
	recentTopics := []RecentTopic{}
	rRows, err := h.DB.Query(`
		SELECT t.id, t.name, t.status, c.name, c.color, t.last_opened_at
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE c.user_id = ? AND t.last_opened_at IS NOT NULL
		ORDER BY t.last_opened_at DESC, t.id DESC
		LIMIT 3
	`, user.ID)
	if err == nil {
		for rRows.Next() {
			var rt RecentTopic
			if err := rRows.Scan(&rt.ID, &rt.Name, &rt.Status, &rt.CourseName, &rt.CourseColor, &rt.LastOpenedAt); err == nil {
				recentTopics = append(recentTopics, rt)
			}
		}
		_ = rRows.Close()
	}

	// Top 3 weak topic_tags
	type WeakTag struct {
		TopicTag      string `json:"topic_tag"`
		WrongCount    int    `json:"wrong_count"`
		TopicCount    int    `json:"topic_count"`
		SampleTopicID int64  `json:"sample_topic_id"`
		CourseID      int64  `json:"course_id"`
	}
	weakTags := []WeakTag{}
	wRows, err := h.DB.Query(`
		SELECT qs.topic_tag, COUNT(a.id) AS wrong_count,
		       COUNT(DISTINCT qz.topic_id) AS topic_count,
		       COALESCE(MIN(qz.topic_id), 0) AS sample_topic_id,
		       MIN(c.id) AS course_id
		FROM attempts a
		JOIN questions qs ON qs.id = a.question_id
		JOIN quizzes qz ON qz.id = qs.quiz_id
		LEFT JOIN topics t ON t.id = qz.topic_id
		LEFT JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = COALESCE(qz.course_id, u.course_id)
		WHERE c.user_id = ? AND qs.reported_at IS NULL AND qs.topic_tag != '' AND (a.is_correct = 0 OR a.score < 60)
		GROUP BY qs.topic_tag
		ORDER BY wrong_count DESC, qs.topic_tag ASC
		LIMIT 3
	`, user.ID)
	if err == nil {
		for wRows.Next() {
			var wt WeakTag
			if err := wRows.Scan(&wt.TopicTag, &wt.WrongCount, &wt.TopicCount, &wt.SampleTopicID, &wt.CourseID); err == nil {
				weakTags = append(weakTags, wt)
			}
		}
		_ = wRows.Close()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user":            user,
		"doing_count":     doingCount,
		"today_attempts":  todayAttempts,
		"course_progress": courseProgress,
		"course_accuracy": accuracyList,
		"recent_topics":   recentTopics,
		"weak_tags":       weakTags,
	})
}

func (h *DashboardHandler) Search(w http.ResponseWriter, r *http.Request) {
	user, _ := auth.UserFromContext(r.Context())
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"results": []any{}})
		return
	}
	like := "%" + strings.ToLower(q) + "%"

	type SearchResult struct {
		Kind     string `json:"kind"`
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		Subtitle string `json:"subtitle"`
		Href     string `json:"href"`
	}
	results := []SearchResult{}

	// Courses
	cRows, err := h.DB.Query(`
		SELECT id, name FROM courses
		WHERE user_id = ? AND LOWER(name) LIKE ?
		ORDER BY position ASC, id ASC LIMIT 5
	`, user.ID, like)
	if err == nil {
		for cRows.Next() {
			var id int64
			var name string
			if cRows.Scan(&id, &name) == nil {
				results = append(results, SearchResult{
					Kind:     "course",
					ID:       id,
					Title:    name,
					Subtitle: "Mata Kuliah",
					Href:     "/course.html",
				})
			}
		}
		_ = cRows.Close()
	}

	// Topics
	tRows, err := h.DB.Query(`
		SELECT t.id, t.name, c.name
		FROM topics t
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE c.user_id = ? AND LOWER(t.name) LIKE ?
		ORDER BY t.id DESC LIMIT 6
	`, user.ID, like)
	if err == nil {
		for tRows.Next() {
			var id int64
			var name, courseName string
			if tRows.Scan(&id, &name, &courseName) == nil {
				results = append(results, SearchResult{
					Kind:     "topic",
					ID:       id,
					Title:    name,
					Subtitle: "Topik · " + courseName,
					Href:     "/topic.html?id=" + itoa64(id),
				})
			}
		}
		_ = tRows.Close()
	}

	// Materials
	mRows, err := h.DB.Query(`
		SELECT m.id, m.title, t.id, t.name
		FROM materials m
		JOIN topics t ON t.id = m.topic_id
		JOIN units u ON u.id = t.unit_id
		JOIN courses c ON c.id = u.course_id
		WHERE c.user_id = ? AND LOWER(m.title) LIKE ?
		ORDER BY m.id DESC LIMIT 6
	`, user.ID, like)
	if err == nil {
		for mRows.Next() {
			var matID, topicID int64
			var matTitle, topicName string
			if mRows.Scan(&matID, &matTitle, &topicID, &topicName) == nil {
				results = append(results, SearchResult{
					Kind:     "material",
					ID:       matID,
					Title:    matTitle,
					Subtitle: "Materi · " + topicName,
					Href:     "/topic.html?id=" + itoa64(topicID),
				})
			}
		}
		_ = mRows.Close()
	}

	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

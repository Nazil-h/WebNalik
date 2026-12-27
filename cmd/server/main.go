package main

import (
	"database/sql"
	"log"
	"net/http"
	"time"

	"nalik/internal/auth"
	"nalik/internal/config"
	"nalik/internal/db"
	"nalik/internal/handlers"
)

func NewRouter(conn *sql.DB, webDir string) http.Handler {
	return NewRouterWithProviders(conn, webDir, handlers.DefaultProviderFactory(&config.Config{}))
}

func NewRouterWithProviders(conn *sql.DB, webDir string, providerFactory handlers.ProviderFactory) http.Handler {
	mux := http.NewServeMux()

	limiter := auth.NewLoginLimiter(5, time.Minute)
	authHandler := &handlers.AuthHandler{
		DB:      conn,
		Limiter: limiter,
	}
	learningHandler := &handlers.LearningHandler{
		DB: conn,
	}
	settingsHandler := &handlers.SettingsHandler{
		DB: conn,
	}
	materialHandler := &handlers.MaterialHandler{
		DB:          conn,
		GetProvider: providerFactory,
	}
	quizHandler := &handlers.QuizHandler{
		DB:          conn,
		GetProvider: providerFactory,
	}
	chatHandler := &handlers.ChatHandler{
		DB:          conn,
		GetProvider: providerFactory,
	}
	dashboardHandler := &handlers.DashboardHandler{
		DB: conn,
	}
	flashcardHandler := &handlers.FlashcardHandler{
		DB:          conn,
		GetProvider: providerFactory,
	}
	bossFightHandler := &handlers.BossFightHandler{
		DB:          conn,
		GetProvider: providerFactory,
	}

	requireAuth := auth.RequireAuth(conn, handlers.UnauthorizedJSON)

	// Public auth routes
	mux.HandleFunc("POST /api/auth/register", authHandler.Register)
	mux.HandleFunc("POST /api/auth/login", authHandler.Login)
	mux.HandleFunc("POST /api/auth/logout", authHandler.Logout)

	// Protected API routes
	protected := func(h http.HandlerFunc) http.Handler {
		return requireAuth(h)
	}

	mux.Handle("GET /api/me", protected(authHandler.Me))

	mux.Handle("GET /api/courses", protected(learningHandler.ListCourses))
	mux.Handle("POST /api/courses", protected(learningHandler.CreateCourse))
	mux.Handle("GET /api/courses/{id}", protected(learningHandler.GetCourse))
	mux.Handle("PATCH /api/courses/{id}", protected(learningHandler.UpdateCourse))
	mux.Handle("DELETE /api/courses/{id}", protected(learningHandler.DeleteCourse))

	mux.Handle("POST /api/courses/{id}/units", protected(learningHandler.CreateUnit))
	mux.Handle("PATCH /api/units/{id}", protected(learningHandler.UpdateUnit))
	mux.Handle("DELETE /api/units/{id}", protected(learningHandler.DeleteUnit))

	mux.Handle("POST /api/units/{id}/topics", protected(learningHandler.CreateTopic))
	mux.Handle("PATCH /api/topics/{id}", protected(learningHandler.UpdateTopic))
	mux.Handle("DELETE /api/topics/{id}", protected(learningHandler.DeleteTopic))
	mux.Handle("POST /api/topics/{id}/status", protected(learningHandler.UpdateTopicStatus))

	mux.Handle("GET /api/topics/{id}", protected(materialHandler.GetTopicDetail))
	mux.Handle("POST /api/topics/{id}/materials", protected(materialHandler.CreateMaterial))
	mux.Handle("DELETE /api/materials/{id}", protected(materialHandler.DeleteMaterial))
	mux.Handle("POST /api/materials/{id}/summary", protected(materialHandler.GenerateSummary))

	mux.Handle("POST /api/materials/{id}/quiz", protected(quizHandler.GenerateQuiz))
	mux.Handle("GET /api/quizzes/{id}", protected(quizHandler.GetQuiz))
	mux.Handle("POST /api/questions/{id}/attempt", protected(quizHandler.SubmitAttempt))
	mux.Handle("GET /api/topics/{id}/attempts", protected(quizHandler.ListTopicAttempts))
	mux.Handle("GET /api/attempts/wrong", protected(quizHandler.ListWrongByTag))

	mux.Handle("POST /api/topics/{id}/flashcards/generate", protected(flashcardHandler.GenerateFlashcards))
	mux.Handle("GET /api/topics/{id}/flashcards", protected(flashcardHandler.ListTopicFlashcards))
	mux.Handle("POST /api/topics/{id}/flashcards", protected(flashcardHandler.CreateFlashcard))
	mux.Handle("PATCH /api/flashcards/{id}", protected(flashcardHandler.UpdateFlashcard))
	mux.Handle("DELETE /api/flashcards/{id}", protected(flashcardHandler.DeleteFlashcard))
	mux.Handle("GET /api/flashcards/due", protected(flashcardHandler.ListDueFlashcards))
	mux.Handle("POST /api/flashcards/{id}/review", protected(flashcardHandler.ReviewFlashcard))
	mux.Handle("GET /api/flashcards/summary", protected(flashcardHandler.GetFlashcardsSummary))

	mux.Handle("POST /api/courses/{id}/exam/start", protected(bossFightHandler.StartExam))
	mux.Handle("POST /api/exams/{id}/answer", protected(bossFightHandler.SubmitExamAnswer))
	mux.Handle("POST /api/exams/{id}/continue", protected(bossFightHandler.ContinueExam))
	mux.Handle("POST /api/exams/{id}/submit", protected(bossFightHandler.SubmitExam))
	mux.Handle("POST /api/questions/{id}/report", protected(bossFightHandler.ReportQuestion))
	mux.Handle("POST /api/exams/{id}/postmortem", protected(bossFightHandler.GeneratePostMortem))
	mux.Handle("GET /api/xp/summary", protected(bossFightHandler.GetXPSummary))

	mux.Handle("GET /api/materials/{id}/chat", protected(chatHandler.ListMessages))
	mux.Handle("POST /api/materials/{id}/chat", protected(chatHandler.SendMessage))
	mux.Handle("DELETE /api/materials/{id}/chat", protected(chatHandler.ClearMessages))

	mux.Handle("GET /api/dashboard", protected(dashboardHandler.GetDashboard))
	mux.Handle("GET /api/search", protected(dashboardHandler.Search))

	mux.Handle("GET /api/settings", protected(settingsHandler.GetSettings))
	mux.Handle("PATCH /api/settings", protected(settingsHandler.UpdateSettings))
	mux.Handle("POST /api/settings/account", protected(settingsHandler.UpdateAccount))
	mux.Handle("DELETE /api/settings/chat", protected(settingsHandler.ClearAllChat))

	// Static frontend files
	mux.Handle("/", http.FileServer(http.Dir(webDir)))

	return mux
}

func main() {
	cfg, err := config.Load(".env")
	if err != nil {
		log.Fatalf("gagal memuat konfigurasi: %v", err)
	}

	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("gagal membuka database: %v", err)
	}
	defer conn.Close()

	router := NewRouterWithProviders(conn, "web", handlers.DefaultProviderFactory(cfg))
	srv := &http.Server{
		Addr:              cfg.ServerAddr,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("Nalik berjalan di http://%s", cfg.ServerAddr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server berhenti: %v", err)
	}
}

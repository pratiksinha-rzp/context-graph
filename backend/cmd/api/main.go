package main

import (
	"log"
	"net/http"

	"github.com/pratiksinha-rzp/context-graph/internal/database"
	"github.com/pratiksinha-rzp/context-graph/internal/handlers"
)

func main() {
	db, err := database.Connect()
	if err != nil {
		log.Fatal("Database connection failed:", err)
	}
	defer db.Close()

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handlers.HealthHandler(db))
	mux.HandleFunc("POST /api/v1/repositories", handlers.CreateRepositoryHandler(db))
	mux.HandleFunc("GET /api/v1/repositories", handlers.ListRepositoriesHandler(db))
	mux.HandleFunc("GET /api/v1/repositories/{id}", handlers.GetRepositoryHandler(db))

	mux.HandleFunc(
		"GET /api/v1/repositories/{id}/entities",
		handlers.SearchEntitiesHandler(db),
	)

	mux.HandleFunc(
		"GET /api/v1/repositories/{id}/entities/{entity_id}",
		handlers.GetEntityDetailsHandler(db),
	)
	mux.HandleFunc(
		"GET /api/v1/repositories/{id}/graph/dependencies",
		handlers.GetEntityDependenciesHandler(db),
	)

	mux.HandleFunc(
		"GET /api/v1/repositories/{id}/entities/{entity_id}/callers",
		handlers.GetEntityCallersHandler(db),
	)

	mux.HandleFunc(
		"GET /api/v1/repositories/{id}/entities/{entity_id}/source",
		handlers.GetEntitySourceCodeHandler(db),
	)

	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	log.Println("Context Graph API running on :8080")

	if err := server.ListenAndServe(); err != nil {
		log.Fatal("Server error:", err)
	}
}

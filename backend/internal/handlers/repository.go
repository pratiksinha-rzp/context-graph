package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/models"
	"github.com/pratiksinha-rzp/context-graph/internal/repositories"
)

// CreateRepositoryHandler handles POST /api/v1/repositories
func CreateRepositoryHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req models.Repository

		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid JSON request", http.StatusBadRequest)
			return
		}

		if req.Provider == "" ||
			req.ExternalID == "" ||
			req.FullName == "" ||
			req.URL == "" {
			http.Error(w, "Missing required fields", http.StatusBadRequest)
			return
		}

		repo, err := repositories.CreateRepository(
			r.Context(),
			db,
			req,
		)

		if err != nil {
			http.Error(w, "Failed to create repository", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)

		json.NewEncoder(w).Encode(repo)
	}
}

// GetRepositoryHandler handles GET /api/v1/repositories/{id}
func GetRepositoryHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")

		if id == "" {
			http.Error(w, "Repository ID is required", http.StatusBadRequest)
			return
		}

		repo, err := repositories.GetRepositoryByID(
			r.Context(),
			db,
			id,
		)

		if err != nil {
			http.Error(w, "Repository not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(repo)
	}
}

// ListRepositoriesHandler handles GET /api/v1/repositories
func ListRepositoriesHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		repos, err := repositories.ListRepositories(
			r.Context(),
			db,
		)

		if err != nil {
			http.Error(w, "Failed to fetch repositories", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")

		json.NewEncoder(w).Encode(repos)
	}
}

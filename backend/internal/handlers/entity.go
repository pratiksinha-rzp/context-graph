package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/repositories"
)

// SearchEntitiesHandler handles GET /api/v1/repositories/{id}/entities
func SearchEntitiesHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		repositoryID := r.PathValue("id")
		searchQuery := strings.TrimSpace(r.URL.Query().Get("query"))

		if repositoryID == "" {
			http.Error(w, "Repository ID is required", http.StatusBadRequest)
			return
		}

		if searchQuery == "" {
			http.Error(w, "Search query is required", http.StatusBadRequest)
			return
		}

		if len(searchQuery) > 200 {
			http.Error(w, "Search query must not exceed 200 characters", http.StatusBadRequest)
			return
		}

		limit := repositories.DefaultEntitySearchLimit

		if limitParam := r.URL.Query().Get("limit"); limitParam != "" {
			parsedLimit, err := strconv.Atoi(limitParam)
			if err != nil ||
				parsedLimit < 1 ||
				parsedLimit > repositories.MaxEntitySearchLimit {
				http.Error(
					w,
					"Limit must be between 1 and 100",
					http.StatusBadRequest,
				)
				return
			}

			limit = parsedLimit
		}

		result, err := repositories.SearchEntities(
			r.Context(),
			db,
			repositoryID,
			searchQuery,
			limit,
		)

		if err != nil {
			http.Error(w, "Failed to search entities", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}

// GetEntityDetailsHandler handles
// GET /api/v1/repositories/{id}/entities/{entity_id}
func GetEntityDetailsHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		repositoryID := r.PathValue("id")
		entityID := r.PathValue("entity_id")

		if repositoryID == "" || entityID == "" {
			http.Error(
				w,
				"Repository ID and Entity ID are required",
				http.StatusBadRequest,
			)
			return
		}

		entity, err := repositories.GetEntityByID(
			r.Context(),
			db,
			repositoryID,
			entityID,
		)

		if err != nil {
			if errors.Is(err, repositories.ErrEntityNotFound) {
				http.Error(w, "Entity not found", http.StatusNotFound)
				return
			}

			http.Error(
				w,
				"Failed to retrieve entity details",
				http.StatusInternalServerError,
			)
			return
		}

		w.Header().Set("Content-Type", "application/json")

		if err := json.NewEncoder(w).Encode(entity); err != nil {
			return
		}
	}
}

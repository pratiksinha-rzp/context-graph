package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/repositories"
)

func GetEntityDependenciesHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		repositoryID := r.PathValue("id")
		entityID := r.URL.Query().Get("entity_id")

		if repositoryID == "" || entityID == "" {
			http.Error(
				w,
				"Repository ID and entity_id are required",
				http.StatusBadRequest,
			)
			return
		}

		// Default traversal depth is 2.
		maxDepth := repositories.DefaultGraphDepth

		if depthParam := r.URL.Query().Get("max_depth"); depthParam != "" {
			parsedDepth, err := strconv.Atoi(depthParam)
			if err != nil {
				http.Error(w, "max_depth must be a valid integer", http.StatusBadRequest)
				return
			}

			if parsedDepth < 1 || parsedDepth > repositories.MaxGraphDepth {
				http.Error(w, "max_depth must be between 1 and 5", http.StatusBadRequest)
				return
			}

			maxDepth = parsedDepth
		}

		// External dependencies are included by default.
		includeExternal := true

		if externalParam := r.URL.Query().Get("include_external"); externalParam != "" {
			parsedExternal, err := strconv.ParseBool(externalParam)
			if err != nil {
				http.Error(w, "include_external must be true or false", http.StatusBadRequest)
				return
			}

			includeExternal = parsedExternal
		}

		result, err := repositories.GetEntityDependencyTree(
			r.Context(),
			db,
			repositoryID,
			entityID,
			maxDepth,
			includeExternal,
		)

		if err != nil {
			if errors.Is(err, repositories.ErrEntityNotFound) {
				http.Error(w, "Entity not found in repository", http.StatusNotFound)
				return
			}

			if errors.Is(err, repositories.ErrInvalidMaxDepth) {
				http.Error(w, "max_depth must be between 1 and 5", http.StatusBadRequest)
				return
			}

			http.Error(
				w,
				"Failed to fetch entity dependencies",
				http.StatusInternalServerError,
			)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}

// GetEntityCallersHandler returns internal entities that call the selected entity.
func GetEntityCallersHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		repositoryID := r.PathValue("id")
		entityID := r.PathValue("entity_id")

		if repositoryID == "" || entityID == "" {
			http.Error(
				w,
				"Repository ID and entity_id are required",
				http.StatusBadRequest,
			)
			return
		}

		result, err := repositories.GetEntityCallers(
			r.Context(),
			db,
			repositoryID,
			entityID,
		)

		if err != nil {
			if errors.Is(err, repositories.ErrEntityNotFound) {
				http.Error(w, "Entity not found in repository", http.StatusNotFound)
				return
			}

			http.Error(
				w,
				"Failed to fetch entity callers",
				http.StatusInternalServerError,
			)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	}
}

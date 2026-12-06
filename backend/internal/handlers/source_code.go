package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/repositories"
)

func GetEntitySourceCodeHandler(db *pgxpool.Pool) http.HandlerFunc {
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

		source, err := repositories.GetEntitySourceCode(
			r.Context(),
			db,
			repositoryID,
			entityID,
		)

		if err != nil {
			if errors.Is(err, repositories.ErrEntityNotFound) {
				http.Error(w, "Entity source code not found", http.StatusNotFound)
				return
			}

			http.Error(
				w,
				"Failed to retrieve entity source code",
				http.StatusInternalServerError,
			)
			return
		}

		w.Header().Set("Content-Type", "application/json")

		if err := json.NewEncoder(w).Encode(source); err != nil {
			return
		}
	}
}

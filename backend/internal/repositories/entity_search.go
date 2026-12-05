package repositories

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const DefaultEntitySearchLimit = 20
const MaxEntitySearchLimit = 100

type EntitySearchResult struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	EntityType string `json:"entity_type"`
	FilePath   string `json:"file_path"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
}

type EntitySearchResponse struct {
	Entities []EntitySearchResult `json:"entities"`
	Total    int64                `json:"total"`
}

func SearchEntities(
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryID string,
	searchQuery string,
	limit int,
) (*EntitySearchResponse, error) {
	searchQuery = strings.TrimSpace(searchQuery)

	if searchQuery == "" {
		return nil, fmt.Errorf("search query cannot be empty")
	}

	if limit < 1 || limit > MaxEntitySearchLimit {
		return nil, fmt.Errorf(
			"limit must be between 1 and %d",
			MaxEntitySearchLimit,
		)
	}

	result := &EntitySearchResponse{
		Entities: []EntitySearchResult{},
	}

	query := `
		SELECT
			e.id::text,
			e.name,
			e.entity_type,
			COALESCE(e.properties->>'file_path', ''),
			COALESCE((e.properties->>'start_line')::int, 0),
			COALESCE((e.properties->>'end_line')::int, 0),
			COUNT(*) OVER() AS total
		FROM entities e
		JOIN repositories repo
			ON repo.full_name = e.properties->>'repository'
		WHERE repo.id = $1
		  AND e.entity_type NOT LIKE 'external_%'
		  AND (
			STRPOS(LOWER(e.name), LOWER($2)) > 0
			OR STRPOS(LOWER(e.normalized_name), LOWER($2)) > 0
		  )
		ORDER BY e.name
		LIMIT $3
	`

	rows, err := db.Query(ctx, query, repositoryID, searchQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to search entities: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var entity EntitySearchResult

		err := rows.Scan(
			&entity.ID,
			&entity.Name,
			&entity.EntityType,
			&entity.FilePath,
			&entity.StartLine,
			&entity.EndLine,
			&result.Total,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan entity search result: %w", err)
		}

		result.Entities = append(result.Entities, entity)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating entity search results: %w", err)
	}

	return result, nil
}

// Keep pgx referenced for future repository-level not-found handling.
var _ = pgx.ErrNoRows

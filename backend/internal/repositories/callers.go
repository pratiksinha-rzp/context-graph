package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EntityCaller struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	EntityType string          `json:"entity_type"`
	FilePath   string          `json:"file_path"`
	CallSites  []GraphCallSite `json:"call_sites"`
}

type EntityCallers struct {
	Entity  GraphEntity    `json:"entity"`
	Callers []EntityCaller `json:"callers"`
}

// GetEntityCallers retrieves internal functions and methods
// that call the specified entity within the requested repository.
func GetEntityCallers(
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryID string,
	entityID string,
) (*EntityCallers, error) {
	result := &EntityCallers{
		Callers: []EntityCaller{},
	}

	var repositoryName string

	// Verify that the target entity belongs to the repository.
	err := db.QueryRow(ctx, `
		SELECT
			e.id::text,
			e.name,
			e.entity_type,
			repo.full_name
		FROM entities e
		JOIN repositories repo
			ON repo.full_name = e.properties->>'repository'
		WHERE repo.id = $1
		  AND e.id = $2
		  AND e.entity_type NOT LIKE 'external_%'
	`,
		repositoryID,
		entityID,
	).Scan(
		&result.Entity.ID,
		&result.Entity.Name,
		&result.Entity.EntityType,
		&repositoryName,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf(
				"%w: %s",
				ErrEntityNotFound,
				entityID,
			)
		}

		return nil, fmt.Errorf(
			"failed to fetch target entity: %w",
			err,
		)
	}

	// Find entities whose calls relationships point to the target.
	rows, err := db.Query(ctx, `
		SELECT
			caller.id::text,
			caller.name,
			caller.entity_type,
			COALESCE(caller.properties->>'file_path', ''),
			COALESCE(
				relationship.properties->'call_sites',
				'[]'::jsonb
			)
		FROM relationships relationship
		JOIN entities caller
			ON caller.id = relationship.source_entity_id
		WHERE relationship.target_entity_id = $1
		  AND relationship.relation_type = 'calls'
		  AND caller.entity_type NOT LIKE 'external_%'
		  AND caller.properties->>'repository' = $2
		ORDER BY caller.name
	`,
		entityID,
		repositoryName,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"failed to fetch entity callers: %w",
			err,
		)
	}
	defer rows.Close()

	for rows.Next() {
		var caller EntityCaller
		var callSitesJSON []byte

		if err := rows.Scan(
			&caller.ID,
			&caller.Name,
			&caller.EntityType,
			&caller.FilePath,
			&callSitesJSON,
		); err != nil {
			return nil, fmt.Errorf(
				"failed to scan entity caller: %w",
				err,
			)
		}

		caller.CallSites = []GraphCallSite{}

		if err := json.Unmarshal(
			callSitesJSON,
			&caller.CallSites,
		); err != nil {
			return nil, fmt.Errorf(
				"failed to decode caller call sites: %w",
				err,
			)
		}

		result.Callers = append(result.Callers, caller)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"error iterating entity callers: %w",
			err,
		)
	}

	return result, nil
}

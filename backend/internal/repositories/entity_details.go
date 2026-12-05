package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EntityDetails struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	EntityType  string          `json:"entity_type"`
	Description *string         `json:"description,omitempty"`
	Repository  string          `json:"repository"`
	FilePath    string          `json:"file_path"`
	PackageName string          `json:"package_name"`
	Receiver    string          `json:"receiver,omitempty"`
	Signature   string          `json:"signature,omitempty"`
	StartLine   int             `json:"start_line"`
	EndLine     int             `json:"end_line"`
	StartOffset int             `json:"start_offset"`
	EndOffset   int             `json:"end_offset"`
	Properties  json.RawMessage `json:"properties"`
}

// GetEntityByID retrieves an entity only if it belongs to the requested repository.
func GetEntityByID(
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryID string,
	entityID string,
) (*EntityDetails, error) {
	var entity EntityDetails

	err := db.QueryRow(ctx, `
		SELECT
			e.id::text,
			e.name,
			e.entity_type,
			e.description,
			COALESCE(e.properties->>'repository', ''),
			COALESCE(e.properties->>'file_path', ''),
			COALESCE(e.properties->>'package_name', ''),
			COALESCE(e.properties->>'receiver', ''),
			COALESCE(e.properties->>'signature', ''),
			COALESCE((e.properties->>'start_line')::int, 0),
			COALESCE((e.properties->>'end_line')::int, 0),
			COALESCE((e.properties->>'start_offset')::int, 0),
			COALESCE((e.properties->>'end_offset')::int, 0),
			e.properties
		FROM entities e
		JOIN repositories repo
			ON repo.full_name = e.properties->>'repository'
		WHERE repo.id = $1
			AND e.id = $2
			AND e.entity_type NOT LIKE 'external_%'
	`, repositoryID, entityID).Scan(
		&entity.ID,
		&entity.Name,
		&entity.EntityType,
		&entity.Description,
		&entity.Repository,
		&entity.FilePath,
		&entity.PackageName,
		&entity.Receiver,
		&entity.Signature,
		&entity.StartLine,
		&entity.EndLine,
		&entity.StartOffset,
		&entity.EndOffset,
		&entity.Properties,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrEntityNotFound
		}

		return nil, fmt.Errorf("failed to retrieve entity details: %w", err)
	}

	return &entity, nil
}

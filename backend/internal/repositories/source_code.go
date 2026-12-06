package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EntitySourceCode struct {
	EntityID    string `json:"entity_id"`
	EntityName  string `json:"entity_name"`
	EntityType  string `json:"entity_type"`
	FilePath    string `json:"file_path"`
	SourceCode  string `json:"source_code"`
	StartLine   int    `json:"start_line"`
	EndLine     int    `json:"end_line"`
	StartOffset int    `json:"start_offset"`
	EndOffset   int    `json:"end_offset"`
}

func GetEntitySourceCode(
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryID string,
	entityID string,
) (*EntitySourceCode, error) {
	var source EntitySourceCode

	err := db.QueryRow(ctx, `
		SELECT
			e.id::text,
			e.name,
			e.entity_type,
			COALESCE(e.properties->>'file_path', ''),
			c.content,
			COALESCE((e.properties->>'start_line')::int, 0),
			COALESCE((e.properties->>'end_line')::int, 0),
			COALESCE((e.properties->>'start_offset')::int, 0),
			COALESCE((e.properties->>'end_offset')::int, 0)
		FROM entities e
		JOIN repositories repo
			ON repo.full_name = e.properties->>'repository'
		JOIN entity_mentions em
			ON em.entity_id = e.id
		JOIN chunks c
			ON c.id = em.chunk_id
		JOIN documents d
			ON d.id = c.document_id
			AND d.repository_id = repo.id
		WHERE repo.id = $1
			AND e.id = $2
			AND e.entity_type NOT LIKE 'external_%'
		ORDER BY c.created_at DESC
		LIMIT 1
	`, repositoryID, entityID).Scan(
		&source.EntityID,
		&source.EntityName,
		&source.EntityType,
		&source.FilePath,
		&source.SourceCode,
		&source.StartLine,
		&source.EndLine,
		&source.StartOffset,
		&source.EndOffset,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrEntityNotFound
		}

		return nil, fmt.Errorf("failed to retrieve entity source code: %w", err)
	}

	return &source, nil
}

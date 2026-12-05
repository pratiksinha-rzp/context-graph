package repositories

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/models"
)

// UpsertDocument inserts a new document or updates an existing one.
func UpsertDocument(
	ctx context.Context,
	db *pgxpool.Pool,
	doc models.Document,
) (*models.Document, error) {

	query := `
		INSERT INTO documents (
			repository_id,
			source_provider,
			source_type,
			external_id,
			title,
			url,
			body,
			content_hash,
			author_login,
			source_created_at,
			source_updated_at,
			metadata
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10, $11, $12
		)
		ON CONFLICT (source_provider, source_type, external_id)
		DO UPDATE SET
			repository_id = EXCLUDED.repository_id,
			title = EXCLUDED.title,
			url = EXCLUDED.url,
			body = EXCLUDED.body,
			content_hash = EXCLUDED.content_hash,
			metadata = EXCLUDED.metadata,
			updated_at = NOW()
		RETURNING
			id,
			repository_id,
			source_provider,
			source_type,
			external_id,
			title,
			url,
			body,
			content_hash,
			author_login,
			source_created_at,
			source_updated_at,
			metadata,
			created_at,
			updated_at
	`

	var savedDoc models.Document

	err := db.QueryRow(
		ctx,
		query,
		doc.RepositoryID,
		doc.SourceProvider,
		doc.SourceType,
		doc.ExternalID,
		doc.Title,
		doc.URL,
		doc.Body,
		doc.ContentHash,
		doc.AuthorLogin,
		doc.SourceCreatedAt,
		doc.SourceUpdatedAt,
		doc.Metadata,
	).Scan(
		&savedDoc.ID,
		&savedDoc.RepositoryID,
		&savedDoc.SourceProvider,
		&savedDoc.SourceType,
		&savedDoc.ExternalID,
		&savedDoc.Title,
		&savedDoc.URL,
		&savedDoc.Body,
		&savedDoc.ContentHash,
		&savedDoc.AuthorLogin,
		&savedDoc.SourceCreatedAt,
		&savedDoc.SourceUpdatedAt,
		&savedDoc.Metadata,
		&savedDoc.CreatedAt,
		&savedDoc.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to upsert document: %w", err)
	}

	return &savedDoc, nil
}

// GetDocumentByExternalID fetches a document using its source identity.
func GetDocumentByExternalID(
	ctx context.Context,
	db *pgxpool.Pool,
	sourceProvider string,
	sourceType string,
	externalID string,
) (*models.Document, error) {

	query := `
		SELECT id, content_hash
		FROM documents
		WHERE source_provider = $1
		  AND source_type = $2
		  AND external_id = $3
	`

	var doc models.Document

	err := db.QueryRow(
		ctx,
		query,
		sourceProvider,
		sourceType,
		externalID,
	).Scan(
		&doc.ID,
		&doc.ContentHash,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to fetch document: %w", err)
	}

	return &doc, nil
}

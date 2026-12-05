package repositories

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/parser"
)

type symbolProperties struct {
	Repository  string `json:"repository"`
	FilePath    string `json:"file_path"`
	PackageName string `json:"package_name"`
	Receiver    string `json:"receiver,omitempty"`
	Signature   string `json:"signature,omitempty"`
	StartLine   int    `json:"start_line"`
	EndLine     int    `json:"end_line"`
	StartOffset int    `json:"start_offset"`
	EndOffset   int    `json:"end_offset"`
}

// PersistParsedGoFile saves a parsed Go file's chunk, entities and mentions.
// All database operations are performed in a single transaction.
func PersistParsedGoFile(
	ctx context.Context,
	db *pgxpool.Pool,
	documentID string,
	fileContent string,
	filePath string,
	repositoryName string,
	parsed *parser.ParsedFile,
) error {
	if parsed == nil {
		return fmt.Errorf("parsed file cannot be nil")
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	// Store one source chunk per Go file.
	chunkMetadata, err := json.Marshal(map[string]interface{}{
		"file_path":  filePath,
		"repository": repositoryName,
		"language":   "go",
		"package":    parsed.PackageName,
	})
	if err != nil {
		return fmt.Errorf("failed to marshal chunk metadata: %w", err)
	}

	var chunkID string

	err = tx.QueryRow(ctx, `
		INSERT INTO chunks (
			document_id,
			chunk_index,
			content,
			metadata
		)
		VALUES ($1, 0, $2, $3::jsonb)
		ON CONFLICT (document_id, chunk_index)
		DO UPDATE SET
			content = EXCLUDED.content,
			metadata = EXCLUDED.metadata
		RETURNING id
	`, documentID, fileContent, string(chunkMetadata)).Scan(&chunkID)

	if err != nil {
		return fmt.Errorf("failed to upsert chunk: %w", err)
	}

	// Remove old mentions before inserting the latest parsed symbols.
	// This makes repeated ingestion idempotent.
	_, err = tx.Exec(ctx, `
		DELETE FROM entity_mentions
		WHERE chunk_id = $1
	`, chunkID)

	if err != nil {
		return fmt.Errorf("failed to delete existing mentions: %w", err)
	}

	// Extract and persist entities for every symbol.
	for _, symbol := range parsed.Symbols {
		displayName := symbol.Name

		if symbol.Receiver != "" {
			displayName = symbol.Receiver + "." + symbol.Name
		}

		identity := strings.Join([]string{
			repositoryName,
			filePath,
			parsed.PackageName,
			symbol.Kind,
			symbol.Receiver,
			symbol.Name,
		}, ":")

		normalizedName := buildNormalizedName(identity)

		properties := symbolProperties{
			Repository:  repositoryName,
			FilePath:    filePath,
			PackageName: parsed.PackageName,
			Receiver:    symbol.Receiver,
			Signature:   symbol.Signature,
			StartLine:   symbol.StartLine,
			EndLine:     symbol.EndLine,
			StartOffset: symbol.StartOffset,
			EndOffset:   symbol.EndOffset,
		}

		propertiesJSON, err := json.Marshal(properties)
		if err != nil {
			return fmt.Errorf(
				"failed to marshal properties for symbol %s: %w",
				symbol.Name,
				err,
			)
		}

		var entityID string

		err = tx.QueryRow(ctx, `
			INSERT INTO entities (
				entity_type,
				name,
				normalized_name,
				description,
				properties
			)
			VALUES ($1, $2, $3, $4, $5::jsonb)
			ON CONFLICT (entity_type, normalized_name)
			DO UPDATE SET
				name = EXCLUDED.name,
				description = EXCLUDED.description,
				properties = EXCLUDED.properties,
				updated_at = NOW()
			RETURNING id
		`,
			symbol.Kind,
			displayName,
			normalizedName,
			symbol.Signature,
			string(propertiesJSON),
		).Scan(&entityID)

		if err != nil {
			return fmt.Errorf(
				"failed to upsert entity %s: %w",
				symbol.Name,
				err,
			)
		}

		// Link the entity to its original source declaration.
		_, err = tx.Exec(ctx, `
			INSERT INTO entity_mentions (
				entity_id,
				chunk_id,
				mention_text,
				start_offset,
				end_offset,
				confidence
			)
			VALUES ($1, $2, $3, $4, $5, $6)
		`,
			entityID,
			chunkID,
			symbol.Name,
			symbol.StartOffset,
			symbol.EndOffset,
			1.0,
		)

		if err != nil {
			return fmt.Errorf(
				"failed to insert mention for symbol %s: %w",
				symbol.Name,
				err,
			)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}

	return nil
}

// buildNormalizedName creates a stable, repository-scoped entity identity.
// The hash prevents collisions when long file paths are involved.
func buildNormalizedName(identity string) string {
	hash := sha256.Sum256([]byte(identity))
	hashString := hex.EncodeToString(hash[:])

	prefix := strings.ToLower(identity)
	maxPrefixLength := 430

	if len(prefix) > maxPrefixLength {
		prefix = prefix[:maxPrefixLength]
	}

	return fmt.Sprintf("%s:%s", prefix, hashString)
}

// Keep time imported for future persistence extensions.
var _ = time.Time{}

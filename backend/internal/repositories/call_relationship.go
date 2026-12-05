package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/parser"
)

type CallRelationshipResult struct {
	RelationshipsCreated int
	CallSitesPersisted   int
	SkippedCalls         int
}

type entityLookup struct {
	ID         string
	EntityType string
	FilePath   string
	Name       string
	Receiver   string
}

type callRelationshipKey struct {
	SourceID string
	TargetID string
}

type callSite struct {
	SourceFile     string `json:"source_file"`
	TargetFile     string `json:"target_file"`
	Line           int    `json:"line"`
	StartOffset    int    `json:"start_offset"`
	EndOffset      int    `json:"end_offset"`
	ResolutionType string `json:"resolution_type"`
}

type callRelationshipProperties struct {
	CallSites []callSite `json:"call_sites"`
}

// PersistCallRelationships replaces the repository's confirmed internal
// and external call relationships using the latest resolved call data.
func PersistCallRelationships(
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryName string,
	calls []parser.ResolvedCall,
) (*CallRelationshipResult, error) {
	result := &CallRelationshipResult{}

	rows, err := db.Query(ctx, `
		SELECT
			id,
			entity_type,
			properties->>'file_path',
			name,
			COALESCE(properties->>'receiver', '')
		FROM entities
		WHERE properties->>'repository' = $1
	`, repositoryName)
	if err != nil {
		return nil, fmt.Errorf("failed to load entities: %w", err)
	}

	entities := make(map[string]string)

	for rows.Next() {
		var entity entityLookup

		if err := rows.Scan(
			&entity.ID,
			&entity.EntityType,
			&entity.FilePath,
			&entity.Name,
			&entity.Receiver,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("failed to scan entity: %w", err)
		}

		key := makeEntityKey(
			entity.EntityType,
			entity.FilePath,
			entity.Name,
			entity.Receiver,
		)

		entities[key] = entity.ID
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("failed while reading entities: %w", err)
	}
	rows.Close()

	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback(ctx)

	aggregated := make(map[callRelationshipKey][]callSite)

	for _, call := range calls {
		var sourceType, sourceName, sourceReceiver string
		var targetType, targetName, targetReceiver string
		var targetID string

		// Resolve the caller inside our repository.
		if call.CallerReceiver != "" {
			sourceType = "method"
			sourceReceiver = call.CallerReceiver
			sourceName = sourceReceiver + "." + call.CallerName
		} else {
			sourceType = "function"
			sourceName = call.CallerName
		}

		sourceKey := makeEntityKey(
			sourceType,
			call.SourceFilePath,
			sourceName,
			sourceReceiver,
		)

		sourceID, sourceExists := entities[sourceKey]
		if !sourceExists {
			result.SkippedCalls++
			continue
		}

		switch call.CallType {
		case parser.CallTypeInternalFunction, parser.CallTypeInternalMethod:

			if call.CallType == parser.CallTypeInternalMethod {
				targetType = "method"
				targetReceiver = call.ReceiverType
				targetName = targetReceiver + "." + call.CalleeName
			} else {
				targetType = "function"
				targetName = call.CalleeName
			}

			targetKey := makeEntityKey(
				targetType,
				call.TargetFilePath,
				targetName,
				targetReceiver,
			)

			var targetExists bool
			targetID, targetExists = entities[targetKey]

			if !targetExists {
				result.SkippedCalls++
				continue
			}

		case parser.CallTypeExternalPackage:

			if call.ExternalImportPath == "" || call.CalleeName == "" {
				result.SkippedCalls++
				continue
			}

			var entityType, displayName, identity string

			if call.ReceiverType != "" {
				// Example: pgxpool.Pool.Exec
				entityType = "external_method"
				displayName = call.ReceiverType + "." + call.CalleeName

				identity = strings.Join([]string{
					call.ExternalImportPath,
					"method",
					call.ReceiverType,
					call.CalleeName,
				}, ":")
			} else {
				// Example: fmt.Println
				entityType = "external_function"

				packageName := call.Receiver
				if packageName == "" {
					packageName = call.ExternalImportPath
				}

				displayName = packageName + "." + call.CalleeName

				identity = strings.Join([]string{
					call.ExternalImportPath,
					"function",
					call.CalleeName,
				}, ":")
			}

			normalizedName := buildNormalizedName(identity)

			properties, err := json.Marshal(map[string]string{
				"external_import_path": call.ExternalImportPath,
				"receiver_type":        call.ReceiverType,
				"package_alias":        call.Receiver,
			})
			if err != nil {
				return nil, fmt.Errorf(
					"failed to marshal external entity properties: %w",
					err,
				)
			}

			// Reuse an existing external entity without overwriting
			// metadata that may have been recorded by another repository.
			err = tx.QueryRow(ctx, `
				INSERT INTO entities (
					entity_type,
					name,
					normalized_name,
					properties
				)
				VALUES ($1, $2, $3, $4::jsonb)
				ON CONFLICT (entity_type, normalized_name)
				DO UPDATE SET updated_at = NOW()
				RETURNING id
			`,
				entityType,
				displayName,
				normalizedName,
				string(properties),
			).Scan(&targetID)

			if err != nil {
				return nil, fmt.Errorf(
					"failed to upsert external entity %s: %w",
					displayName,
					err,
				)
			}

		default:
			// Potential methods and unresolved calls are not persisted.
			continue
		}

		if sourceID == targetID {
			result.SkippedCalls++
			continue
		}

		key := callRelationshipKey{
			SourceID: sourceID,
			TargetID: targetID,
		}

		aggregated[key] = append(aggregated[key], callSite{
			SourceFile:     call.SourceFilePath,
			TargetFile:     call.TargetFilePath,
			Line:           call.StartLine,
			StartOffset:    call.StartOffset,
			EndOffset:      call.EndOffset,
			ResolutionType: call.CallType,
		})

		result.CallSitesPersisted++
	}

	// Replace existing call relationships originating from this repository.
	_, err = tx.Exec(ctx, `
		DELETE FROM relationships r
		USING entities e
		WHERE r.source_entity_id = e.id
		  AND r.relation_type = 'calls'
		  AND e.properties->>'repository' = $1
	`, repositoryName)
	if err != nil {
		return nil, fmt.Errorf("failed to replace old call relationships: %w", err)
	}

	for key, sites := range aggregated {
		properties, err := json.Marshal(callRelationshipProperties{
			CallSites: sites,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to marshal call sites: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO relationships (
				source_entity_id,
				target_entity_id,
				relation_type,
				confidence,
				properties
			)
			VALUES ($1, $2, 'calls', 1.0, $3)
		`, key.SourceID, key.TargetID, properties)
		if err != nil {
			return nil, fmt.Errorf("failed to insert call relationship: %w", err)
		}

		result.RelationshipsCreated++
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit call relationships: %w", err)
	}

	return result, nil
}

func makeEntityKey(entityType, filePath, name, receiver string) string {
	return entityType + "|" + filePath + "|" + name + "|" + receiver
}

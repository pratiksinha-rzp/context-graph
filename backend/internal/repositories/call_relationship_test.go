package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/parser"
)

func insertCallRelationshipTestEntity(
	t *testing.T,
	db *pgxpool.Pool,
	entityType string,
	name string,
	normalizedName string,
	repository string,
	filePath string,
	receiver string,
) string {
	t.Helper()

	properties, err := json.Marshal(map[string]string{
		"repository": repository,
		"file_path":  filePath,
		"receiver":   receiver,
	})
	if err != nil {
		t.Fatalf("failed to marshal entity properties: %v", err)
	}

	var id string

	err = db.QueryRow(
		context.Background(),
		`
			INSERT INTO entities (
				entity_type,
				name,
				normalized_name,
				properties
			)
			VALUES ($1, $2, $3, $4::jsonb)
			RETURNING id
		`,
		entityType,
		name,
		normalizedName,
		string(properties),
	).Scan(&id)

	if err != nil {
		t.Fatalf("failed to insert test entity %s: %v", name, err)
	}

	return id
}

func TestPersistCallRelationships(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	uniqueID := fmt.Sprintf("%d", time.Now().UnixNano())
	repositoryName := "test-repository-" + uniqueID

	sourceFile := "backend/main.go"
	targetFile := "backend/service.go"

	externalFunctionImport := "example.com/test/" + uniqueID + "/fmt"
	externalMethodImport := "example.com/test/" + uniqueID + "/pgx"

	// Create repository-owned entities.
	callerID := insertCallRelationshipTestEntity(
		t, db, "function", "Caller",
		"test:"+uniqueID+":caller",
		repositoryName, sourceFile, "",
	)

	targetID := insertCallRelationshipTestEntity(
		t, db, "function", "Target",
		"test:"+uniqueID+":target",
		repositoryName, targetFile, "",
	)

	methodCallerID := insertCallRelationshipTestEntity(
		t, db, "method", "Service.Run",
		"test:"+uniqueID+":service-run",
		repositoryName, sourceFile, "Service",
	)

	methodTargetID := insertCallRelationshipTestEntity(
		t, db, "method", "Worker.Do",
		"test:"+uniqueID+":worker-do",
		repositoryName, targetFile, "Worker",
	)

	// Clean up test data after execution.
	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM entities WHERE properties->>'repository' = $1`,
			repositoryName,
		)
		if err != nil {
			t.Errorf("failed to clean up repository entities: %v", err)
		}

		_, err = db.Exec(
			context.Background(),
			`
				DELETE FROM entities
				WHERE properties->>'external_import_path' IN ($1, $2)
			`,
			externalFunctionImport,
			externalMethodImport,
		)
		if err != nil {
			t.Errorf("failed to clean up external entities: %v", err)
		}
	})

	calls := []parser.ResolvedCall{
		// Internal function call.
		{
			CallerName:     "Caller",
			CalleeName:     "Target",
			CallType:       parser.CallTypeInternalFunction,
			SourceFilePath: sourceFile,
			TargetFilePath: targetFile,
			StartLine:      10,
			StartOffset:    100,
			EndOffset:      120,
		},
		// Second call site for the same relationship.
		{
			CallerName:     "Caller",
			CalleeName:     "Target",
			CallType:       parser.CallTypeInternalFunction,
			SourceFilePath: sourceFile,
			TargetFilePath: targetFile,
			StartLine:      15,
			StartOffset:    150,
			EndOffset:      170,
		},
		// Internal method call.
		{
			CallerName:     "Run",
			CallerReceiver: "Service",
			CalleeName:     "Do",
			ReceiverType:   "Worker",
			CallType:       parser.CallTypeInternalMethod,
			SourceFilePath: sourceFile,
			TargetFilePath: targetFile,
			StartLine:      20,
			StartOffset:    200,
			EndOffset:      220,
		},
		// External package function.
		{
			CallerName:         "Caller",
			CalleeName:         "Sprintf",
			Receiver:           "fmt",
			ExternalImportPath: externalFunctionImport,
			CallType:           parser.CallTypeExternalPackage,
			SourceFilePath:     sourceFile,
			StartLine:          25,
			StartOffset:        250,
			EndOffset:          270,
		},
		// External package method.
		{
			CallerName:         "Caller",
			CalleeName:         "Exec",
			Receiver:           "pgxpool",
			ReceiverType:       "pgxpool.Pool",
			ExternalImportPath: externalMethodImport,
			CallType:           parser.CallTypeExternalPackage,
			SourceFilePath:     sourceFile,
			StartLine:          30,
			StartOffset:        300,
			EndOffset:          320,
		},
		// Missing caller entity should be skipped.
		{
			CallerName:     "MissingCaller",
			CalleeName:     "Target",
			CallType:       parser.CallTypeInternalFunction,
			SourceFilePath: sourceFile,
			TargetFilePath: targetFile,
		},
		// Self-call should be skipped.
		{
			CallerName:     "Caller",
			CalleeName:     "Caller",
			CallType:       parser.CallTypeInternalFunction,
			SourceFilePath: sourceFile,
			TargetFilePath: sourceFile,
		},
		// Unresolved calls should not be persisted.
		{
			CallerName:     "Caller",
			CalleeName:     "Unknown",
			CallType:       "unresolved",
			SourceFilePath: sourceFile,
		},
	}

	result, err := PersistCallRelationships(
		ctx,
		db,
		repositoryName,
		calls,
	)
	if err != nil {
		t.Fatalf("failed to persist call relationships: %v", err)
	}

	if result.RelationshipsCreated != 4 {
		t.Errorf(
			"expected 4 relationships, got %d",
			result.RelationshipsCreated,
		)
	}

	if result.CallSitesPersisted != 5 {
		t.Errorf(
			"expected 5 call sites, got %d",
			result.CallSitesPersisted,
		)
	}

	if result.SkippedCalls != 2 {
		t.Errorf(
			"expected 2 skipped calls, got %d",
			result.SkippedCalls,
		)
	}

	// Verify internal relationships and call-site aggregation.
	var internalRelationshipCount int
	var aggregatedCallSites int

	err = db.QueryRow(
		ctx,
		`
			SELECT
				COUNT(*),
				COALESCE(
					SUM(jsonb_array_length(properties->'call_sites')),
					0
				)
			FROM relationships
			WHERE source_entity_id = $1
			  AND target_entity_id = $2
			  AND relation_type = 'calls'
		`,
		callerID,
		targetID,
	).Scan(&internalRelationshipCount, &aggregatedCallSites)

	if err != nil {
		t.Fatalf("failed to verify internal relationship: %v", err)
	}

	if internalRelationshipCount != 1 {
		t.Errorf(
			"expected 1 aggregated internal relationship, got %d",
			internalRelationshipCount,
		)
	}

	if aggregatedCallSites != 2 {
		t.Errorf(
			"expected 2 aggregated call sites, got %d",
			aggregatedCallSites,
		)
	}

	// Verify internal method relationship.
	var methodRelationshipCount int

	err = db.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM relationships
			WHERE source_entity_id = $1
			  AND target_entity_id = $2
			  AND relation_type = 'calls'
		`,
		methodCallerID,
		methodTargetID,
	).Scan(&methodRelationshipCount)

	if err != nil {
		t.Fatalf("failed to verify method relationship: %v", err)
	}

	if methodRelationshipCount != 1 {
		t.Errorf(
			"expected 1 method relationship, got %d",
			methodRelationshipCount,
		)
	}

	// Verify external entities were created.
	var externalFunctionCount int

	err = db.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM entities
			WHERE entity_type = 'external_function'
			  AND properties->>'external_import_path' = $1
		`,
		externalFunctionImport,
	).Scan(&externalFunctionCount)

	if err != nil {
		t.Fatalf("failed to verify external function: %v", err)
	}

	if externalFunctionCount != 1 {
		t.Errorf(
			"expected 1 external function entity, got %d",
			externalFunctionCount,
		)
	}

	var externalMethodCount int

	err = db.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM entities
			WHERE entity_type = 'external_method'
			  AND properties->>'external_import_path' = $1
		`,
		externalMethodImport,
	).Scan(&externalMethodCount)

	if err != nil {
		t.Fatalf("failed to verify external method: %v", err)
	}

	if externalMethodCount != 1 {
		t.Errorf(
			"expected 1 external method entity, got %d",
			externalMethodCount,
		)
	}

	// Re-running with the same calls should replace, not duplicate,
	// the repository's existing call relationships.
	secondResult, err := PersistCallRelationships(
		ctx,
		db,
		repositoryName,
		calls,
	)
	if err != nil {
		t.Fatalf("second persistence run failed: %v", err)
	}

	if secondResult.RelationshipsCreated != 4 {
		t.Errorf(
			"expected 4 relationships on second run, got %d",
			secondResult.RelationshipsCreated,
		)
	}

	var totalRelationships int

	err = db.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM relationships
			WHERE source_entity_id IN ($1, $2)
			  AND relation_type = 'calls'
		`,
		callerID,
		methodCallerID,
	).Scan(&totalRelationships)

	if err != nil {
		t.Fatalf("failed to count relationships: %v", err)
	}

	if totalRelationships != 4 {
		t.Errorf(
			"expected 4 relationships after repeated run, got %d",
			totalRelationships,
		)
	}

	// Verify that a new sync replaces old relationships.
	replacementCalls := []parser.ResolvedCall{
		{
			CallerName:     "Caller",
			CalleeName:     "Target",
			CallType:       parser.CallTypeInternalFunction,
			SourceFilePath: sourceFile,
			TargetFilePath: targetFile,
			StartLine:      40,
			StartOffset:    400,
			EndOffset:      420,
		},
	}

	replacementResult, err := PersistCallRelationships(
		ctx,
		db,
		repositoryName,
		replacementCalls,
	)
	if err != nil {
		t.Fatalf("relationship replacement failed: %v", err)
	}

	if replacementResult.RelationshipsCreated != 1 {
		t.Errorf(
			"expected 1 relationship after replacement, got %d",
			replacementResult.RelationshipsCreated,
		)
	}

	err = db.QueryRow(
		ctx,
		`
			SELECT COUNT(*)
			FROM relationships
			WHERE source_entity_id IN ($1, $2)
			  AND relation_type = 'calls'
		`,
		callerID,
		methodCallerID,
	).Scan(&totalRelationships)

	if err != nil {
		t.Fatalf("failed to verify replacement: %v", err)
	}

	if totalRelationships != 1 {
		t.Errorf(
			"expected 1 relationship after replacement, got %d",
			totalRelationships,
		)
	}
}

func TestPersistCallRelationshipsFailsWhenEntityQueryCannotRun(t *testing.T) {
	db := newGraphTestPool(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := PersistCallRelationships(
		ctx,
		db,
		"test-repository",
		nil,
	)

	if err == nil {
		t.Fatal("expected an error, got nil")
	}

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !strings.Contains(err.Error(), "failed to load entities") {
		t.Fatalf("expected entity loading error, got: %v", err)
	}
}

func TestPersistCallRelationshipsSkipsMissingTargets(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	uniqueID := fmt.Sprintf("%d", time.Now().UnixNano())
	repositoryName := "test-missing-target-" + uniqueID
	sourceFile := "backend/main.go"

	callerID := insertCallRelationshipTestEntity(
		t,
		db,
		"function",
		"Caller",
		"test:"+uniqueID+":caller",
		repositoryName,
		sourceFile,
		"",
	)

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM entities WHERE properties->>'repository' = $1`,
			repositoryName,
		)
		if err != nil {
			t.Errorf("failed to clean up test entities: %v", err)
		}
	})

	calls := []parser.ResolvedCall{
		{
			CallerName:     "Caller",
			CalleeName:     "MissingTarget",
			CallType:       parser.CallTypeInternalFunction,
			SourceFilePath: sourceFile,
			TargetFilePath: "backend/missing.go",
		},
		{
			CallerName:         "Caller",
			CalleeName:         "Sprintf",
			CallType:           parser.CallTypeExternalPackage,
			SourceFilePath:     sourceFile,
			ExternalImportPath: "",
		},
	}

	result, err := PersistCallRelationships(
		ctx,
		db,
		repositoryName,
		calls,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.SkippedCalls != 2 {
		t.Errorf("expected 2 skipped calls, got %d", result.SkippedCalls)
	}

	if result.CallSitesPersisted != 0 {
		t.Errorf("expected 0 persisted call sites, got %d", result.CallSitesPersisted)
	}

	if result.RelationshipsCreated != 0 {
		t.Errorf("expected 0 relationships, got %d", result.RelationshipsCreated)
	}

	var relationshipCount int
	err = db.QueryRow(
		ctx,
		`SELECT COUNT(*) FROM relationships WHERE source_entity_id = $1 AND relation_type = 'calls'`,
		callerID,
	).Scan(&relationshipCount)

	if err != nil {
		t.Fatalf("failed to check relationships: %v", err)
	}

	if relationshipCount != 0 {
		t.Errorf("expected no relationships, got %d", relationshipCount)
	}
}

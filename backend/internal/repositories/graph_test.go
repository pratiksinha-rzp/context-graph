package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const testRepositoryName = "context-graph-test/repository"

func newGraphTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}

	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		t.Fatalf("failed to create test database pool: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Fatalf("failed to connect to test database: %v", err)
	}

	t.Cleanup(pool.Close)

	return pool
}

func insertGraphTestEntity(
	t *testing.T,
	ctx context.Context,
	db *pgxpool.Pool,
	entityType string,
	name string,
	properties map[string]interface{},
) string {
	t.Helper()

	propertiesJSON, err := json.Marshal(properties)
	if err != nil {
		t.Fatalf("failed to encode entity properties: %v", err)
	}

	var entityID string

	err = db.QueryRow(ctx, `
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
		fmt.Sprintf("%s-%d", name, time.Now().UnixNano()),
		propertiesJSON,
	).Scan(&entityID)

	if err != nil {
		t.Fatalf("failed to insert test entity %s: %v", name, err)
	}

	return entityID
}

func insertGraphTestRelationship(
	t *testing.T,
	ctx context.Context,
	db *pgxpool.Pool,
	sourceID string,
	targetID string,
) {
	t.Helper()

	propertiesJSON, err := json.Marshal(map[string]interface{}{
		"call_sites": []map[string]interface{}{
			{
				"source_file":     "test/source.go",
				"target_file":     "test/target.go",
				"line":            10,
				"start_offset":    100,
				"end_offset":      120,
				"resolution_type": "internal_function",
			},
		},
	})
	if err != nil {
		t.Fatalf("failed to encode relationship properties: %v", err)
	}

	_, err = db.Exec(ctx, `
		INSERT INTO relationships (
			source_entity_id,
			target_entity_id,
			relation_type,
			properties
		)
		VALUES ($1, $2, 'calls', $3::jsonb)
	`,
		sourceID,
		targetID,
		propertiesJSON,
	)

	if err != nil {
		t.Fatalf("failed to insert test relationship: %v", err)
	}
}

func TestFetchDependenciesBatch(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	// Create two source entities.
	sourceA := insertGraphTestEntity(
		t, ctx, db, "function", "TestSourceA", nil,
	)

	sourceB := insertGraphTestEntity(
		t, ctx, db, "function", "TestSourceB", nil,
	)

	// Create internal dependencies.
	internalA := insertGraphTestEntity(
		t,
		ctx,
		db,
		"function",
		"TestInternalA",
		map[string]interface{}{
			"repository": testRepositoryName,
		},
	)

	internalB := insertGraphTestEntity(
		t,
		ctx,
		db,
		"function",
		"TestInternalB",
		map[string]interface{}{
			"repository": testRepositoryName,
		},
	)

	// Create an external dependency.
	externalA := insertGraphTestEntity(
		t,
		ctx,
		db,
		"external_function",
		"TestExternalA",
		map[string]interface{}{
			"external_import_path": "example.com/test",
		},
	)

	// Clean up test data after the test.
	entityIDs := []string{
		sourceA,
		sourceB,
		internalA,
		internalB,
		externalA,
	}

	t.Cleanup(func() {
		for _, entityID := range entityIDs {
			_, err := db.Exec(
				context.Background(),
				`DELETE FROM entities WHERE id = $1`,
				entityID,
			)
			if err != nil {
				t.Errorf("failed to clean up test entity %s: %v", entityID, err)
			}
		}
	})

	// Source A calls one internal and one external dependency.
	insertGraphTestRelationship(t, ctx, db, sourceA, internalA)
	insertGraphTestRelationship(t, ctx, db, sourceA, externalA)

	// Source B calls one internal dependency.
	insertGraphTestRelationship(t, ctx, db, sourceB, internalB)

	sourceIDs := []string{sourceA, sourceB}

	t.Run("includes internal and external dependencies", func(t *testing.T) {
		result, err := fetchDependenciesBatch(
			ctx,
			db,
			sourceIDs,
			testRepositoryName,
			true,
		)
		if err != nil {
			t.Fatalf("batch fetch failed: %v", err)
		}

		if len(result[sourceA]) != 2 {
			t.Fatalf(
				"expected 2 dependencies for source A, got %d",
				len(result[sourceA]),
			)
		}

		if len(result[sourceB]) != 1 {
			t.Fatalf(
				"expected 1 dependency for source B, got %d",
				len(result[sourceB]),
			)
		}

		foundInternal := false
		foundExternal := false

		for _, dependency := range result[sourceA] {
			if dependency.ID == internalA {
				foundInternal = true
			}

			if dependency.ID == externalA {
				foundExternal = true
			}

			if len(dependency.CallSites) != 1 {
				t.Errorf(
					"expected 1 call site for %s, got %d",
					dependency.Name,
					len(dependency.CallSites),
				)
			}
		}

		if !foundInternal {
			t.Error("internal dependency was not returned")
		}

		if !foundExternal {
			t.Error("external dependency was not returned")
		}
	})

	t.Run("excludes external dependencies", func(t *testing.T) {
		result, err := fetchDependenciesBatch(
			ctx,
			db,
			sourceIDs,
			testRepositoryName,
			false,
		)
		if err != nil {
			t.Fatalf("batch fetch failed: %v", err)
		}

		if len(result[sourceA]) != 1 {
			t.Fatalf(
				"expected 1 internal dependency for source A, got %d",
				len(result[sourceA]),
			)
		}

		if result[sourceA][0].ID != internalA {
			t.Errorf(
				"expected internal dependency %s, got %s",
				internalA,
				result[sourceA][0].ID,
			)
		}

		if len(result[sourceB]) != 1 {
			t.Fatalf(
				"expected 1 dependency for source B, got %d",
				len(result[sourceB]),
			)
		}

		for _, dependencies := range result {
			for _, dependency := range dependencies {
				if isExternalEntity(dependency.EntityType) {
					t.Errorf(
						"external dependency %s was not filtered",
						dependency.Name,
					)
				}
			}
		}
	})
}

func TestGetEntityDependencyTree(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	uniqueID := fmt.Sprintf("%d", time.Now().UnixNano())
	repositoryName := "context-graph-test/" + uniqueID

	// Create a test repository.
	var repositoryID string

	err := db.QueryRow(ctx, `
		INSERT INTO repositories (
			provider,
			external_id,
			full_name,
			url,
			default_branch
		)
		VALUES ('github', $1, $2, $3, 'main')
		RETURNING id
	`,
		uniqueID,
		repositoryName,
		"https://example.com/"+uniqueID,
	).Scan(&repositoryID)

	if err != nil {
		t.Fatalf("failed to create test repository: %v", err)
	}

	// Track entities for cleanup.
	entityIDs := []string{}

	t.Cleanup(func() {
		for _, entityID := range entityIDs {
			_, err := db.Exec(
				context.Background(),
				`DELETE FROM entities WHERE id = $1`,
				entityID,
			)
			if err != nil {
				t.Errorf("failed to clean up entity %s: %v", entityID, err)
			}
		}

		_, err := db.Exec(
			context.Background(),
			`DELETE FROM repositories WHERE id = $1`,
			repositoryID,
		)
		if err != nil {
			t.Errorf("failed to clean up test repository: %v", err)
		}
	})

	// Helper to create repository-owned entities.
	createInternalEntity := func(name string) string {
		entityID := insertGraphTestEntity(
			t,
			ctx,
			db,
			"function",
			name,
			map[string]interface{}{
				"repository": repositoryName,
			},
		)

		entityIDs = append(entityIDs, entityID)
		return entityID
	}

	// Create graph nodes.
	root := createInternalEntity("TestRoot")
	branchA := createInternalEntity("TestBranchA")
	branchB := createInternalEntity("TestBranchB")
	shared := createInternalEntity("TestShared")
	leaf := createInternalEntity("TestLeaf")

	external := insertGraphTestEntity(
		t,
		ctx,
		db,
		"external_function",
		"TestExternal",
		map[string]interface{}{
			"external_import_path": "example.com/external",
		},
	)
	entityIDs = append(entityIDs, external)

	// Build the graph:
	//
	//          Root
	//         /    \
	//        A      B
	//         \    /
	//          Shared
	//          / |  \
	//       Leaf Ext Root (cycle)
	//
	insertGraphTestRelationship(t, ctx, db, root, branchA)
	insertGraphTestRelationship(t, ctx, db, root, branchB)

	insertGraphTestRelationship(t, ctx, db, branchA, shared)
	insertGraphTestRelationship(t, ctx, db, branchB, shared)

	insertGraphTestRelationship(t, ctx, db, shared, leaf)
	insertGraphTestRelationship(t, ctx, db, shared, external)

	// Add a cycle: Shared -> Root.
	insertGraphTestRelationship(t, ctx, db, shared, root)

	t.Run("builds recursive tree and handles cycles", func(t *testing.T) {
		result, err := GetEntityDependencyTree(
			ctx,
			db,
			repositoryID,
			root,
			3,
			true,
		)

		if err != nil {
			t.Fatalf("failed to build dependency tree: %v", err)
		}

		if result.Entity.ID != root {
			t.Fatalf("expected root %s, got %s", root, result.Entity.ID)
		}

		if len(result.Dependencies) != 2 {
			t.Fatalf(
				"expected 2 root dependencies, got %d",
				len(result.Dependencies),
			)
		}

		// Both branches should contain the shared dependency.
		for _, branch := range result.Dependencies {
			if len(branch.Dependencies) != 1 {
				t.Fatalf(
					"expected 1 dependency under %s, got %d",
					branch.Name,
					len(branch.Dependencies),
				)
			}

			sharedNode := branch.Dependencies[0]

			if sharedNode.ID != shared {
				t.Errorf(
					"expected shared dependency %s, got %s",
					shared,
					sharedNode.ID,
				)
			}

			// Shared has three outgoing edges:
			// leaf, external dependency, and cycle back to root.
			if len(sharedNode.Dependencies) != 3 {
				t.Errorf(
					"expected 3 dependencies under Shared, got %d",
					len(sharedNode.Dependencies),
				)
			}

			foundLeaf := false
			foundExternal := false
			foundCycle := false

			for _, dependency := range sharedNode.Dependencies {
				switch dependency.ID {
				case leaf:
					foundLeaf = true

				case external:
					foundExternal = true

				case root:
					foundCycle = true

					// A cycle edge must not expand again.
					if len(dependency.Dependencies) != 0 {
						t.Error("cycle node should not have expanded dependencies")
					}
				}
			}

			if !foundLeaf {
				t.Error("leaf dependency was not found")
			}

			if !foundExternal {
				t.Error("external dependency was not found")
			}

			if !foundCycle {
				t.Error("cycle edge back to root was not found")
			}
		}
	})

	t.Run("excludes external dependencies", func(t *testing.T) {
		result, err := GetEntityDependencyTree(
			ctx,
			db,
			repositoryID,
			root,
			3,
			false,
		)

		if err != nil {
			t.Fatalf("failed to build internal dependency tree: %v", err)
		}

		for _, branch := range result.Dependencies {
			if len(branch.Dependencies) != 1 {
				t.Fatalf(
					"expected one shared dependency under %s, got %d",
					branch.Name,
					len(branch.Dependencies),
				)
			}

			sharedNode := branch.Dependencies[0]

			for _, dependency := range sharedNode.Dependencies {
				if dependency.ID == external {
					t.Error("external dependency should have been excluded")
				}
			}

			if len(sharedNode.Dependencies) != 2 {
				t.Errorf(
					"expected 2 internal dependencies under Shared, got %d",
					len(sharedNode.Dependencies),
				)
			}
		}
	})
}

func TestGetEntityDependencies(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	uniqueID := fmt.Sprintf("%d", time.Now().UnixNano())
	repositoryName := "context-graph-test/legacy-" + uniqueID

	// Create a test repository.
	var repositoryID string

	err := db.QueryRow(ctx, `
		INSERT INTO repositories (
			provider,
			external_id,
			full_name,
			url,
			default_branch
		)
		VALUES ('github', $1, $2, $3, 'main')
		RETURNING id
	`,
		uniqueID,
		repositoryName,
		"https://example.com/"+uniqueID,
	).Scan(&repositoryID)

	if err != nil {
		t.Fatalf("failed to create test repository: %v", err)
	}

	entityIDs := []string{}

	t.Cleanup(func() {
		for _, entityID := range entityIDs {
			_, err := db.Exec(
				context.Background(),
				`DELETE FROM entities WHERE id = $1`,
				entityID,
			)
			if err != nil {
				t.Errorf("failed to clean up entity %s: %v", entityID, err)
			}
		}

		_, err := db.Exec(
			context.Background(),
			`DELETE FROM repositories WHERE id = $1`,
			repositoryID,
		)
		if err != nil {
			t.Errorf("failed to clean up repository: %v", err)
		}
	})

	// Create the root entity owned by this repository.
	root := insertGraphTestEntity(
		t,
		ctx,
		db,
		"function",
		"LegacyRoot",
		map[string]interface{}{
			"repository": repositoryName,
		},
	)
	entityIDs = append(entityIDs, root)

	// Create an internal dependency.
	internal := insertGraphTestEntity(
		t,
		ctx,
		db,
		"function",
		"LegacyInternal",
		map[string]interface{}{
			"repository": repositoryName,
		},
	)
	entityIDs = append(entityIDs, internal)

	// Create an external dependency.
	external := insertGraphTestEntity(
		t,
		ctx,
		db,
		"external_function",
		"LegacyExternal",
		map[string]interface{}{
			"external_import_path": "example.com/legacy",
		},
	)
	entityIDs = append(entityIDs, external)

	insertGraphTestRelationship(t, ctx, db, root, internal)
	insertGraphTestRelationship(t, ctx, db, root, external)

	// Verify the backward-compatible direct dependency API.
	result, err := GetEntityDependencies(
		ctx,
		db,
		repositoryID,
		root,
	)

	if err != nil {
		t.Fatalf("failed to get entity dependencies: %v", err)
	}

	if result.Entity.ID != root {
		t.Errorf(
			"expected root entity %s, got %s",
			root,
			result.Entity.ID,
		)
	}

	if result.MaxDepth != 1 {
		t.Errorf(
			"expected max depth 1, got %d",
			result.MaxDepth,
		)
	}

	if len(result.Dependencies) != 2 {
		t.Fatalf(
			"expected 2 direct dependencies, got %d",
			len(result.Dependencies),
		)
	}

	foundInternal := false
	foundExternal := false

	for _, dependency := range result.Dependencies {
		if dependency.ID == internal {
			foundInternal = true
		}

		if dependency.ID == external {
			foundExternal = true
		}

		if dependency.Depth != 1 {
			t.Errorf(
				"expected dependency depth 1, got %d",
				dependency.Depth,
			)
		}
	}

	if !foundInternal {
		t.Error("internal dependency was not returned")
	}

	if !foundExternal {
		t.Error("external dependency was not returned")
	}
}

func TestGetEntityDependencyTreeErrors(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	t.Run("rejects invalid max depth", func(t *testing.T) {
		_, err := GetEntityDependencyTree(
			ctx, db, "invalid-repository", "invalid-entity", 0, true,
		)

		if !errors.Is(err, ErrInvalidMaxDepth) {
			t.Errorf("expected ErrInvalidMaxDepth, got %v", err)
		}
	})

	t.Run("rejects max depth above limit", func(t *testing.T) {
		_, err := GetEntityDependencyTree(
			ctx, db, "invalid-repository", "invalid-entity", 6, true,
		)

		if !errors.Is(err, ErrInvalidMaxDepth) {
			t.Errorf("expected ErrInvalidMaxDepth, got %v", err)
		}
	})

	t.Run("returns error for missing entity", func(t *testing.T) {
		_, err := GetEntityDependencyTree(
			ctx,
			db,
			"00000000-0000-4000-8000-000000000000",
			"00000000-0000-4000-8000-000000000000",
			2,
			true,
		)

		if !errors.Is(err, ErrEntityNotFound) {
			t.Errorf("expected ErrEntityNotFound, got %v", err)
		}
	})
}

func TestFetchDependenciesBatchEmptyInput(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	result, err := fetchDependenciesBatch(
		ctx,
		db,
		[]string{},
		testRepositoryName,
		true,
	)

	if err != nil {
		t.Fatalf("expected no error for empty input, got: %v", err)
	}

	if result == nil {
		t.Fatal("expected an initialized empty map, got nil")
	}

	if len(result) != 0 {
		t.Errorf("expected 0 dependencies, got %d", len(result))
	}
}

func TestFetchDependenciesBatchQueryFailure(t *testing.T) {
	db := newGraphTestPool(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := fetchDependenciesBatch(
		ctx,
		db,
		[]string{"00000000-0000-0000-0000-000000000001"},
		testRepositoryName,
		true,
	)

	if err == nil {
		t.Fatal("expected query error, got nil")
	}

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !strings.Contains(err.Error(), "failed to fetch dependencies batch") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetEntityDependencyTreeQueryFailure(t *testing.T) {
	db := newGraphTestPool(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := GetEntityDependencyTree(
		ctx,
		db,
		"00000000-0000-4000-8000-000000000000",
		"00000000-0000-4000-8000-000000000001",
		2,
		true,
	)

	if err == nil {
		t.Fatal("expected an error, got nil")
	}

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !strings.Contains(err.Error(), "failed to fetch source entity") {
		t.Fatalf("unexpected error: %v", err)
	}
}

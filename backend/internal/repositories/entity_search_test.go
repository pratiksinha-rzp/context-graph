package repositories

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func createSearchTestEntity(
	t *testing.T,
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryName string,
	name string,
	entityType string,
) string {
	t.Helper()

	return insertGraphTestEntity(
		t,
		ctx,
		db,
		entityType,
		name,
		map[string]interface{}{
			"repository": repositoryName,
			"file_path":  "internal/test/service.go",
			"start_line": 10,
			"end_line":   20,
		},
	)
}

func TestSearchEntities(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repo, err := CreateRepository(ctx, db, newTestRepository(t, db))
	if err != nil {
		t.Fatalf("failed to create repository: %v", err)
	}

	entityIDs := []string{
		createSearchTestEntity(t, ctx, db, repo.FullName, "PaymentService", "struct"),
		createSearchTestEntity(t, ctx, db, repo.FullName, "CreatePayment", "function"),
		createSearchTestEntity(t, ctx, db, repo.FullName, "Service.Execute", "method"),
		insertGraphTestEntity(t, ctx, db, "external_method", "ExternalService", map[string]interface{}{
			"external_import_path": "example.com/external",
		}),
	}

	t.Cleanup(func() {
		for _, id := range entityIDs {
			if _, err := db.Exec(context.Background(),
				`DELETE FROM entities WHERE id = $1`, id); err != nil {
				t.Errorf("failed to clean up entity %s: %v", id, err)
			}
		}
	})

	t.Run("returns matching entities", func(t *testing.T) {
		result, err := SearchEntities(ctx, db, repo.ID, "Service", 20)
		if err != nil {
			t.Fatalf("search failed: %v", err)
		}

		if result.Total != 2 {
			t.Fatalf("expected 2 results, got %d", result.Total)
		}

		if len(result.Entities) != 2 {
			t.Fatalf("expected 2 entities, got %d", len(result.Entities))
		}

		for _, entity := range result.Entities {
			if entity.FilePath != "internal/test/service.go" {
				t.Errorf("unexpected file path: %s", entity.FilePath)
			}

			if entity.StartLine != 10 || entity.EndLine != 20 {
				t.Errorf("unexpected line range: %d-%d", entity.StartLine, entity.EndLine)
			}
		}
	})

	t.Run("search is case insensitive", func(t *testing.T) {
		result, err := SearchEntities(ctx, db, repo.ID, "payment", 20)
		if err != nil {
			t.Fatalf("search failed: %v", err)
		}

		if result.Total != 2 {
			t.Fatalf("expected 2 results, got %d", result.Total)
		}
	})

	t.Run("excludes external entities", func(t *testing.T) {
		result, err := SearchEntities(ctx, db, repo.ID, "ExternalService", 20)
		if err != nil {
			t.Fatalf("search failed: %v", err)
		}

		if result.Total != 0 {
			t.Fatalf("expected 0 external results, got %d", result.Total)
		}
	})

	t.Run("respects limit and preserves total", func(t *testing.T) {
		result, err := SearchEntities(ctx, db, repo.ID, "Service", 1)
		if err != nil {
			t.Fatalf("search failed: %v", err)
		}

		if len(result.Entities) != 1 {
			t.Fatalf("expected 1 returned entity, got %d", len(result.Entities))
		}

		if result.Total != 2 {
			t.Fatalf("expected total 2, got %d", result.Total)
		}
	})

	t.Run("returns empty results when no match exists", func(t *testing.T) {
		result, err := SearchEntities(ctx, db, repo.ID, "DoesNotExist", 20)
		if err != nil {
			t.Fatalf("search failed: %v", err)
		}

		if len(result.Entities) != 0 || result.Total != 0 {
			t.Fatalf("expected empty results, got %+v", result)
		}
	})
}

func TestSearchEntitiesValidation(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	tests := []struct {
		name  string
		query string
		limit int
	}{
		{"empty query", "", 20},
		{"whitespace query", "   ", 20},
		{"zero limit", "Service", 0},
		{"negative limit", "Service", -1},
		{"limit above maximum", "Service", 101},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := SearchEntities(ctx, db, "unused", tt.query, tt.limit)

			if err == nil {
				t.Fatal("expected validation error, got nil")
			}

			if result != nil {
				t.Fatalf("expected nil result, got %+v", result)
			}
		})
	}
}

func TestSearchEntitiesRepositoryIsolation(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repoA, err := CreateRepository(ctx, db, newTestRepository(t, db))
	if err != nil {
		t.Fatalf("failed to create repository A: %v", err)
	}

	repoB, err := CreateRepository(ctx, db, newTestRepository(t, db))
	if err != nil {
		t.Fatalf("failed to create repository B: %v", err)
	}

	entityA := createSearchTestEntity(t, ctx, db, repoA.FullName, "SharedService", "struct")
	entityB := createSearchTestEntity(t, ctx, db, repoB.FullName, "SharedService", "struct")

	t.Cleanup(func() {
		for _, id := range []string{entityA, entityB} {
			if _, err := db.Exec(context.Background(),
				`DELETE FROM entities WHERE id = $1`, id); err != nil {
				t.Errorf("failed to clean up entity %s: %v", id, err)
			}
		}
	})

	resultA, err := SearchEntities(ctx, db, repoA.ID, "SharedService", 20)
	if err != nil {
		t.Fatalf("search repository A failed: %v", err)
	}

	if resultA.Total != 1 || resultA.Entities[0].ID != entityA {
		t.Fatalf("repository A returned unexpected results: %+v", resultA)
	}

	resultB, err := SearchEntities(ctx, db, repoB.ID, "SharedService", 20)
	if err != nil {
		t.Fatalf("search repository B failed: %v", err)
	}

	if resultB.Total != 1 || resultB.Entities[0].ID != entityB {
		t.Fatalf("repository B returned unexpected results: %+v", resultB)
	}
}

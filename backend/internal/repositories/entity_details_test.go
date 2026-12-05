package repositories

import (
	"context"
	"errors"
	"testing"
)

func TestGetEntityByID(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repo, err := CreateRepository(ctx, db, newTestRepository(t, db))
	if err != nil {
		t.Fatalf("failed to create repository: %v", err)
	}

	entityID := insertGraphTestEntity(
		t,
		ctx,
		db,
		"function",
		"CreatePayment",
		map[string]interface{}{
			"repository":   repo.FullName,
			"file_path":    "internal/payment/service.go",
			"package_name": "payment",
			"signature":    "func CreatePayment(ctx context.Context) error",
			"start_line":   15,
			"end_line":     28,
			"start_offset": 120,
			"end_offset":   450,
		},
	)

	t.Cleanup(func() {
		_, err := db.Exec(ctx, `DELETE FROM entities WHERE id = $1`, entityID)
		if err != nil {
			t.Errorf("failed to clean up entity: %v", err)
		}
	})

	entity, err := GetEntityByID(ctx, db, repo.ID, entityID)
	if err != nil {
		t.Fatalf("failed to get entity details: %v", err)
	}

	if entity.ID != entityID {
		t.Errorf("expected ID %s, got %s", entityID, entity.ID)
	}

	if entity.Name != "CreatePayment" {
		t.Errorf("expected name CreatePayment, got %s", entity.Name)
	}

	if entity.EntityType != "function" {
		t.Errorf("expected type function, got %s", entity.EntityType)
	}

	if entity.Repository != repo.FullName {
		t.Errorf("unexpected repository: %s", entity.Repository)
	}

	if entity.FilePath != "internal/payment/service.go" {
		t.Errorf("unexpected file path: %s", entity.FilePath)
	}

	if entity.PackageName != "payment" {
		t.Errorf("unexpected package name: %s", entity.PackageName)
	}

	if entity.StartLine != 15 || entity.EndLine != 28 {
		t.Errorf("unexpected line range: %d-%d", entity.StartLine, entity.EndLine)
	}

	if entity.StartOffset != 120 || entity.EndOffset != 450 {
		t.Errorf("unexpected offsets: %d-%d", entity.StartOffset, entity.EndOffset)
	}

	if entity.Signature != "func CreatePayment(ctx context.Context) error" {
		t.Errorf("unexpected signature: %s", entity.Signature)
	}

	if len(entity.Properties) == 0 {
		t.Error("expected raw properties JSON")
	}
}

func TestGetEntityByIDNotFound(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repo, err := CreateRepository(ctx, db, newTestRepository(t, db))
	if err != nil {
		t.Fatalf("failed to create repository: %v", err)
	}

	_, err = GetEntityByID(
		ctx,
		db,
		repo.ID,
		"00000000-0000-0000-0000-000000000001",
	)

	if !errors.Is(err, ErrEntityNotFound) {
		t.Fatalf("expected ErrEntityNotFound, got %v", err)
	}
}

func TestGetEntityByIDWrongRepository(t *testing.T) {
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

	entityID := insertGraphTestEntity(
		t,
		ctx,
		db,
		"function",
		"PrivateFunction",
		map[string]interface{}{
			"repository": repoA.FullName,
			"file_path":  "internal/private.go",
		},
	)

	t.Cleanup(func() {
		_, err := db.Exec(ctx, `DELETE FROM entities WHERE id = $1`, entityID)
		if err != nil {
			t.Errorf("failed to clean up entity: %v", err)
		}
	})

	_, err = GetEntityByID(ctx, db, repoB.ID, entityID)

	if !errors.Is(err, ErrEntityNotFound) {
		t.Fatalf("expected ErrEntityNotFound for wrong repository, got %v", err)
	}
}

func TestGetEntityByIDExcludesExternalEntities(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repo, err := CreateRepository(ctx, db, newTestRepository(t, db))
	if err != nil {
		t.Fatalf("failed to create repository: %v", err)
	}

	entityID := insertGraphTestEntity(
		t,
		ctx,
		db,
		"external_function",
		"ExternalFunction",
		map[string]interface{}{
			"repository": repo.FullName,
		},
	)

	t.Cleanup(func() {
		_, err := db.Exec(ctx, `DELETE FROM entities WHERE id = $1`, entityID)
		if err != nil {
			t.Errorf("failed to clean up entity: %v", err)
		}
	})

	_, err = GetEntityByID(ctx, db, repo.ID, entityID)

	if !errors.Is(err, ErrEntityNotFound) {
		t.Fatalf("expected ErrEntityNotFound for external entity, got %v", err)
	}
}

package repositories

import (
	"context"
	"errors"
	"testing"
)

func TestGetEntityCallers(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repository := newTestRepository(t, db)

	createdRepository, err := CreateRepository(ctx, db, repository)
	if err != nil {
		t.Fatalf("failed to create test repository: %v", err)
	}

	repositoryName := createdRepository.FullName

	entityIDs := []string{}

	t.Cleanup(func() {
		for _, id := range entityIDs {
			_, err := db.Exec(
				context.Background(),
				`DELETE FROM entities WHERE id = $1`,
				id,
			)
			if err != nil {
				t.Errorf("failed to clean up entity: %v", err)
			}
		}
	})

	createEntity := func(name string) string {
		id := insertGraphTestEntity(
			t,
			ctx,
			db,
			"function",
			name,
			map[string]interface{}{
				"repository": repositoryName,
				"file_path":  "backend/" + name + ".go",
			},
		)

		entityIDs = append(entityIDs, id)
		return id
	}

	target := createEntity("Target")
	callerA := createEntity("CallerA")
	callerB := createEntity("CallerB")

	// Caller from another repository must not be returned.
	otherRepoCaller := insertGraphTestEntity(
		t,
		ctx,
		db,
		"function",
		"OtherRepoCaller",
		map[string]interface{}{
			"repository": "another/repository",
		},
	)
	entityIDs = append(entityIDs, otherRepoCaller)

	// External entities must not be returned as callers.
	externalCaller := insertGraphTestEntity(
		t,
		ctx,
		db,
		"external_function",
		"ExternalCaller",
		map[string]interface{}{
			"external_import_path": "example.com/external",
		},
	)
	entityIDs = append(entityIDs, externalCaller)

	insertGraphTestRelationship(t, ctx, db, callerA, target)
	insertGraphTestRelationship(t, ctx, db, callerB, target)
	insertGraphTestRelationship(t, ctx, db, otherRepoCaller, target)
	insertGraphTestRelationship(t, ctx, db, externalCaller, target)

	result, err := GetEntityCallers(
		ctx,
		db,
		createdRepository.ID,
		target,
	)
	if err != nil {
		t.Fatalf("GetEntityCallers failed: %v", err)
	}

	if result.Entity.ID != target {
		t.Errorf("expected target %s, got %s", target, result.Entity.ID)
	}

	if len(result.Callers) != 2 {
		t.Fatalf("expected 2 callers, got %d", len(result.Callers))
	}

	found := map[string]bool{}

	for _, caller := range result.Callers {
		found[caller.ID] = true

		if len(caller.CallSites) != 1 {
			t.Errorf(
				"expected 1 call site for %s, got %d",
				caller.Name,
				len(caller.CallSites),
			)
		}

		if caller.FilePath == "" {
			t.Errorf("expected file path for %s", caller.Name)
		}
	}

	if !found[callerA] || !found[callerB] {
		t.Error("expected both internal callers to be returned")
	}

	if found[otherRepoCaller] || found[externalCaller] {
		t.Error("unexpected external or cross-repository caller returned")
	}
}

func TestGetEntityCallersNotFound(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repository := newTestRepository(t, db)

	createdRepository, err := CreateRepository(ctx, db, repository)
	if err != nil {
		t.Fatalf("failed to create test repository: %v", err)
	}

	_, err = GetEntityCallers(
		ctx,
		db,
		createdRepository.ID,
		"00000000-0000-0000-0000-000000000000",
	)

	if !errors.Is(err, ErrEntityNotFound) {
		t.Errorf("expected ErrEntityNotFound, got %v", err)
	}
}

func TestGetEntityCallersNoCallers(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repository := newTestRepository(t, db)

	createdRepository, err := CreateRepository(ctx, db, repository)
	if err != nil {
		t.Fatalf("failed to create test repository: %v", err)
	}

	entityID := insertGraphTestEntity(
		t,
		ctx,
		db,
		"function",
		"IsolatedEntity",
		map[string]interface{}{
			"repository": createdRepository.FullName,
		},
	)

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM entities WHERE id = $1`,
			entityID,
		)
		if err != nil {
			t.Errorf("failed to clean up entity: %v", err)
		}
	})

	result, err := GetEntityCallers(
		ctx,
		db,
		createdRepository.ID,
		entityID,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(result.Callers) != 0 {
		t.Errorf("expected 0 callers, got %d", len(result.Callers))
	}

	if result.Callers == nil {
		t.Error("expected empty callers array, got nil")
	}
}

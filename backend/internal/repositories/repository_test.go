package repositories

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/models"
)

// Creates a unique repository fixture for each test.
func newTestRepository(
	t *testing.T,
	db *pgxpool.Pool,
) models.Repository {
	t.Helper()

	uniqueID := fmt.Sprintf("%d", time.Now().UnixNano())
	branch := "main"

	repo := models.Repository{
		Provider:      "github",
		ExternalID:    "test-" + uniqueID,
		FullName:      "context-graph-test/repository-" + uniqueID,
		URL:           "https://github.com/context-graph-test/" + uniqueID,
		DefaultBranch: &branch,
	}

	// Clean up this repository after the test.
	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`
				DELETE FROM repositories
				WHERE provider = $1 AND external_id = $2
			`,
			repo.Provider,
			repo.ExternalID,
		)

		if err != nil {
			t.Errorf("failed to clean up test repository: %v", err)
		}
	})

	return repo
}

func TestCreateRepository(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repo := newTestRepository(t, db)

	created, err := CreateRepository(ctx, db, repo)
	if err != nil {
		t.Fatalf("failed to create repository: %v", err)
	}

	if created.ID == "" {
		t.Error("expected repository ID to be generated")
	}

	if created.Provider != repo.Provider {
		t.Errorf(
			"expected provider %s, got %s",
			repo.Provider,
			created.Provider,
		)
	}

	if created.ExternalID != repo.ExternalID {
		t.Errorf(
			"expected external ID %s, got %s",
			repo.ExternalID,
			created.ExternalID,
		)
	}

	if created.FullName != repo.FullName {
		t.Errorf(
			"expected full name %s, got %s",
			repo.FullName,
			created.FullName,
		)
	}

	if created.URL != repo.URL {
		t.Errorf(
			"expected URL %s, got %s",
			repo.URL,
			created.URL,
		)
	}

	if created.DefaultBranch == nil || *created.DefaultBranch != "main" {
		t.Error("expected default branch to be main")
	}

	if created.CreatedAt.IsZero() {
		t.Error("expected created_at to be populated")
	}

	if created.UpdatedAt.IsZero() {
		t.Error("expected updated_at to be populated")
	}
}

func TestGetRepositoryByID(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repo := newTestRepository(t, db)

	created, err := CreateRepository(ctx, db, repo)
	if err != nil {
		t.Fatalf("failed to create repository: %v", err)
	}

	t.Run("returns existing repository", func(t *testing.T) {
		result, err := GetRepositoryByID(ctx, db, created.ID)
		if err != nil {
			t.Fatalf("failed to get repository: %v", err)
		}

		if result.ID != created.ID {
			t.Errorf(
				"expected ID %s, got %s",
				created.ID,
				result.ID,
			)
		}

		if result.FullName != repo.FullName {
			t.Errorf(
				"expected full name %s, got %s",
				repo.FullName,
				result.FullName,
			)
		}
	})

	t.Run("returns error for missing repository", func(t *testing.T) {
		missingID := "00000000-0000-4000-8000-000000000000"

		result, err := GetRepositoryByID(ctx, db, missingID)

		if err == nil {
			t.Fatal("expected error for missing repository")
		}

		if result != nil {
			t.Error("expected nil repository for missing ID")
		}
	})
}

func TestListRepositories(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repoA := newTestRepository(t, db)
	repoB := newTestRepository(t, db)

	createdA, err := CreateRepository(ctx, db, repoA)
	if err != nil {
		t.Fatalf("failed to create repository A: %v", err)
	}

	createdB, err := CreateRepository(ctx, db, repoB)
	if err != nil {
		t.Fatalf("failed to create repository B: %v", err)
	}

	result, err := ListRepositories(ctx, db)
	if err != nil {
		t.Fatalf("failed to list repositories: %v", err)
	}

	foundA := false
	foundB := false

	for _, repo := range result {
		if repo.ID == createdA.ID {
			foundA = true
		}

		if repo.ID == createdB.ID {
			foundB = true
		}
	}

	if !foundA {
		t.Error("repository A was not returned in the list")
	}

	if !foundB {
		t.Error("repository B was not returned in the list")
	}
}

func TestUpsertRepository(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	repo := newTestRepository(t, db)

	t.Run("inserts a new repository", func(t *testing.T) {
		saved, err := UpsertRepository(ctx, db, repo)
		if err != nil {
			t.Fatalf("failed to upsert repository: %v", err)
		}

		if saved.ID == "" {
			t.Error("expected generated repository ID")
		}

		if saved.FullName != repo.FullName {
			t.Errorf(
				"expected full name %s, got %s",
				repo.FullName,
				saved.FullName,
			)
		}
	})

	t.Run("updates existing repository", func(t *testing.T) {
		// Fetch the repository inserted by the previous subtest.
		existing, err := GetRepositoryByID(
			ctx,
			db,
			getTestRepositoryID(t, ctx, db, repo.Provider, repo.ExternalID),
		)
		if err != nil {
			t.Fatalf("failed to fetch existing repository: %v", err)
		}

		updatedRepo := repo
		updatedRepo.FullName = repo.FullName + "-updated"
		updatedRepo.URL = repo.URL + "/updated"

		saved, err := UpsertRepository(ctx, db, updatedRepo)
		if err != nil {
			t.Fatalf("failed to update repository: %v", err)
		}

		if saved.ID != existing.ID {
			t.Errorf(
				"expected existing ID %s to be preserved, got %s",
				existing.ID,
				saved.ID,
			)
		}

		if saved.FullName != updatedRepo.FullName {
			t.Errorf(
				"expected updated full name %s, got %s",
				updatedRepo.FullName,
				saved.FullName,
			)
		}

		if saved.URL != updatedRepo.URL {
			t.Errorf(
				"expected updated URL %s, got %s",
				updatedRepo.URL,
				saved.URL,
			)
		}
	})
}

// Retrieves a test repository ID using its unique provider and external ID.
func getTestRepositoryID(
	t *testing.T,
	ctx context.Context,
	db *pgxpool.Pool,
	provider string,
	externalID string,
) string {
	t.Helper()

	var id string

	err := db.QueryRow(
		ctx,
		`
			SELECT id
			FROM repositories
			WHERE provider = $1 AND external_id = $2
		`,
		provider,
		externalID,
	).Scan(&id)

	if err != nil {
		t.Fatalf("failed to retrieve test repository ID: %v", err)
	}

	return id
}

func TestListRepositoriesFailsWithCancelledContext(t *testing.T) {
	db := newGraphTestPool(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	repos, err := ListRepositories(ctx, db)

	if err == nil {
		t.Fatal("expected an error, got nil")
	}

	if repos != nil {
		t.Errorf("expected nil repositories, got %d", len(repos))
	}

	if !strings.Contains(err.Error(), "failed to list repositories") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestCreateRepositoryFailsWithCancelledContext(t *testing.T) {
	db := newGraphTestPool(t)

	repo := newTestRepository(t, db)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	result, err := CreateRepository(ctx, db, repo)

	if err == nil {
		t.Fatal("expected an error, got nil")
	}

	if result != nil {
		t.Fatalf("expected nil repository, got %+v", result)
	}

	if !strings.Contains(err.Error(), "failed to create repository") {
		t.Fatalf("unexpected error: %v", err)
	}
}

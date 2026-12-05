package repositories

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/models"
)

// CreateRepository inserts a new repository into the database.
func CreateRepository(
	ctx context.Context,
	db *pgxpool.Pool,
	repo models.Repository,
) (*models.Repository, error) {

	query := `
		INSERT INTO repositories (
			provider,
			external_id,
			full_name,
			url,
			default_branch
		)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING
			id,
			provider,
			external_id,
			full_name,
			url,
			default_branch,
			last_synced_at,
			sync_cursor,
			created_at,
			updated_at
	`

	var createdRepo models.Repository

	err := db.QueryRow(
		ctx,
		query,
		repo.Provider,
		repo.ExternalID,
		repo.FullName,
		repo.URL,
		repo.DefaultBranch,
	).Scan(
		&createdRepo.ID,
		&createdRepo.Provider,
		&createdRepo.ExternalID,
		&createdRepo.FullName,
		&createdRepo.URL,
		&createdRepo.DefaultBranch,
		&createdRepo.LastSyncedAt,
		&createdRepo.SyncCursor,
		&createdRepo.CreatedAt,
		&createdRepo.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create repository: %w", err)
	}

	return &createdRepo, nil
}

// GetRepositoryByID fetches a repository using its ID.
func GetRepositoryByID(
	ctx context.Context,
	db *pgxpool.Pool,
	id string,
) (*models.Repository, error) {

	query := `
		SELECT
			id,
			provider,
			external_id,
			full_name,
			url,
			default_branch,
			last_synced_at,
			sync_cursor,
			created_at,
			updated_at
		FROM repositories
		WHERE id = $1
	`

	var repo models.Repository

	err := db.QueryRow(ctx, query, id).Scan(
		&repo.ID,
		&repo.Provider,
		&repo.ExternalID,
		&repo.FullName,
		&repo.URL,
		&repo.DefaultBranch,
		&repo.LastSyncedAt,
		&repo.SyncCursor,
		&repo.CreatedAt,
		&repo.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("repository not found: %s", id)
		}

		return nil, fmt.Errorf("failed to fetch repository: %w", err)
	}

	return &repo, nil
}

// ListRepositories fetches all repositories.
func ListRepositories(
	ctx context.Context,
	db *pgxpool.Pool,
) ([]models.Repository, error) {

	query := `
		SELECT
			id,
			provider,
			external_id,
			full_name,
			url,
			default_branch,
			last_synced_at,
			sync_cursor,
			created_at,
			updated_at
		FROM repositories
		ORDER BY created_at DESC
	`

	rows, err := db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list repositories: %w", err)
	}
	defer rows.Close()

	var repos []models.Repository

	for rows.Next() {
		var repo models.Repository

		err := rows.Scan(
			&repo.ID,
			&repo.Provider,
			&repo.ExternalID,
			&repo.FullName,
			&repo.URL,
			&repo.DefaultBranch,
			&repo.LastSyncedAt,
			&repo.SyncCursor,
			&repo.CreatedAt,
			&repo.UpdatedAt,
		)

		if err != nil {
			return nil, fmt.Errorf("failed to scan repository: %w", err)
		}

		repos = append(repos, repo)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating repositories: %w", err)
	}

	return repos, nil
}

func UpsertRepository(
	ctx context.Context,
	db *pgxpool.Pool,
	repo models.Repository,
) (*models.Repository, error) {

	query := `
		INSERT INTO repositories (
			provider,
			external_id,
			full_name,
			url,
			default_branch
		)
		VALUES ($1, $2, $3, $4, $5)

		ON CONFLICT (provider, external_id)
		DO UPDATE SET
			full_name = EXCLUDED.full_name,
			url = EXCLUDED.url,
			default_branch = EXCLUDED.default_branch,
			updated_at = NOW()

		RETURNING
			id,
			provider,
			external_id,
			full_name,
			url,
			default_branch,
			last_synced_at,
			sync_cursor,
			created_at,
			updated_at
	`

	var savedRepo models.Repository

	err := db.QueryRow(
		ctx,
		query,
		repo.Provider,
		repo.ExternalID,
		repo.FullName,
		repo.URL,
		repo.DefaultBranch,
	).Scan(
		&savedRepo.ID,
		&savedRepo.Provider,
		&savedRepo.ExternalID,
		&savedRepo.FullName,
		&savedRepo.URL,
		&savedRepo.DefaultBranch,
		&savedRepo.LastSyncedAt,
		&savedRepo.SyncCursor,
		&savedRepo.CreatedAt,
		&savedRepo.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to upsert repository: %w", err)
	}

	return &savedRepo, nil
}

package services

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
	githubconnector "github.com/pratiksinha-rzp/context-graph/internal/connectors/github"
	"github.com/pratiksinha-rzp/context-graph/internal/models"
	"github.com/pratiksinha-rzp/context-graph/internal/repositories"
)

// SyncGitHubRepositories fetches repositories from GitHub
// and saves them in PostgreSQL.
func SyncGitHubRepositories(
	ctx context.Context,
	db *pgxpool.Pool,
	client *githubconnector.Client,
) (int, error) {

	repos, err := client.GetRepositories()
	if err != nil {
		return 0, fmt.Errorf("failed to fetch GitHub repositories: %w", err)
	}

	syncedCount := 0

	for _, githubRepo := range repos {
		defaultBranch := githubRepo.DefaultBranch

		repo := models.Repository{
			Provider:      "github",
			ExternalID:    strconv.FormatInt(githubRepo.ID, 10),
			FullName:      githubRepo.FullName,
			URL:           githubRepo.HTMLURL,
			DefaultBranch: &defaultBranch,
		}

		_, err := repositories.UpsertRepository(ctx, db, repo)
		if err != nil {
			return syncedCount, fmt.Errorf(
				"failed to sync repository %s: %w",
				githubRepo.FullName,
				err,
			)
		}

		syncedCount++
	}

	return syncedCount, nil
}

package main

import (
	"context"
	"log"

	"github.com/pratiksinha-rzp/context-graph/internal/connectors/github"
	"github.com/pratiksinha-rzp/context-graph/internal/database"
	"github.com/pratiksinha-rzp/context-graph/internal/models"
	"github.com/pratiksinha-rzp/context-graph/internal/repositories"
	"github.com/pratiksinha-rzp/context-graph/internal/services"
)

func main() {
	ctx := context.Background()

	// Connect to PostgreSQL.
	db, err := database.Connect()
	if err != nil {
		log.Fatal("Database connection failed: ", err)
	}
	defer db.Close()

	// Initialize GitHub client.
	client, err := github.NewClient()
	if err != nil {
		log.Fatal("GitHub client initialization failed: ", err)
	}

	// Sync GitHub repository metadata.
	count, err := services.SyncGitHubRepositories(ctx, db, client)
	if err != nil {
		log.Fatal("GitHub repository sync failed: ", err)
	}
	log.Printf("Repositories synced: %d", count)

	// Fetch the authorized repository from PostgreSQL.
	const repositoryID = "d5cac1fb-ef35-4098-a928-889969bb69a1"

	repo, err := repositories.GetRepositoryByID(ctx, db, repositoryID)
	if err != nil {
		log.Fatal("Failed to fetch target repository: ", err)
	}

	if repo.FullName != "pratiksinha-rzp/PaymentsIntegrationStudio" {
		log.Fatal("Repository identity mismatch. Aborting ingestion.")
	}

	// Ingest repository files.
	result, err := services.SyncGitHubRepositoryFiles(
		ctx,
		db,
		client,
		*repo,
	)
	if err != nil {
		log.Fatal("GitHub file ingestion failed: ", err)
	}

	log.Println("GitHub file ingestion completed successfully.")
	log.Printf("Total tree items: %d", result.TotalFiles)
	log.Printf("Eligible files: %d", result.EligibleFiles)
	log.Printf("Synced files: %d", result.SyncedFiles)
	log.Printf("Skipped files: %d", result.SkippedFiles)
	log.Printf("Failed files: %d", result.FailedFiles)

	_ = models.Repository{}
}

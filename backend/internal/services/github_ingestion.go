package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	githubconnector "github.com/pratiksinha-rzp/context-graph/internal/connectors/github"
	"github.com/pratiksinha-rzp/context-graph/internal/models"
	"github.com/pratiksinha-rzp/context-graph/internal/repositories"
)

type IngestionResult struct {
	TotalFiles    int `json:"total_files"`
	EligibleFiles int `json:"eligible_files"`
	SyncedFiles   int `json:"synced_files"`
	SkippedFiles  int `json:"skipped_files"`
	FailedFiles   int `json:"failed_files"`
}

// SyncGitHubRepositoryFiles fetches eligible source files
// and stores new or modified documents in PostgreSQL.
func SyncGitHubRepositoryFiles(
	ctx context.Context,
	db *pgxpool.Pool,
	client *githubconnector.Client,
	repo models.Repository,
) (*IngestionResult, error) {

	if repo.DefaultBranch == nil || *repo.DefaultBranch == "" {
		return nil, fmt.Errorf("repository default branch is missing")
	}

	parts := strings.SplitN(repo.FullName, "/", 2)
	if len(parts) != 2 {
		return nil, fmt.Errorf(
			"invalid repository full name: %s",
			repo.FullName,
		)
	}

	owner := parts[0]
	repositoryName := parts[1]

	// Fetch the complete repository tree.
	tree, err := client.GetRepositoryTree(
		owner,
		repositoryName,
		*repo.DefaultBranch,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"failed to fetch repository tree: %w",
			err,
		)
	}

	if tree.Truncated {
		return nil, fmt.Errorf(
			"GitHub returned a truncated repository tree; refusing incomplete ingestion",
		)
	}

	result := &IngestionResult{
		TotalFiles: len(tree.Tree),
	}

	for _, item := range tree.Tree {

		// Process only eligible source files.
		if !IsEligibleFile(item) {
			continue
		}

		result.EligibleFiles++

		// Skip files larger than 1 MB.
		if item.Size > 1_000_000 {
			result.SkippedFiles++
			continue
		}

		externalID := repo.ExternalID + ":" + item.Path

		// Check whether this document already exists.
		existingDoc, err := repositories.GetDocumentByExternalID(
			ctx,
			db,
			"github",
			"file",
			externalID,
		)
		if err != nil {
			return result, fmt.Errorf(
				"failed to check existing file %s: %w",
				item.Path,
				err,
			)
		}

		// Fetch file content from GitHub.
		content, err := client.GetBlobContent(
			owner,
			repositoryName,
			item.SHA,
		)
		if err != nil {
			result.FailedFiles++
			return result, fmt.Errorf(
				"failed to fetch file %s: %w",
				item.Path,
				err,
			)
		}

		// Calculate SHA-256 of the actual file content.
		hash := sha256.Sum256([]byte(content))
		contentHash := hex.EncodeToString(hash[:])

		// Skip database update if the content is unchanged.
		if existingDoc != nil &&
			existingDoc.ContentHash != nil &&
			*existingDoc.ContentHash == contentHash {

			result.SkippedFiles++
			continue
		}

		// Prepare document information.
		title := path.Base(item.Path)

		documentURL := fmt.Sprintf(
			"%s/blob/%s/%s",
			strings.TrimRight(repo.URL, "/"),
			url.PathEscape(*repo.DefaultBranch),
			item.Path,
		)

		metadata, err := json.Marshal(map[string]interface{}{
			"branch":    *repo.DefaultBranch,
			"blob_sha":  item.SHA,
			"size":      item.Size,
			"extension": path.Ext(item.Path),
		})
		if err != nil {
			return result, fmt.Errorf(
				"failed to create metadata for %s: %w",
				item.Path,
				err,
			)
		}

		// Build the document model.
		document := models.Document{
			RepositoryID:   &repo.ID,
			SourceProvider: "github",
			SourceType:     "file",
			ExternalID:     externalID,
			Title:          &title,
			URL:            &documentURL,
			Body:           content,
			ContentHash:    &contentHash,
			Metadata:       metadata,
		}

		// Insert new documents or update modified documents.
		_, err = repositories.UpsertDocument(
			ctx,
			db,
			document,
		)
		if err != nil {
			result.FailedFiles++
			return result, fmt.Errorf(
				"failed to save file %s: %w",
				item.Path,
				err,
			)
		}

		result.SyncedFiles++
	}

	return result, nil
}

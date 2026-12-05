package repositories

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pratiksinha-rzp/context-graph/internal/models"
)

func normalizeJSON(data []byte) []byte {
	var compact bytes.Buffer

	if err := json.Compact(&compact, data); err != nil {
		return data
	}

	return compact.Bytes()
}

func createTestDocument(
	t *testing.T,
	db *pgxpool.Pool,
) models.Document {
	t.Helper()

	ctx := context.Background()

	// Create a real repository because documents.repository_id
	// references repositories.id.
	repo := newTestRepository(t, db)

	createdRepo, err := CreateRepository(ctx, db, repo)
	if err != nil {
		t.Fatalf("failed to create test repository: %v", err)
	}

	title := "Test Document"
	url := "https://github.com/test/repository/test.go"
	contentHash := "hash-original"
	author := "test-author"

	sourceCreatedAt := time.Now().UTC().Add(-time.Hour)
	sourceUpdatedAt := time.Now().UTC()

	externalID := fmt.Sprintf(
		"%s:%d",
		repo.ExternalID,
		time.Now().UnixNano(),
	)

	doc := models.Document{
		RepositoryID:    &createdRepo.ID,
		SourceProvider:  "github",
		SourceType:      "file",
		ExternalID:      externalID,
		Title:           &title,
		URL:             &url,
		Body:            "package main\n\nfunc main() {}",
		ContentHash:     &contentHash,
		AuthorLogin:     &author,
		SourceCreatedAt: &sourceCreatedAt,
		SourceUpdatedAt: &sourceUpdatedAt,
		Metadata:        json.RawMessage(`{"branch":"main"}`),
	}

	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`
				DELETE FROM documents
				WHERE source_provider = $1
				  AND source_type = $2
				  AND external_id = $3
			`,
			doc.SourceProvider,
			doc.SourceType,
			doc.ExternalID,
		)

		if err != nil {
			t.Errorf("failed to clean up test document: %v", err)
		}
	})

	return doc
}

func TestUpsertDocument(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	doc := createTestDocument(t, db)

	t.Run("inserts new document", func(t *testing.T) {
		saved, err := UpsertDocument(ctx, db, doc)
		if err != nil {
			t.Fatalf("failed to insert document: %v", err)
		}

		if saved.ID == "" {
			t.Error("expected generated document ID")
		}

		if saved.ExternalID != doc.ExternalID {
			t.Errorf(
				"expected external ID %s, got %s",
				doc.ExternalID,
				saved.ExternalID,
			)
		}

		if saved.Body != doc.Body {
			t.Errorf(
				"expected body %q, got %q",
				doc.Body,
				saved.Body,
			)
		}

		if saved.RepositoryID == nil ||
			*saved.RepositoryID != *doc.RepositoryID {
			t.Error("expected repository ID to be preserved")
		}

		if saved.CreatedAt.IsZero() {
			t.Error("expected created_at to be populated")
		}

		if saved.UpdatedAt.IsZero() {
			t.Error("expected updated_at to be populated")
		}
	})

	t.Run("updates existing document", func(t *testing.T) {
		original, err := GetDocumentByExternalID(
			ctx,
			db,
			doc.SourceProvider,
			doc.SourceType,
			doc.ExternalID,
		)
		if err != nil {
			t.Fatalf("failed to fetch original document: %v", err)
		}

		if original == nil {
			t.Fatal("expected original document to exist")
		}

		updatedDoc := doc
		updatedDoc.Body = "package main\n\nfunc updatedMain() {}"

		newHash := "hash-updated"
		updatedDoc.ContentHash = &newHash

		updatedDoc.Metadata = json.RawMessage(
			`{"branch":"develop","updated":true}`,
		)

		saved, err := UpsertDocument(ctx, db, updatedDoc)
		if err != nil {
			t.Fatalf("failed to update document: %v", err)
		}

		if saved.ID != original.ID {
			t.Errorf(
				"expected existing ID %s, got %s",
				original.ID,
				saved.ID,
			)
		}

		if saved.Body != updatedDoc.Body {
			t.Errorf(
				"expected updated body %q, got %q",
				updatedDoc.Body,
				saved.Body,
			)
		}

		if saved.ContentHash == nil ||
			*saved.ContentHash != newHash {
			t.Error("expected content hash to be updated")
		}

		if !bytes.Equal(
			normalizeJSON(saved.Metadata),
			normalizeJSON(updatedDoc.Metadata),
		) {
			t.Errorf(
				"expected metadata %s, got %s",
				updatedDoc.Metadata,
				saved.Metadata,
			)
		}
	})
}

func TestGetDocumentByExternalID(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	doc := createTestDocument(t, db)

	saved, err := UpsertDocument(ctx, db, doc)
	if err != nil {
		t.Fatalf("failed to create test document: %v", err)
	}

	t.Run("returns existing document", func(t *testing.T) {
		result, err := GetDocumentByExternalID(
			ctx,
			db,
			doc.SourceProvider,
			doc.SourceType,
			doc.ExternalID,
		)

		if err != nil {
			t.Fatalf("failed to get document: %v", err)
		}

		if result == nil {
			t.Fatal("expected document, got nil")
		}

		if result.ID != saved.ID {
			t.Errorf(
				"expected ID %s, got %s",
				saved.ID,
				result.ID,
			)
		}

		if result.ContentHash == nil ||
			*result.ContentHash != *doc.ContentHash {
			t.Error("expected matching content hash")
		}
	})

	t.Run("returns nil for missing document", func(t *testing.T) {
		result, err := GetDocumentByExternalID(
			ctx,
			db,
			"github",
			"file",
			"missing-document-"+fmt.Sprintf("%d", time.Now().UnixNano()),
		)

		if err != nil {
			t.Fatalf("expected no error for missing document, got: %v", err)
		}

		if result != nil {
			t.Errorf("expected nil document, got %+v", result)
		}
	})
}

func TestUpsertDocumentFailsWithInvalidRepositoryID(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	invalidRepositoryID := "00000000-0000-4000-8000-000000000000"

	doc := models.Document{
		RepositoryID:   &invalidRepositoryID,
		SourceProvider: "github",
		SourceType:     "file",
		ExternalID:     "test-invalid-repository",
		Body:           "package main",
		Metadata:       json.RawMessage(`{}`),
	}

	saved, err := UpsertDocument(ctx, db, doc)

	if err == nil {
		t.Fatal("expected error for invalid repository ID")
	}

	if saved != nil {
		t.Error("expected nil document on upsert failure")
	}

	if !strings.Contains(err.Error(), "failed to upsert document") {
		t.Errorf("expected document upsert error, got: %v", err)
	}
}

func TestGetDocumentByExternalIDFailsWithCancelledContext(t *testing.T) {
	db := newGraphTestPool(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	doc, err := GetDocumentByExternalID(
		ctx,
		db,
		"github",
		"file",
		"test-external-id",
	)

	if err == nil {
		t.Fatal("expected error when database query context is cancelled")
	}

	if doc != nil {
		t.Error("expected nil document on query failure")
	}

	if !strings.Contains(err.Error(), "failed to fetch document") {
		t.Errorf("expected document fetch error, got: %v", err)
	}
}

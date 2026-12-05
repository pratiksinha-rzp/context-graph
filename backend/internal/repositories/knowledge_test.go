package repositories

import (
	"context"
	"strings"
	"testing"

	"github.com/pratiksinha-rzp/context-graph/internal/parser"
)

func TestPersistParsedGoFile(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	doc := createTestDocument(t, db)

	// PersistParsedGoFile requires an existing document.
	savedDoc, err := UpsertDocument(ctx, db, doc)
	if err != nil {
		t.Fatalf("failed to create test document: %v", err)
	}

	repositoryName := "test-repository-for-parser"
	filePath := "backend/main.go"

	// Clean up repository-owned entities after the test.
	t.Cleanup(func() {
		_, err := db.Exec(
			context.Background(),
			`DELETE FROM entities WHERE properties->>'repository' = $1`,
			repositoryName,
		)
		if err != nil {
			t.Errorf("failed to clean up test entities: %v", err)
		}
	})

	parsed := &parser.ParsedFile{
		PackageName: "main",
		Symbols: []parser.ParsedSymbol{
			{
				Name:        "main",
				Kind:        "function",
				Signature:   "func main()",
				StartLine:   3,
				EndLine:     5,
				StartOffset: 20,
				EndOffset:   55,
			},
			{
				Name:        "Run",
				Kind:        "method",
				Receiver:    "Service",
				Signature:   "func (s *Service) Run()",
				StartLine:   8,
				EndLine:     10,
				StartOffset: 60,
				EndOffset:   110,
			},
			{
				Name:        "Service",
				Kind:        "struct",
				Signature:   "type Service struct{}",
				StartLine:   12,
				EndLine:     14,
				StartOffset: 120,
				EndOffset:   150,
			},
		},
	}

	fileContent := `package main

func main() {}

func (s *Service) Run() {}

type Service struct{}
`

	t.Run("persists chunk entities and mentions", func(t *testing.T) {
		err := PersistParsedGoFile(
			ctx,
			db,
			savedDoc.ID,
			fileContent,
			filePath,
			repositoryName,
			parsed,
		)
		if err != nil {
			t.Fatalf("failed to persist parsed Go file: %v", err)
		}

		var chunkCount int
		err = db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM chunks
				WHERE document_id = $1
			`,
			savedDoc.ID,
		).Scan(&chunkCount)

		if err != nil {
			t.Fatalf("failed to count chunks: %v", err)
		}

		if chunkCount != 1 {
			t.Errorf("expected 1 chunk, got %d", chunkCount)
		}

		var storedContent string
		err = db.QueryRow(
			ctx,
			`
				SELECT content
				FROM chunks
				WHERE document_id = $1
				  AND chunk_index = 0
			`,
			savedDoc.ID,
		).Scan(&storedContent)

		if err != nil {
			t.Fatalf("failed to fetch stored chunk: %v", err)
		}

		if storedContent != fileContent {
			t.Error("stored chunk content does not match source file")
		}

		var entityCount int
		err = db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM entities
				WHERE properties->>'repository' = $1
			`,
			repositoryName,
		).Scan(&entityCount)

		if err != nil {
			t.Fatalf("failed to count entities: %v", err)
		}

		if entityCount != 3 {
			t.Errorf("expected 3 entities, got %d", entityCount)
		}

		var mentionCount int
		err = db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM entity_mentions em
				JOIN chunks c ON c.id = em.chunk_id
				WHERE c.document_id = $1
			`,
			savedDoc.ID,
		).Scan(&mentionCount)

		if err != nil {
			t.Fatalf("failed to count mentions: %v", err)
		}

		if mentionCount != 3 {
			t.Errorf("expected 3 mentions, got %d", mentionCount)
		}

		// Verify the method's display name and receiver.
		var methodCount int
		err = db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM entities
				WHERE entity_type = 'method'
				  AND name = 'Service.Run'
				  AND properties->>'repository' = $1
				  AND properties->>'receiver' = 'Service'
			`,
			repositoryName,
		).Scan(&methodCount)

		if err != nil {
			t.Fatalf("failed to verify method entity: %v", err)
		}

		if methodCount != 1 {
			t.Errorf("expected 1 Service.Run method, got %d", methodCount)
		}
	})

	t.Run("replaces chunk and mentions on repeated ingestion", func(t *testing.T) {
		updatedContent := `package main

func updatedMain() {}
`

		updatedParsed := &parser.ParsedFile{
			PackageName: "main",
			Symbols: []parser.ParsedSymbol{
				{
					Name:        "updatedMain",
					Kind:        "function",
					Signature:   "func updatedMain()",
					StartLine:   3,
					EndLine:     3,
					StartOffset: 20,
					EndOffset:   45,
				},
				{
					Name:        "Service",
					Kind:        "struct",
					Signature:   "type Service struct{}",
					StartLine:   5,
					EndLine:     5,
					StartOffset: 50,
					EndOffset:   70,
				},
			},
		}

		err := PersistParsedGoFile(
			ctx,
			db,
			savedDoc.ID,
			updatedContent,
			filePath,
			repositoryName,
			updatedParsed,
		)
		if err != nil {
			t.Fatalf("failed to persist updated Go file: %v", err)
		}

		var chunkCount int
		err = db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM chunks
				WHERE document_id = $1
			`,
			savedDoc.ID,
		).Scan(&chunkCount)

		if err != nil {
			t.Fatalf("failed to count chunks: %v", err)
		}

		if chunkCount != 1 {
			t.Errorf(
				"expected 1 chunk after re-ingestion, got %d",
				chunkCount,
			)
		}

		var storedContent string
		err = db.QueryRow(
			ctx,
			`
				SELECT content
				FROM chunks
				WHERE document_id = $1
				  AND chunk_index = 0
			`,
			savedDoc.ID,
		).Scan(&storedContent)

		if err != nil {
			t.Fatalf("failed to fetch updated chunk: %v", err)
		}

		if storedContent != updatedContent {
			t.Error("chunk content was not updated")
		}

		var mentionCount int
		err = db.QueryRow(
			ctx,
			`
				SELECT COUNT(*)
				FROM entity_mentions em
				JOIN chunks c ON c.id = em.chunk_id
				WHERE c.document_id = $1
			`,
			savedDoc.ID,
		).Scan(&mentionCount)

		if err != nil {
			t.Fatalf("failed to count updated mentions: %v", err)
		}

		if mentionCount != 2 {
			t.Errorf(
				"expected 2 mentions after re-ingestion, got %d",
				mentionCount,
			)
		}
	})
}

func TestPersistParsedGoFileNilParsed(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	err := PersistParsedGoFile(
		ctx,
		db,
		"00000000-0000-4000-8000-000000000000",
		"package main",
		"main.go",
		"test-repository",
		nil,
	)

	if err == nil {
		t.Fatal("expected error when parsed file is nil")
	}

	if err.Error() != "parsed file cannot be nil" {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestPersistParsedGoFileWithNoSymbols(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	doc := createTestDocument(t, db)

	savedDoc, err := UpsertDocument(ctx, db, doc)
	if err != nil {
		t.Fatalf("failed to create test document: %v", err)
	}

	parsed := &parser.ParsedFile{
		PackageName: "main",
		Symbols:     []parser.ParsedSymbol{},
	}

	err = PersistParsedGoFile(
		ctx,
		db,
		savedDoc.ID,
		"package main\n\n// No declarations yet.\n",
		"backend/empty.go",
		"test-repository-empty-symbols",
		parsed,
	)
	if err != nil {
		t.Fatalf("expected empty symbols to be persisted successfully: %v", err)
	}

	var chunkCount, mentionCount int

	err = db.QueryRow(ctx, `
		SELECT COUNT(*) FROM chunks WHERE document_id = $1
	`, savedDoc.ID).Scan(&chunkCount)
	if err != nil {
		t.Fatalf("failed to count chunks: %v", err)
	}

	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM entity_mentions em
		JOIN chunks c ON c.id = em.chunk_id
		WHERE c.document_id = $1
	`, savedDoc.ID).Scan(&mentionCount)
	if err != nil {
		t.Fatalf("failed to count mentions: %v", err)
	}

	if chunkCount != 1 {
		t.Errorf("expected 1 chunk, got %d", chunkCount)
	}

	if mentionCount != 0 {
		t.Errorf("expected 0 mentions, got %d", mentionCount)
	}
}

func TestPersistParsedGoFileRollsBackOnEntityFailure(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	doc := createTestDocument(t, db)

	savedDoc, err := UpsertDocument(ctx, db, doc)
	if err != nil {
		t.Fatalf("failed to create test document: %v", err)
	}

	parsed := &parser.ParsedFile{
		PackageName: "main",
		Symbols: []parser.ParsedSymbol{
			{
				Name: "validFunction",
				Kind: "function",
			},
			{
				Name: "",
				Kind: "function",
			},
		},
	}

	err = PersistParsedGoFile(
		ctx,
		db,
		savedDoc.ID,
		"package main",
		"backend/rollback.go",
		"test-repository-rollback",
		parsed,
	)

	if err == nil {
		t.Fatal("expected entity persistence to fail for empty symbol name")
	}

	var chunkCount int
	err = db.QueryRow(ctx, `
		SELECT COUNT(*) FROM chunks WHERE document_id = $1
	`, savedDoc.ID).Scan(&chunkCount)
	if err != nil {
		t.Fatalf("failed to count chunks: %v", err)
	}

	if chunkCount != 0 {
		t.Errorf("expected transaction rollback to remove chunk, got %d chunks", chunkCount)
	}

	var entityCount int
	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM entities
		WHERE properties->>'repository' = $1
	`, "test-repository-rollback").Scan(&entityCount)
	if err != nil {
		t.Fatalf("failed to count entities: %v", err)
	}

	if entityCount != 0 {
		t.Errorf("expected no entities after rollback, got %d", entityCount)
	}
}

func TestPersistParsedGoFileFailsWhenDocumentDoesNotExist(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	// Valid UUID, but no document exists with this ID.
	missingDocumentID := "00000000-0000-4000-8000-000000000000"

	parsed := &parser.ParsedFile{
		PackageName: "main",
		Symbols:     []parser.ParsedSymbol{},
	}

	err := PersistParsedGoFile(
		ctx,
		db,
		missingDocumentID,
		"package main",
		"backend/missing.go",
		"test-repository",
		parsed,
	)

	if err == nil {
		t.Fatal("expected error when document does not exist")
	}

	if !strings.Contains(err.Error(), "failed to upsert chunk") {
		t.Errorf("expected chunk upsert error, got: %v", err)
	}
}

func TestPersistParsedGoFileRollsBackOnMentionFailure(t *testing.T) {
	db := newGraphTestPool(t)
	ctx := context.Background()

	doc := createTestDocument(t, db)

	savedDocument, err := UpsertDocument(ctx, db, doc)
	if err != nil {
		t.Fatalf("failed to create test document: %v", err)
	}

	parsed := &parser.ParsedFile{
		PackageName: "main",
		Symbols: []parser.ParsedSymbol{
			{
				Name:        "TestFunction",
				Kind:        "function",
				StartOffset: 20,
				EndOffset:   10,
			},
		},
	}

	err = PersistParsedGoFile(
		ctx,
		db,
		savedDocument.ID,
		"package main",
		"backend/test.go",
		testRepositoryName,
		parsed,
	)

	if err == nil {
		t.Fatal("expected error when mention offsets are invalid")
	}

	if !strings.Contains(err.Error(), "failed to insert mention") {
		t.Fatalf("expected mention insertion error, got: %v", err)
	}

	var chunkCount int
	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM chunks
		WHERE document_id = $1
	`, savedDocument.ID).Scan(&chunkCount)
	if err != nil {
		t.Fatalf("failed to count chunks: %v", err)
	}

	if chunkCount != 0 {
		t.Errorf("expected transaction rollback to remove chunk, got %d", chunkCount)
	}

	identity := strings.Join([]string{
		testRepositoryName,
		"backend/test.go",
		"main",
		"function",
		"",
		"TestFunction",
	}, ":")

	normalizedName := buildNormalizedName(identity)

	var entityCount int
	err = db.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM entities
		WHERE normalized_name = $1
	`, normalizedName).Scan(&entityCount)
	if err != nil {
		t.Fatalf("failed to count entities: %v", err)
	}

	if entityCount != 0 {
		t.Errorf("expected transaction rollback to remove entity, got %d", entityCount)
	}
}

func TestPersistParsedGoFileFailsWhenTransactionCannotBegin(t *testing.T) {
	db := newGraphTestPool(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	parsed := &parser.ParsedFile{
		PackageName: "main",
	}

	err := PersistParsedGoFile(
		ctx,
		db,
		"00000000-0000-4000-8000-000000000000",
		"package main",
		"backend/test.go",
		testRepositoryName,
		parsed,
	)

	if err == nil {
		t.Fatal("expected error when transaction cannot begin")
	}

	if !strings.Contains(err.Error(), "failed to begin transaction") {
		t.Errorf("expected transaction begin error, got: %v", err)
	}
}
